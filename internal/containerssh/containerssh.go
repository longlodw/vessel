// Package containerssh contains the DTO types for the two ContainerSSH webhooks
// (pubkey auth and config). These are pure data types; JSON tags match the
// ContainerSSH integration contract in docs/design.md exactly.
package containerssh

// MetadataUserID is the metadata key under which the resolved Vessel user id is
// carried from the auth webhook to the config webhook.
const MetadataUserID = "vessel_user_id"

// MetadataValue is a single ContainerSSH metadata entry.
type MetadataValue struct {
	Value     string `json:"value"`
	Sensitive bool   `json:"sensitive"`
}

// --- auth (pubkey) webhook ---

// AuthRequest is the body ContainerSSH sends to the auth (pubkey) webhook.
type AuthRequest struct {
	Username      string `json:"username"` // = workspace name (not identity)
	RemoteAddress string `json:"remoteAddress"`
	ConnectionID  string `json:"connectionId"`
	PublicKey     string `json:"publicKey"` // authorized-key string
}

// AuthResponse is Vessel's reply to the auth (pubkey) webhook.
type AuthResponse struct {
	Success               bool                     `json:"success"`
	AuthenticatedUsername string                   `json:"authenticatedUsername,omitempty"`
	Metadata              map[string]MetadataValue `json:"metadata,omitempty"`
}

// --- config webhook ---

// ConfigRequest is the body ContainerSSH sends to the config webhook.
type ConfigRequest struct {
	Username              string                   `json:"username"` // workspace name
	AuthenticatedUsername string                   `json:"authenticatedUsername"`
	RemoteAddress         string                   `json:"remoteAddress"`
	ConnectionID          string                   `json:"connectionId"`
	ClientVersion         string                   `json:"clientVersion"`
	Metadata              map[string]MetadataValue `json:"metadata"`
}

// ConfigResponse is Vessel's reply to the config webhook.
type ConfigResponse struct {
	Config AppConfig `json:"config"`
}

// AppConfig is the partial ContainerSSH configuration returned to select the
// workspace image and mount its persistent storage.
type AppConfig struct {
	Docker DockerConfig `json:"docker"`
}

// DockerConfig is the docker backend section of the ContainerSSH config.
type DockerConfig struct {
	Execution DockerExecution `json:"execution"`
}

// DockerExecution holds the container and host execution settings.
type DockerExecution struct {
	Container ContainerConfig `json:"container"`
	Host      HostConfig      `json:"host"`
}

// ContainerConfig selects the container image.
type ContainerConfig struct {
	Image string `json:"image"`
}

// HostConfig holds host-level settings such as bind mounts.
type HostConfig struct {
	// Binds are "hostPath:containerPath" bind mounts.
	Binds []string `json:"binds,omitempty"`
}
