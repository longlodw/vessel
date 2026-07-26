package admin

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/longlodw/vessel/internal/storage"
)

// testPubKey is a valid ed25519 authorized-key line with a trailing comment,
// used to exercise keyutil.Normalize via AddKey.
const testPubKey = "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIBV1eeqvaTVAqtNP7wOfaWA2i0jvGGiUaHQ7C6oQrJ0N test@example"

func newTestAdmin(t *testing.T) *Admin {
	t.Helper()
	dbPath := filepath.Join(t.TempDir(), "vessel.db")
	db, err := storage.Open(dbPath)
	if err != nil {
		t.Fatalf("storage.Open: %v", err)
	}
	t.Cleanup(func() { db.Close() })
	dataDir := t.TempDir()
	return New(db, dataDir)
}

func TestCreateUserAndListUsers(t *testing.T) {
	ctx := context.Background()
	a := newTestAdmin(t)

	u, err := a.CreateUser(ctx, "alice")
	if err != nil {
		t.Fatalf("CreateUser: %v", err)
	}
	if u.Username != "alice" {
		t.Fatalf("Username = %q, want alice", u.Username)
	}

	users, err := a.ListUsers(ctx)
	if err != nil {
		t.Fatalf("ListUsers: %v", err)
	}
	found := false
	for _, got := range users {
		if got.ID == u.ID && got.Username == "alice" {
			found = true
		}
	}
	if !found {
		t.Fatalf("ListUsers = %+v, want to contain alice", users)
	}

	if _, err := a.CreateUser(ctx, "alice"); !errors.Is(err, storage.ErrConflict) {
		t.Fatalf("CreateUser duplicate: err = %v, want wrapping storage.ErrConflict", err)
	}
}

func TestAddKeyAndListKeys(t *testing.T) {
	ctx := context.Background()
	a := newTestAdmin(t)

	if _, err := a.CreateUser(ctx, "bob"); err != nil {
		t.Fatalf("CreateUser: %v", err)
	}

	key, err := a.AddKey(ctx, "bob", testPubKey+"\n")
	if err != nil {
		t.Fatalf("AddKey: %v", err)
	}
	wantNormalized := "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIBV1eeqvaTVAqtNP7wOfaWA2i0jvGGiUaHQ7C6oQrJ0N"
	if key.PublicKey != wantNormalized {
		t.Fatalf("PublicKey = %q, want %q", key.PublicKey, wantNormalized)
	}

	keys, err := a.ListKeys(ctx, "bob")
	if err != nil {
		t.Fatalf("ListKeys: %v", err)
	}
	if len(keys) != 1 || keys[0].PublicKey != wantNormalized {
		t.Fatalf("ListKeys = %+v, want single normalized key", keys)
	}

	if _, err := a.AddKey(ctx, "nobody", testPubKey); !errors.Is(err, storage.ErrNotFound) {
		t.Fatalf("AddKey unknown user: err = %v, want wrapping storage.ErrNotFound", err)
	}
}

func TestCreateWorkspaceAndListWorkspaces(t *testing.T) {
	ctx := context.Background()
	a := newTestAdmin(t)

	if _, err := a.CreateUser(ctx, "carol"); err != nil {
		t.Fatalf("CreateUser: %v", err)
	}

	ws, err := a.CreateWorkspace(ctx, "carol", "dev", "golang:1.26")
	if err != nil {
		t.Fatalf("CreateWorkspace: %v", err)
	}
	if ws.Name != "dev" || ws.Image != "golang:1.26" {
		t.Fatalf("Workspace = %+v, want name=dev image=golang:1.26", ws)
	}

	dir := filepath.Join(a.DataDir, "workspaces", ws.ID)
	info, err := os.Stat(dir)
	if err != nil {
		t.Fatalf("os.Stat(%q): %v", dir, err)
	}
	if !info.IsDir() {
		t.Fatalf("%q is not a directory", dir)
	}

	wss, err := a.ListWorkspaces(ctx, "carol")
	if err != nil {
		t.Fatalf("ListWorkspaces: %v", err)
	}
	if len(wss) != 1 || wss[0].ID != ws.ID {
		t.Fatalf("ListWorkspaces = %+v, want single workspace %+v", wss, ws)
	}
}

func TestUnknownUserErrors(t *testing.T) {
	ctx := context.Background()
	a := newTestAdmin(t)

	tests := []struct {
		name string
		fn   func() error
	}{
		{
			name: "AddKey",
			fn: func() error {
				_, err := a.AddKey(ctx, "ghost", testPubKey)
				return err
			},
		},
		{
			name: "ListKeys",
			fn: func() error {
				_, err := a.ListKeys(ctx, "ghost")
				return err
			},
		},
		{
			name: "CreateWorkspace",
			fn: func() error {
				_, err := a.CreateWorkspace(ctx, "ghost", "dev", "image")
				return err
			},
		},
		{
			name: "ListWorkspaces",
			fn: func() error {
				_, err := a.ListWorkspaces(ctx, "ghost")
				return err
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := tt.fn()
			if !errors.Is(err, storage.ErrNotFound) {
				t.Fatalf("%s: err = %v, want wrapping storage.ErrNotFound", tt.name, err)
			}
		})
	}
}
