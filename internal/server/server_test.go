package server

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/crypto/ssh"

	"github.com/longlodw/vessel/internal/containerssh"
	"github.com/longlodw/vessel/internal/storage"
	"github.com/longlodw/vessel/internal/workspace"
)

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

type fixture struct {
	srv       *httptest.Server
	user      *storage.User
	workspace *storage.Workspace
	knownKey  string
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "vessel.db")
	db, err := storage.Open(path)
	if err != nil {
		t.Fatalf("storage.Open: %v", err)
	}
	t.Cleanup(func() { db.Close() })

	user, err := db.CreateUser(ctx, "alice")
	if err != nil {
		t.Fatalf("CreateUser: %v", err)
	}
	knownKey := genKey(t)
	if _, err := db.AddKey(ctx, user.ID, knownKey); err != nil {
		t.Fatalf("AddKey: %v", err)
	}
	ws, err := db.CreateWorkspace(ctx, user.ID, "rust", "vessel/rust:latest")
	if err != nil {
		t.Fatalf("CreateWorkspace: %v", err)
	}

	svc := workspace.NewService(db, workspace.Config{DataDir: "/var/lib/vessel", ContainerPath: "/workspace"})
	srv := httptest.NewServer(New(svc))
	t.Cleanup(srv.Close)

	return &fixture{srv: srv, user: user, workspace: ws, knownKey: knownKey}
}

func post(t *testing.T, url string, body any) *http.Response {
	t.Helper()
	var buf bytes.Buffer
	if s, ok := body.(string); ok {
		buf.WriteString(s)
	} else {
		if err := json.NewEncoder(&buf).Encode(body); err != nil {
			t.Fatalf("encode body: %v", err)
		}
	}
	resp, err := http.Post(url, "application/json", &buf)
	if err != nil {
		t.Fatalf("POST %s: %v", url, err)
	}
	return resp
}

func TestPubkeySuccess(t *testing.T) {
	f := newFixture(t)
	resp := post(t, f.srv.URL+"/pubkey", containerssh.AuthRequest{
		Username:  "rust",
		PublicKey: f.knownKey,
	})
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200", resp.StatusCode)
	}
	var out containerssh.AuthResponse
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if !out.Success {
		t.Error("success = false, want true")
	}
	if out.AuthenticatedUsername != "alice" {
		t.Errorf("authenticatedUsername = %q, want alice", out.AuthenticatedUsername)
	}
	mv, ok := out.Metadata[containerssh.MetadataUserID]
	if !ok {
		t.Fatalf("metadata missing %s", containerssh.MetadataUserID)
	}
	if mv.Value != f.user.ID {
		t.Errorf("metadata user id = %q, want %q", mv.Value, f.user.ID)
	}
}

func TestPubkeyUnknownKey(t *testing.T) {
	f := newFixture(t)
	resp := post(t, f.srv.URL+"/pubkey", containerssh.AuthRequest{
		Username:  "rust",
		PublicKey: genKey(t),
	})
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200", resp.StatusCode)
	}
	var out containerssh.AuthResponse
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if out.Success {
		t.Error("success = true, want false")
	}
}

func TestPubkeyMalformed(t *testing.T) {
	f := newFixture(t)
	resp := post(t, f.srv.URL+"/pubkey", "{not valid json")
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400", resp.StatusCode)
	}
}

func TestConfigSuccessViaMetadata(t *testing.T) {
	f := newFixture(t)
	resp := post(t, f.srv.URL+"/config", containerssh.ConfigRequest{
		Username:              "rust",
		AuthenticatedUsername: "alice",
		Metadata: map[string]containerssh.MetadataValue{
			containerssh.MetadataUserID: {Value: f.user.ID},
		},
	})
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200", resp.StatusCode)
	}
	var out containerssh.ConfigResponse
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if got := out.Config.Docker.Execution.Container.Image; got != "vessel/rust:latest" {
		t.Errorf("image = %q, want vessel/rust:latest", got)
	}
	binds := out.Config.Docker.Execution.Host.Binds
	wantBind := filepath.Join("/var/lib/vessel", "workspaces", f.workspace.ID) + ":/workspace"
	if len(binds) != 1 || binds[0] != wantBind {
		t.Errorf("binds = %v, want [%q]", binds, wantBind)
	}
}

func TestConfigSuccessViaUsername(t *testing.T) {
	f := newFixture(t)
	// No metadata: server must fall back to authenticatedUsername lookup.
	resp := post(t, f.srv.URL+"/config", containerssh.ConfigRequest{
		Username:              "rust",
		AuthenticatedUsername: "alice",
	})
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200", resp.StatusCode)
	}
}

func TestConfigDenial(t *testing.T) {
	f := newFixture(t)
	// Alice does not own a workspace named "python".
	resp := post(t, f.srv.URL+"/config", containerssh.ConfigRequest{
		Username:              "python",
		AuthenticatedUsername: "alice",
		Metadata: map[string]containerssh.MetadataValue{
			containerssh.MetadataUserID: {Value: f.user.ID},
		},
	})
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("status = %d, want 403", resp.StatusCode)
	}
}

func TestConfigMalformed(t *testing.T) {
	f := newFixture(t)
	resp := post(t, f.srv.URL+"/config", "{not valid json")
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400", resp.StatusCode)
	}
}

func TestMethodNotAllowed(t *testing.T) {
	f := newFixture(t)
	for _, path := range []string{"/pubkey", "/config"} {
		resp, err := http.Get(f.srv.URL + path)
		if err != nil {
			t.Fatalf("GET %s: %v", path, err)
		}
		resp.Body.Close()
		if resp.StatusCode != http.StatusMethodNotAllowed {
			t.Errorf("GET %s status = %d, want 405", path, resp.StatusCode)
		}
	}
}
