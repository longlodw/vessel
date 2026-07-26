// Package keyutil provides SSH public-key normalization so that the same key
// always yields the same canonical authorized-key string.
package keyutil

import (
	"fmt"
	"strings"

	"golang.org/x/crypto/ssh"
)

// Normalize parses an SSH public key in authorized_keys form (optionally with
// comment/options) and returns the canonical "type base64" authorized-key
// string (no comment, no trailing newline). Used by admin on add and by the
// server on webhook lookup so the SAME key always yields the SAME string.
func Normalize(raw string) (string, error) {
	pub, _, _, _, err := ssh.ParseAuthorizedKey([]byte(raw))
	if err != nil {
		return "", fmt.Errorf("keyutil: parse authorized key: %w", err)
	}
	marshaled := ssh.MarshalAuthorizedKey(pub)
	return strings.TrimRight(string(marshaled), "\n"), nil
}
