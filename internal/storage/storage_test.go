package storage

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
)

func newTestDB(t *testing.T) *DB {
	t.Helper()
	path := filepath.Join(t.TempDir(), "vessel.db")
	db, err := Open(path)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() {
		if err := db.Close(); err != nil {
			t.Errorf("Close: %v", err)
		}
	})
	return db
}

func TestCreateAndGetUser(t *testing.T) {
	ctx := context.Background()
	db := newTestDB(t)

	u, err := db.CreateUser(ctx, "alice")
	if err != nil {
		t.Fatalf("CreateUser: %v", err)
	}
	if u.ID == "" {
		t.Fatal("CreateUser returned empty ID")
	}
	if u.Username != "alice" {
		t.Errorf("Username = %q, want alice", u.Username)
	}
	if u.CreatedAt.IsZero() {
		t.Error("CreatedAt is zero")
	}
	if u.CreatedAt.Location().String() != "UTC" {
		t.Errorf("CreatedAt location = %s, want UTC", u.CreatedAt.Location())
	}

	tests := []struct {
		name string
		get  func() (*User, error)
	}{
		{"by id", func() (*User, error) { return db.GetUserByID(ctx, u.ID) }},
		{"by username", func() (*User, error) { return db.GetUserByUsername(ctx, "alice") }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := tt.get()
			if err != nil {
				t.Fatalf("get: %v", err)
			}
			if got.ID != u.ID || got.Username != u.Username {
				t.Errorf("got %+v, want %+v", got, u)
			}
			if !got.CreatedAt.Equal(u.CreatedAt) {
				t.Errorf("CreatedAt = %v, want %v", got.CreatedAt, u.CreatedAt)
			}
		})
	}
}

func TestCreateUserConflict(t *testing.T) {
	ctx := context.Background()
	db := newTestDB(t)

	if _, err := db.CreateUser(ctx, "alice"); err != nil {
		t.Fatalf("CreateUser: %v", err)
	}
	_, err := db.CreateUser(ctx, "alice")
	if !errors.Is(err, ErrConflict) {
		t.Fatalf("duplicate username: got %v, want ErrConflict", err)
	}
}

func TestGetUserNotFound(t *testing.T) {
	ctx := context.Background()
	db := newTestDB(t)

	tests := []struct {
		name string
		get  func() (*User, error)
	}{
		{"by id", func() (*User, error) { return db.GetUserByID(ctx, "nope") }},
		{"by username", func() (*User, error) { return db.GetUserByUsername(ctx, "nope") }},
		{"by public key", func() (*User, error) { return db.GetUserByPublicKey(ctx, "nope") }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := tt.get(); !errors.Is(err, ErrNotFound) {
				t.Errorf("got %v, want ErrNotFound", err)
			}
		})
	}
}

func TestListUsers(t *testing.T) {
	ctx := context.Background()
	db := newTestDB(t)

	if got, err := db.ListUsers(ctx); err != nil || len(got) != 0 {
		t.Fatalf("ListUsers empty: got %v, err %v", got, err)
	}
	for _, name := range []string{"alice", "bob"} {
		if _, err := db.CreateUser(ctx, name); err != nil {
			t.Fatalf("CreateUser(%s): %v", name, err)
		}
	}
	got, err := db.ListUsers(ctx)
	if err != nil {
		t.Fatalf("ListUsers: %v", err)
	}
	if len(got) != 2 {
		t.Fatalf("ListUsers len = %d, want 2", len(got))
	}
}

func TestDeleteUser(t *testing.T) {
	ctx := context.Background()
	db := newTestDB(t)

	u, err := db.CreateUser(ctx, "alice")
	if err != nil {
		t.Fatalf("CreateUser: %v", err)
	}
	if err := db.DeleteUser(ctx, u.ID); err != nil {
		t.Fatalf("DeleteUser: %v", err)
	}
	if err := db.DeleteUser(ctx, u.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("delete missing user: got %v, want ErrNotFound", err)
	}
}

func TestAddKeyAndLookup(t *testing.T) {
	ctx := context.Background()
	db := newTestDB(t)

	u, err := db.CreateUser(ctx, "alice")
	if err != nil {
		t.Fatalf("CreateUser: %v", err)
	}
	const pubKey = "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAtestkeybody alice"

	k, err := db.AddKey(ctx, u.ID, pubKey)
	if err != nil {
		t.Fatalf("AddKey: %v", err)
	}
	if k.ID == "" || k.UserID != u.ID || k.PublicKey != pubKey {
		t.Errorf("AddKey returned %+v", k)
	}

	got, err := db.GetUserByPublicKey(ctx, pubKey)
	if err != nil {
		t.Fatalf("GetUserByPublicKey: %v", err)
	}
	if got.ID != u.ID {
		t.Errorf("resolved user ID = %s, want %s", got.ID, u.ID)
	}

	keys, err := db.ListKeys(ctx, u.ID)
	if err != nil {
		t.Fatalf("ListKeys: %v", err)
	}
	if len(keys) != 1 || keys[0].ID != k.ID {
		t.Errorf("ListKeys = %+v, want single key %s", keys, k.ID)
	}
}

func TestAddKeyConflict(t *testing.T) {
	ctx := context.Background()
	db := newTestDB(t)

	u1, err := db.CreateUser(ctx, "alice")
	if err != nil {
		t.Fatalf("CreateUser alice: %v", err)
	}
	u2, err := db.CreateUser(ctx, "bob")
	if err != nil {
		t.Fatalf("CreateUser bob: %v", err)
	}
	const pubKey = "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAsharedkey"

	if _, err := db.AddKey(ctx, u1.ID, pubKey); err != nil {
		t.Fatalf("AddKey u1: %v", err)
	}
	if _, err := db.AddKey(ctx, u2.ID, pubKey); !errors.Is(err, ErrConflict) {
		t.Errorf("duplicate public key: got %v, want ErrConflict", err)
	}
}

func TestDeleteKey(t *testing.T) {
	ctx := context.Background()
	db := newTestDB(t)

	u, err := db.CreateUser(ctx, "alice")
	if err != nil {
		t.Fatalf("CreateUser: %v", err)
	}
	k, err := db.AddKey(ctx, u.ID, "ssh-ed25519 AAAAkeybody")
	if err != nil {
		t.Fatalf("AddKey: %v", err)
	}
	if err := db.DeleteKey(ctx, k.ID); err != nil {
		t.Fatalf("DeleteKey: %v", err)
	}
	if err := db.DeleteKey(ctx, k.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("delete missing key: got %v, want ErrNotFound", err)
	}
}

func TestWorkspaceCreateAndGet(t *testing.T) {
	ctx := context.Background()
	db := newTestDB(t)

	u, err := db.CreateUser(ctx, "alice")
	if err != nil {
		t.Fatalf("CreateUser: %v", err)
	}
	w, err := db.CreateWorkspace(ctx, u.ID, "rust", "vessel/rust:latest")
	if err != nil {
		t.Fatalf("CreateWorkspace: %v", err)
	}
	if w.ID == "" || w.UserID != u.ID || w.Name != "rust" || w.Image != "vessel/rust:latest" {
		t.Errorf("CreateWorkspace returned %+v", w)
	}

	got, err := db.GetWorkspaceByUserAndName(ctx, u.ID, "rust")
	if err != nil {
		t.Fatalf("GetWorkspaceByUserAndName: %v", err)
	}
	if got.ID != w.ID {
		t.Errorf("got workspace ID %s, want %s", got.ID, w.ID)
	}

	if _, err := db.GetWorkspaceByUserAndName(ctx, u.ID, "nope"); !errors.Is(err, ErrNotFound) {
		t.Errorf("missing workspace: got %v, want ErrNotFound", err)
	}
}

func TestWorkspaceUniqueConflict(t *testing.T) {
	ctx := context.Background()
	db := newTestDB(t)

	alice, err := db.CreateUser(ctx, "alice")
	if err != nil {
		t.Fatalf("CreateUser alice: %v", err)
	}
	bob, err := db.CreateUser(ctx, "bob")
	if err != nil {
		t.Fatalf("CreateUser bob: %v", err)
	}

	if _, err := db.CreateWorkspace(ctx, alice.ID, "rust", "img"); err != nil {
		t.Fatalf("CreateWorkspace alice/rust: %v", err)
	}
	// Same (user, name) conflicts.
	if _, err := db.CreateWorkspace(ctx, alice.ID, "rust", "img2"); !errors.Is(err, ErrConflict) {
		t.Errorf("duplicate (user,name): got %v, want ErrConflict", err)
	}
	// Same name under a different user is allowed.
	if _, err := db.CreateWorkspace(ctx, bob.ID, "rust", "img"); err != nil {
		t.Errorf("bob/rust should be allowed: %v", err)
	}
}

func TestListWorkspaces(t *testing.T) {
	ctx := context.Background()
	db := newTestDB(t)

	alice, err := db.CreateUser(ctx, "alice")
	if err != nil {
		t.Fatalf("CreateUser alice: %v", err)
	}
	bob, err := db.CreateUser(ctx, "bob")
	if err != nil {
		t.Fatalf("CreateUser bob: %v", err)
	}
	if _, err := db.CreateWorkspace(ctx, alice.ID, "rust", "img"); err != nil {
		t.Fatalf("CreateWorkspace: %v", err)
	}
	if _, err := db.CreateWorkspace(ctx, alice.ID, "python", "img"); err != nil {
		t.Fatalf("CreateWorkspace: %v", err)
	}
	if _, err := db.CreateWorkspace(ctx, bob.ID, "go", "img"); err != nil {
		t.Fatalf("CreateWorkspace: %v", err)
	}

	aliceWs, err := db.ListWorkspaces(ctx, alice.ID)
	if err != nil {
		t.Fatalf("ListWorkspaces: %v", err)
	}
	if len(aliceWs) != 2 {
		t.Errorf("alice workspaces = %d, want 2", len(aliceWs))
	}

	all, err := db.ListAllWorkspaces(ctx)
	if err != nil {
		t.Fatalf("ListAllWorkspaces: %v", err)
	}
	if len(all) != 3 {
		t.Errorf("all workspaces = %d, want 3", len(all))
	}
}

func TestDeleteWorkspace(t *testing.T) {
	ctx := context.Background()
	db := newTestDB(t)

	u, err := db.CreateUser(ctx, "alice")
	if err != nil {
		t.Fatalf("CreateUser: %v", err)
	}
	w, err := db.CreateWorkspace(ctx, u.ID, "rust", "img")
	if err != nil {
		t.Fatalf("CreateWorkspace: %v", err)
	}
	if err := db.DeleteWorkspace(ctx, w.ID); err != nil {
		t.Fatalf("DeleteWorkspace: %v", err)
	}
	if err := db.DeleteWorkspace(ctx, w.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("delete missing workspace: got %v, want ErrNotFound", err)
	}
}

func TestCascadeDelete(t *testing.T) {
	ctx := context.Background()
	db := newTestDB(t)

	u, err := db.CreateUser(ctx, "alice")
	if err != nil {
		t.Fatalf("CreateUser: %v", err)
	}
	const pubKey = "ssh-ed25519 AAAAcascadekey"
	if _, err := db.AddKey(ctx, u.ID, pubKey); err != nil {
		t.Fatalf("AddKey: %v", err)
	}
	if _, err := db.CreateWorkspace(ctx, u.ID, "rust", "img"); err != nil {
		t.Fatalf("CreateWorkspace: %v", err)
	}

	if err := db.DeleteUser(ctx, u.ID); err != nil {
		t.Fatalf("DeleteUser: %v", err)
	}

	// Keys and workspaces must be gone (ON DELETE CASCADE).
	if _, err := db.GetUserByPublicKey(ctx, pubKey); !errors.Is(err, ErrNotFound) {
		t.Errorf("key after cascade: got %v, want ErrNotFound", err)
	}
	if keys, err := db.ListKeys(ctx, u.ID); err != nil || len(keys) != 0 {
		t.Errorf("ListKeys after cascade: got %v (err %v), want empty", keys, err)
	}
	if ws, err := db.ListWorkspaces(ctx, u.ID); err != nil || len(ws) != 0 {
		t.Errorf("ListWorkspaces after cascade: got %v (err %v), want empty", ws, err)
	}
}
