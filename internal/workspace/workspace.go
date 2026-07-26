// Package workspace implements the resolution and authorization logic behind
// both ContainerSSH webhooks: mapping SSH public keys to users (auth webhook)
// and authorizing + building the workspace configuration (config webhook).
package workspace

import (
	"context"
	"fmt"

	"github.com/longlodw/vessel/internal/containerssh"
	"github.com/longlodw/vessel/internal/keyutil"
	"github.com/longlodw/vessel/internal/layout"
	"github.com/longlodw/vessel/internal/storage"
)

// ErrNotFound is returned by Resolve and UserIDForName when the requested user
// or workspace does not exist or is not owned by the user. The server matches
// on this to decide denial, so the HTTP layer depends only on this package. It
// is the same sentinel storage returns.
var ErrNotFound = storage.ErrNotFound

// Config holds the deployment-level paths used when resolving workspaces.
type Config struct {
	// DataDir is the Vessel state root (platform-derived; see cmd/vessel).
	// Workspace data lives in DataDir/workspaces/<id>.
	DataDir string
	// ContainerPath is the mount point inside the container, e.g. /workspace.
	ContainerPath string
}

// Service provides workspace resolution and authorization on top of storage.
type Service struct {
	db  *storage.DB
	cfg Config
}

// NewService returns a Service backed by db and configured with cfg.
func NewService(db *storage.DB, cfg Config) *Service {
	return &Service{db: db, cfg: cfg}
}

// Authenticate resolves an SSH public key (raw authorized-key form) to a user.
// It normalizes via keyutil, then looks the key up in storage. It returns a
// wrapped storage.ErrNotFound if the key is unknown.
func (s *Service) Authenticate(ctx context.Context, rawPublicKey string) (*storage.User, error) {
	normalized, err := keyutil.Normalize(rawPublicKey)
	if err != nil {
		return nil, fmt.Errorf("workspace: normalize public key: %w", err)
	}
	user, err := s.db.GetUserByPublicKey(ctx, normalized)
	if err != nil {
		return nil, fmt.Errorf("workspace: authenticate: %w", err)
	}
	return user, nil
}

// UserIDForName resolves a Vessel username to its user id. It returns a wrapped
// storage.ErrNotFound if no such user exists. It exists so the server can turn
// an authenticatedUsername (echoed by ContainerSSH) into a user id without
// importing storage queries directly.
func (s *Service) UserIDForName(ctx context.Context, username string) (string, error) {
	user, err := s.db.GetUserByUsername(ctx, username)
	if err != nil {
		return "", fmt.Errorf("workspace: user id for name: %w", err)
	}
	return user.ID, nil
}

// Resolve authorizes that the user identified by userID owns a workspace named
// name, then builds the ContainerSSH partial config selecting the workspace
// image and bind-mounting its persistent storage path to ContainerPath. It
// returns a wrapped storage.ErrNotFound if the workspace does not exist or is
// not owned by the user.
func (s *Service) Resolve(ctx context.Context, userID, name string) (containerssh.ConfigResponse, error) {
	ws, err := s.db.GetWorkspaceByUserAndName(ctx, userID, name)
	if err != nil {
		return containerssh.ConfigResponse{}, fmt.Errorf("workspace: resolve: %w", err)
	}

	bind := s.StoragePath(ws.ID) + ":" + s.cfg.ContainerPath
	resp := containerssh.ConfigResponse{
		Config: containerssh.AppConfig{
			Docker: containerssh.DockerConfig{
				Execution: containerssh.DockerExecution{
					Container: containerssh.ContainerConfig{
						Image: ws.Image,
					},
					Host: containerssh.HostConfig{
						Binds: []string{bind},
					},
				},
			},
		},
	}
	return resp, nil
}

// StoragePath returns the on-disk path for a workspace's persistent data:
// DataDir/workspaces/<workspaceID>.
func (s *Service) StoragePath(workspaceID string) string {
	return layout.WorkspaceDir(s.cfg.DataDir, workspaceID)
}
