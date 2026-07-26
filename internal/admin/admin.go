// Package admin implements administrative operations for Vessel: user, SSH
// key, and workspace CRUD, including the filesystem side effects for
// workspaces.
package admin

import (
	"context"
	"fmt"
	"os"

	"github.com/longlodw/vessel/internal/keyutil"
	"github.com/longlodw/vessel/internal/layout"
	"github.com/longlodw/vessel/internal/storage"
)

// Admin wraps a *storage.DB and the base data directory used for workspace
// storage.
type Admin struct {
	db      *storage.DB
	DataDir string
}

// New returns an Admin backed by db, storing workspace data under dataDir.
func New(db *storage.DB, dataDir string) *Admin {
	return &Admin{db: db, DataDir: dataDir}
}

// CreateUser creates a new user with the given username.
func (a *Admin) CreateUser(ctx context.Context, username string) (*storage.User, error) {
	u, err := a.db.CreateUser(ctx, username)
	if err != nil {
		return nil, fmt.Errorf("admin: create user %q: %w", username, err)
	}
	return u, nil
}

// ListUsers returns all users.
func (a *Admin) ListUsers(ctx context.Context) ([]storage.User, error) {
	users, err := a.db.ListUsers(ctx)
	if err != nil {
		return nil, fmt.Errorf("admin: list users: %w", err)
	}
	return users, nil
}

// resolveUser looks up a user by username, returning a clear error wrapping
// storage.ErrNotFound if no such user exists.
func (a *Admin) resolveUser(ctx context.Context, username string) (*storage.User, error) {
	u, err := a.db.GetUserByUsername(ctx, username)
	if err != nil {
		return nil, fmt.Errorf("admin: no such user %q: %w", username, err)
	}
	return u, nil
}

// AddKey normalizes rawKey and registers it for the user with the given
// username. rawKey is the contents of a .pub file (may contain a comment).
func (a *Admin) AddKey(ctx context.Context, username, rawKey string) (*storage.SSHKey, error) {
	user, err := a.resolveUser(ctx, username)
	if err != nil {
		return nil, err
	}
	normalized, err := keyutil.Normalize(rawKey)
	if err != nil {
		return nil, fmt.Errorf("admin: normalize key for user %q: %w", username, err)
	}
	key, err := a.db.AddKey(ctx, user.ID, normalized)
	if err != nil {
		return nil, fmt.Errorf("admin: add key for user %q: %w", username, err)
	}
	return key, nil
}

// ListKeys returns all keys registered for the user with the given username.
func (a *Admin) ListKeys(ctx context.Context, username string) ([]storage.SSHKey, error) {
	user, err := a.resolveUser(ctx, username)
	if err != nil {
		return nil, err
	}
	keys, err := a.db.ListKeys(ctx, user.ID)
	if err != nil {
		return nil, fmt.Errorf("admin: list keys for user %q: %w", username, err)
	}
	return keys, nil
}

// CreateWorkspace creates a workspace named name (running image) owned by the
// user with the given username, and creates the corresponding on-disk
// directory DataDir/workspaces/<id>. If directory creation fails, the DB row
// is deleted again so state stays consistent.
func (a *Admin) CreateWorkspace(ctx context.Context, username, name, image string) (*storage.Workspace, error) {
	user, err := a.resolveUser(ctx, username)
	if err != nil {
		return nil, err
	}
	ws, err := a.db.CreateWorkspace(ctx, user.ID, name, image)
	if err != nil {
		return nil, fmt.Errorf("admin: create workspace %q for user %q: %w", name, username, err)
	}
	dir := layout.WorkspaceDir(a.DataDir, ws.ID)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		if delErr := a.db.DeleteWorkspace(ctx, ws.ID); delErr != nil {
			return nil, fmt.Errorf("admin: create workspace dir %q: %w (rollback also failed: %v)", dir, err, delErr)
		}
		return nil, fmt.Errorf("admin: create workspace dir %q: %w", dir, err)
	}
	return ws, nil
}

// ListWorkspaces returns all workspaces owned by the user with the given
// username.
func (a *Admin) ListWorkspaces(ctx context.Context, username string) ([]storage.Workspace, error) {
	user, err := a.resolveUser(ctx, username)
	if err != nil {
		return nil, err
	}
	wss, err := a.db.ListWorkspaces(ctx, user.ID)
	if err != nil {
		return nil, fmt.Errorf("admin: list workspaces for user %q: %w", username, err)
	}
	return wss, nil
}

// ListAllWorkspaces returns every workspace across all users, each joined with
// its owner's username.
func (a *Admin) ListAllWorkspaces(ctx context.Context) ([]storage.WorkspaceWithOwner, error) {
	wss, err := a.db.ListAllWorkspacesWithOwner(ctx)
	if err != nil {
		return nil, fmt.Errorf("admin: list all workspaces: %w", err)
	}
	return wss, nil
}
