// Package storage provides the SQLite-backed persistence layer for Vessel:
// users, SSH keys, and workspace definitions.
package storage

import (
	"context"
	"database/sql"
	_ "embed"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"time"

	"github.com/google/uuid"
	sqlite "modernc.org/sqlite" // driver registration + *sqlite.Error type
	sqlite3 "modernc.org/sqlite/lib"
)

//go:embed schema.sql
var schema string

// Sentinel errors. Compare with errors.Is.
var (
	ErrNotFound = errors.New("not found")
	ErrConflict = errors.New("already exists") // unique-constraint violation
)

// timeFormat is the ISO-8601 UTC representation used for stored timestamps.
const timeFormat = "2006-01-02T15:04:05.999999999Z07:00"

// DB is the Vessel storage handle wrapping a *sql.DB.
type DB struct {
	db *sql.DB
}

// Open opens (creating if needed) the SQLite database at path and applies the
// schema/migrations. It enables foreign_keys. dsn sets
// _pragma=foreign_keys(1) and busy_timeout.
func Open(path string) (*DB, error) {
	if dir := filepath.Dir(path); dir != "" {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return nil, fmt.Errorf("storage: create database directory %q: %w", dir, err)
		}
	}
	// SQLite file: URIs use forward slashes on every platform; convert so a
	// Windows path such as C:\vessel\vessel.db becomes file:C:/vessel/vessel.db.
	dsn := "file:" + filepath.ToSlash(path) + "?" + url.Values{
		"_pragma": {"foreign_keys(1)", "busy_timeout(5000)"},
	}.Encode()

	sqldb, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, fmt.Errorf("storage: open database: %w", err)
	}
	if err := sqldb.Ping(); err != nil {
		sqldb.Close()
		return nil, fmt.Errorf("storage: ping database: %w", err)
	}
	if _, err := sqldb.Exec(schema); err != nil {
		sqldb.Close()
		return nil, fmt.Errorf("storage: apply schema: %w", err)
	}
	return &DB{db: sqldb}, nil
}

// Close closes the underlying database connection.
func (db *DB) Close() error {
	return db.db.Close()
}

// mapError translates a SQLite UNIQUE/PRIMARY KEY violation to ErrConflict and
// sql.ErrNoRows to ErrNotFound, leaving other errors unchanged.
func mapError(err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}
	var serr *sqlite.Error
	if errors.As(err, &serr) {
		// Only UNIQUE / PRIMARY KEY violations are conflicts. Other constraint
		// failures (FOREIGN KEY, NOT NULL, CHECK) are left unchanged so they are
		// not mislabeled as "already exists".
		switch serr.Code() {
		case sqlite3.SQLITE_CONSTRAINT_UNIQUE, sqlite3.SQLITE_CONSTRAINT_PRIMARYKEY:
			return ErrConflict
		}
	}
	return err
}

func now() time.Time {
	return time.Now().UTC()
}

func parseTime(s string) (time.Time, error) {
	t, err := time.Parse(timeFormat, s)
	if err != nil {
		return time.Time{}, fmt.Errorf("storage: parse timestamp %q: %w", s, err)
	}
	return t.UTC(), nil
}

// --- users ---

// CreateUser inserts a new user with a generated id and created_at.
func (db *DB) CreateUser(ctx context.Context, username string) (*User, error) {
	u := &User{
		ID:        uuid.NewString(),
		Username:  username,
		CreatedAt: now(),
	}
	_, err := db.db.ExecContext(ctx,
		`INSERT INTO users (id, username, created_at) VALUES (?, ?, ?)`,
		u.ID, u.Username, u.CreatedAt.Format(timeFormat),
	)
	if err != nil {
		return nil, fmt.Errorf("storage: create user: %w", mapError(err))
	}
	return u, nil
}

// scanUser scans a users row (id, username, created_at) into a User, parsing
// the timestamp. It mirrors scanWorkspace so all user reads share one shape.
func scanUser(scan func(dest ...any) error) (*User, error) {
	var (
		u         User
		createdAt string
	)
	if err := scan(&u.ID, &u.Username, &createdAt); err != nil {
		return nil, err
	}
	var err error
	if u.CreatedAt, err = parseTime(createdAt); err != nil {
		return nil, err
	}
	return &u, nil
}

func (db *DB) getUser(ctx context.Context, where string, arg any) (*User, error) {
	row := db.db.QueryRowContext(ctx,
		`SELECT id, username, created_at FROM users WHERE `+where, arg)
	u, err := scanUser(row.Scan)
	if err != nil {
		return nil, mapError(err)
	}
	return u, nil
}

// GetUserByID returns the user with the given id.
func (db *DB) GetUserByID(ctx context.Context, id string) (*User, error) {
	u, err := db.getUser(ctx, "id = ?", id)
	if err != nil {
		return nil, fmt.Errorf("storage: get user by id: %w", err)
	}
	return u, nil
}

// GetUserByUsername returns the user with the given username.
func (db *DB) GetUserByUsername(ctx context.Context, username string) (*User, error) {
	u, err := db.getUser(ctx, "username = ?", username)
	if err != nil {
		return nil, fmt.Errorf("storage: get user by username: %w", err)
	}
	return u, nil
}

// GetUserByPublicKey returns the user that owns the given normalized public key.
func (db *DB) GetUserByPublicKey(ctx context.Context, publicKey string) (*User, error) {
	row := db.db.QueryRowContext(ctx,
		`SELECT u.id, u.username, u.created_at
		   FROM users u
		   JOIN ssh_keys k ON k.user_id = u.id
		  WHERE k.public_key = ?`,
		publicKey,
	)
	u, err := scanUser(row.Scan)
	if err != nil {
		return nil, fmt.Errorf("storage: get user by public key: %w", mapError(err))
	}
	return u, nil
}

// ListUsers returns all users ordered by created_at then id.
func (db *DB) ListUsers(ctx context.Context) ([]User, error) {
	rows, err := db.db.QueryContext(ctx,
		`SELECT id, username, created_at FROM users ORDER BY created_at, id`)
	if err != nil {
		return nil, fmt.Errorf("storage: list users: %w", mapError(err))
	}
	defer rows.Close()

	var users []User
	for rows.Next() {
		u, err := scanUser(rows.Scan)
		if err != nil {
			return nil, fmt.Errorf("storage: list users: %w", err)
		}
		users = append(users, *u)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("storage: list users: %w", err)
	}
	return users, nil
}

// deleteByID deletes a single row by id from table. op is the error-message
// prefix (e.g. "delete user"). table and op are caller-supplied constants, not
// user input. Returns ErrNotFound if no row matched.
func (db *DB) deleteByID(ctx context.Context, table, op, id string) error {
	res, err := db.db.ExecContext(ctx, `DELETE FROM `+table+` WHERE id = ?`, id)
	if err != nil {
		return fmt.Errorf("storage: %s: %w", op, mapError(err))
	}
	n, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("storage: %s: rows affected: %w", op, err)
	}
	if n == 0 {
		return fmt.Errorf("storage: %s: %w", op, ErrNotFound)
	}
	return nil
}

// DeleteUser deletes the user with the given id. Cascades to keys and
// workspaces. Returns ErrNotFound if no such user exists.
func (db *DB) DeleteUser(ctx context.Context, id string) error {
	return db.deleteByID(ctx, "users", "delete user", id)
}

// --- keys ---

// AddKey registers a normalized public key for the given user.
func (db *DB) AddKey(ctx context.Context, userID, publicKey string) (*SSHKey, error) {
	k := &SSHKey{
		ID:        uuid.NewString(),
		UserID:    userID,
		PublicKey: publicKey,
		CreatedAt: now(),
	}
	_, err := db.db.ExecContext(ctx,
		`INSERT INTO ssh_keys (id, user_id, public_key, created_at) VALUES (?, ?, ?, ?)`,
		k.ID, k.UserID, k.PublicKey, k.CreatedAt.Format(timeFormat),
	)
	if err != nil {
		return nil, fmt.Errorf("storage: add key: %w", mapError(err))
	}
	return k, nil
}

// ListKeys returns all keys for the given user ordered by created_at then id.
func (db *DB) ListKeys(ctx context.Context, userID string) ([]SSHKey, error) {
	rows, err := db.db.QueryContext(ctx,
		`SELECT id, user_id, public_key, created_at
		   FROM ssh_keys WHERE user_id = ? ORDER BY created_at, id`,
		userID,
	)
	if err != nil {
		return nil, fmt.Errorf("storage: list keys: %w", mapError(err))
	}
	defer rows.Close()

	var keys []SSHKey
	for rows.Next() {
		var (
			k         SSHKey
			createdAt string
		)
		if err := rows.Scan(&k.ID, &k.UserID, &k.PublicKey, &createdAt); err != nil {
			return nil, fmt.Errorf("storage: list keys: scan: %w", err)
		}
		if k.CreatedAt, err = parseTime(createdAt); err != nil {
			return nil, err
		}
		keys = append(keys, k)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("storage: list keys: %w", err)
	}
	return keys, nil
}

// DeleteKey deletes the key with the given id. Returns ErrNotFound if absent.
func (db *DB) DeleteKey(ctx context.Context, id string) error {
	return db.deleteByID(ctx, "ssh_keys", "delete key", id)
}

// --- workspaces ---

// CreateWorkspace inserts a new workspace owned by userID.
func (db *DB) CreateWorkspace(ctx context.Context, userID, name, image string) (*Workspace, error) {
	w := &Workspace{
		ID:        uuid.NewString(),
		UserID:    userID,
		Name:      name,
		Image:     image,
		CreatedAt: now(),
	}
	_, err := db.db.ExecContext(ctx,
		`INSERT INTO workspaces (id, user_id, name, image, created_at) VALUES (?, ?, ?, ?, ?)`,
		w.ID, w.UserID, w.Name, w.Image, w.CreatedAt.Format(timeFormat),
	)
	if err != nil {
		return nil, fmt.Errorf("storage: create workspace: %w", mapError(err))
	}
	return w, nil
}

func scanWorkspace(scan func(dest ...any) error) (*Workspace, error) {
	var (
		w         Workspace
		createdAt string
	)
	if err := scan(&w.ID, &w.UserID, &w.Name, &w.Image, &createdAt); err != nil {
		return nil, err
	}
	var err error
	if w.CreatedAt, err = parseTime(createdAt); err != nil {
		return nil, err
	}
	return &w, nil
}

// GetWorkspaceByUserAndName returns the workspace named name owned by userID.
func (db *DB) GetWorkspaceByUserAndName(ctx context.Context, userID, name string) (*Workspace, error) {
	row := db.db.QueryRowContext(ctx,
		`SELECT id, user_id, name, image, created_at
		   FROM workspaces WHERE user_id = ? AND name = ?`,
		userID, name,
	)
	w, err := scanWorkspace(row.Scan)
	if err != nil {
		return nil, fmt.Errorf("storage: get workspace by user and name: %w", mapError(err))
	}
	return w, nil
}

// ListWorkspaces returns all workspaces owned by userID.
func (db *DB) ListWorkspaces(ctx context.Context, userID string) ([]Workspace, error) {
	rows, err := db.db.QueryContext(ctx,
		`SELECT id, user_id, name, image, created_at
		   FROM workspaces WHERE user_id = ? ORDER BY created_at, id`,
		userID,
	)
	if err != nil {
		return nil, fmt.Errorf("storage: list workspaces: %w", mapError(err))
	}
	defer rows.Close()
	return collectWorkspaces(rows, "list workspaces")
}

// ListAllWorkspaces returns every workspace across all users.
func (db *DB) ListAllWorkspaces(ctx context.Context) ([]Workspace, error) {
	rows, err := db.db.QueryContext(ctx,
		`SELECT id, user_id, name, image, created_at
		   FROM workspaces ORDER BY created_at, id`)
	if err != nil {
		return nil, fmt.Errorf("storage: list all workspaces: %w", mapError(err))
	}
	defer rows.Close()
	return collectWorkspaces(rows, "list all workspaces")
}

// WorkspaceWithOwner is a workspace joined with its owner's username, for
// listings that display the owner without a per-row lookup.
type WorkspaceWithOwner struct {
	Workspace
	Username string
}

// ListAllWorkspacesWithOwner returns every workspace across all users, each
// joined with its owner's username, in a single query (no N+1).
func (db *DB) ListAllWorkspacesWithOwner(ctx context.Context) ([]WorkspaceWithOwner, error) {
	rows, err := db.db.QueryContext(ctx,
		`SELECT w.id, w.user_id, w.name, w.image, w.created_at, u.username
		   FROM workspaces w
		   JOIN users u ON u.id = w.user_id
		  ORDER BY w.created_at, w.id`)
	if err != nil {
		return nil, fmt.Errorf("storage: list all workspaces with owner: %w", mapError(err))
	}
	defer rows.Close()

	var out []WorkspaceWithOwner
	for rows.Next() {
		var (
			w         WorkspaceWithOwner
			createdAt string
		)
		if err := rows.Scan(&w.ID, &w.UserID, &w.Name, &w.Image, &createdAt, &w.Username); err != nil {
			return nil, fmt.Errorf("storage: list all workspaces with owner: scan: %w", err)
		}
		if w.CreatedAt, err = parseTime(createdAt); err != nil {
			return nil, err
		}
		out = append(out, w)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("storage: list all workspaces with owner: %w", err)
	}
	return out, nil
}

func collectWorkspaces(rows *sql.Rows, op string) ([]Workspace, error) {
	var wss []Workspace
	for rows.Next() {
		w, err := scanWorkspace(rows.Scan)
		if err != nil {
			return nil, fmt.Errorf("storage: %s: %w", op, err)
		}
		wss = append(wss, *w)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("storage: %s: %w", op, err)
	}
	return wss, nil
}

// DeleteWorkspace deletes the workspace with the given id. Returns ErrNotFound
// if absent.
func (db *DB) DeleteWorkspace(ctx context.Context, id string) error {
	return db.deleteByID(ctx, "workspaces", "delete workspace", id)
}
