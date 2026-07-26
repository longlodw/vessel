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
	dsn := "file:" + path + "?" + url.Values{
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

func (db *DB) getUser(ctx context.Context, where string, arg any) (*User, error) {
	var (
		u         User
		createdAt string
	)
	err := db.db.QueryRowContext(ctx,
		`SELECT id, username, created_at FROM users WHERE `+where,
		arg,
	).Scan(&u.ID, &u.Username, &createdAt)
	if err != nil {
		return nil, mapError(err)
	}
	if u.CreatedAt, err = parseTime(createdAt); err != nil {
		return nil, err
	}
	return &u, nil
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
	var (
		u         User
		createdAt string
	)
	err := db.db.QueryRowContext(ctx,
		`SELECT u.id, u.username, u.created_at
		   FROM users u
		   JOIN ssh_keys k ON k.user_id = u.id
		  WHERE k.public_key = ?`,
		publicKey,
	).Scan(&u.ID, &u.Username, &createdAt)
	if err != nil {
		return nil, fmt.Errorf("storage: get user by public key: %w", mapError(err))
	}
	if u.CreatedAt, err = parseTime(createdAt); err != nil {
		return nil, err
	}
	return &u, nil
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
		var (
			u         User
			createdAt string
		)
		if err := rows.Scan(&u.ID, &u.Username, &createdAt); err != nil {
			return nil, fmt.Errorf("storage: list users: scan: %w", err)
		}
		if u.CreatedAt, err = parseTime(createdAt); err != nil {
			return nil, err
		}
		users = append(users, u)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("storage: list users: %w", err)
	}
	return users, nil
}

// DeleteUser deletes the user with the given id. Cascades to keys and
// workspaces. Returns ErrNotFound if no such user exists.
func (db *DB) DeleteUser(ctx context.Context, id string) error {
	res, err := db.db.ExecContext(ctx, `DELETE FROM users WHERE id = ?`, id)
	if err != nil {
		return fmt.Errorf("storage: delete user: %w", mapError(err))
	}
	n, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("storage: delete user: rows affected: %w", err)
	}
	if n == 0 {
		return fmt.Errorf("storage: delete user: %w", ErrNotFound)
	}
	return nil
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
	res, err := db.db.ExecContext(ctx, `DELETE FROM ssh_keys WHERE id = ?`, id)
	if err != nil {
		return fmt.Errorf("storage: delete key: %w", mapError(err))
	}
	n, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("storage: delete key: rows affected: %w", err)
	}
	if n == 0 {
		return fmt.Errorf("storage: delete key: %w", ErrNotFound)
	}
	return nil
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
	res, err := db.db.ExecContext(ctx, `DELETE FROM workspaces WHERE id = ?`, id)
	if err != nil {
		return fmt.Errorf("storage: delete workspace: %w", mapError(err))
	}
	n, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("storage: delete workspace: rows affected: %w", err)
	}
	if n == 0 {
		return fmt.Errorf("storage: delete workspace: %w", ErrNotFound)
	}
	return nil
}
