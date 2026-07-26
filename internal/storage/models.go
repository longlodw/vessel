package storage

import "time"

// User is a Vessel user, identified by SSH public keys.
type User struct {
	ID        string
	Username  string
	CreatedAt time.Time
}

// SSHKey is a public key registered to a user. The normalized authorized-key
// string is unique across all users.
type SSHKey struct {
	ID        string
	UserID    string
	PublicKey string // normalized authorized-key string
	CreatedAt time.Time
}

// Workspace is a container workspace definition owned by a user. Its ID is the
// on-disk directory name.
type Workspace struct {
	ID        string
	UserID    string
	Name      string
	Image     string
	CreatedAt time.Time
}
