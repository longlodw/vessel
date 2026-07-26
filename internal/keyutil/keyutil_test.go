package keyutil

import (
	"crypto/ed25519"
	"crypto/rand"
	"strings"
	"testing"

	"golang.org/x/crypto/ssh"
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

func TestNormalize(t *testing.T) {
	base := genKey(t)

	canonical, err := Normalize(base)
	if err != nil {
		t.Fatalf("Normalize(base) error: %v", err)
	}
	if canonical == "" {
		t.Fatal("Normalize returned empty string")
	}
	// Canonical form must equal the comment-free key and carry no trailing newline.
	if canonical != base {
		t.Errorf("Normalize(base) = %q, want %q", canonical, base)
	}
	if strings.HasSuffix(canonical, "\n") {
		t.Error("canonical form has trailing newline")
	}

	tests := []struct {
		name string
		raw  string
	}{
		{name: "no comment", raw: base},
		{name: "with comment", raw: base + " alice@host"},
		{name: "with trailing newline", raw: base + "\n"},
		{name: "with comment and newline", raw: base + " some comment here\n"},
		{name: "leading and trailing whitespace", raw: "  " + base + "  "},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := Normalize(tt.raw)
			if err != nil {
				t.Fatalf("Normalize(%q) unexpected error: %v", tt.raw, err)
			}
			if got != canonical {
				t.Errorf("Normalize(%q) = %q, want %q", tt.raw, got, canonical)
			}
		})
	}
}

func TestNormalizeInvalid(t *testing.T) {
	tests := []struct {
		name string
		raw  string
	}{
		{name: "empty", raw: ""},
		{name: "garbage", raw: "not a key at all"},
		{name: "type only", raw: "ssh-ed25519"},
		{name: "bad base64", raw: "ssh-ed25519 !!!!notbase64!!!!"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := Normalize(tt.raw); err == nil {
				t.Errorf("Normalize(%q) expected error, got nil", tt.raw)
			}
		})
	}
}
