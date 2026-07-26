package workspace

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"errors"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/crypto/ssh"

	"github.com/longlodw/vessel/internal/storage"
)

// genKey returns a valid ed25519 authorized-key line (no comment, no newline).
func genKey(t *testing.T) string {
	t.Helper()
	pub, _, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatalf("generate ed25519 key: %v", err)
	}
	sshPub, err := ssh.NewPublicKey(pub)
	if err != nil {
		t.Fatalf("ssh.NewPublicKey: %v", err)
	}
	return strings.TrimRight(string(ssh.MarshalAuthorizedKey(sshPub)), "\n")
}

func newTestService(t *testing.T) (*Service, *storage.DB) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "vessel.db")
	db, err := storage.Open(path)
	if err != nil {
		t.Fatalf("storage.Open: %v", err)
	}
	t.Cleanup(func() {
		if err := db.Close(); err != nil {
			t.Errorf("Close: %v", err)
		}
	})
	svc := NewService(db, Config{DataDir: "/var/lib/vessel", ContainerPath: "/workspace"})
	return svc, db
}

func TestAuthenticate(t *testing.T) {
	ctx := context.Background()
	svc, db := newTestService(t)

	user, err := db.CreateUser(ctx, "alice")
	if err != nil {
		t.Fatalf("CreateUser: %v", err)
	}
	knownKey := genKey(t)
	if _, err := db.AddKey(ctx, user.ID, knownKey); err != nil {
		t.Fatalf("AddKey: %v", err)
	}
	unknownKey := genKey(t)

	tests := []struct {
		name       string
		rawKey     string
		wantErr    bool
		wantNotFnd bool
		wantUserID string
	}{
		{name: "known key", rawKey: knownKey, wantUserID: user.ID},
		{name: "known key with comment", rawKey: knownKey + " alice@host", wantUserID: user.ID},
		{name: "unknown key", rawKey: unknownKey, wantErr: true, wantNotFnd: true},
		{name: "garbage key", rawKey: "not a key", wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := svc.Authenticate(ctx, tt.rawKey)
			if tt.wantErr {
				if err == nil {
					t.Fatalf("Authenticate(%q) expected error, got nil", tt.rawKey)
				}
				if tt.wantNotFnd && !errors.Is(err, storage.ErrNotFound) {
					t.Errorf("Authenticate(%q) error = %v, want ErrNotFound", tt.rawKey, err)
				}
				return
			}
			if err != nil {
				t.Fatalf("Authenticate(%q) unexpected error: %v", tt.rawKey, err)
			}
			if got.ID != tt.wantUserID {
				t.Errorf("Authenticate(%q) user id = %q, want %q", tt.rawKey, got.ID, tt.wantUserID)
			}
		})
	}
}

func TestResolve(t *testing.T) {
	ctx := context.Background()
	svc, db := newTestService(t)

	alice, err := db.CreateUser(ctx, "alice")
	if err != nil {
		t.Fatalf("CreateUser alice: %v", err)
	}
	bob, err := db.CreateUser(ctx, "bob")
	if err != nil {
		t.Fatalf("CreateUser bob: %v", err)
	}
	ws, err := db.CreateWorkspace(ctx, alice.ID, "rust", "vessel/rust:latest")
	if err != nil {
		t.Fatalf("CreateWorkspace: %v", err)
	}

	tests := []struct {
		name      string
		userID    string
		wsName    string
		wantErr   bool
		wantImage string
		wantBind  string
	}{
		{
			name:      "owned",
			userID:    alice.ID,
			wsName:    "rust",
			wantImage: "vessel/rust:latest",
			wantBind:  svc.StoragePath(ws.ID) + ":/workspace",
		},
		{name: "not owned", userID: bob.ID, wsName: "rust", wantErr: true},
		{name: "nonexistent", userID: alice.ID, wsName: "python", wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			resp, err := svc.Resolve(ctx, tt.userID, tt.wsName)
			if tt.wantErr {
				if err == nil {
					t.Fatalf("Resolve expected error, got nil")
				}
				if !errors.Is(err, storage.ErrNotFound) {
					t.Errorf("Resolve error = %v, want ErrNotFound", err)
				}
				return
			}
			if err != nil {
				t.Fatalf("Resolve unexpected error: %v", err)
			}
			gotImage := resp.Config.Docker.Execution.Container.Image
			if gotImage != tt.wantImage {
				t.Errorf("image = %q, want %q", gotImage, tt.wantImage)
			}
			binds := resp.Config.Docker.Execution.Host.Binds
			if len(binds) != 1 {
				t.Fatalf("binds = %v, want exactly one", binds)
			}
			if binds[0] != tt.wantBind {
				t.Errorf("bind = %q, want %q", binds[0], tt.wantBind)
			}
		})
	}
}

func TestStoragePath(t *testing.T) {
	svc := NewService(nil, Config{DataDir: "/var/lib/vessel", ContainerPath: "/workspace"})
	got := svc.StoragePath("abc-123")
	want := filepath.Join("/var/lib/vessel", "workspaces", "abc-123")
	if got != want {
		t.Errorf("StoragePath = %q, want %q", got, want)
	}
}
