// Package layout is the single source of truth for the on-disk layout of
// Vessel state. Both the provisioning side (admin) and the mounting side
// (workspace) derive paths from here so they can never drift.
package layout

import "path/filepath"

// WorkspaceDir returns the persistent data directory for a workspace given the
// Vessel data root and the workspace id: <dataDir>/workspaces/<id>. The
// workspace id is the stable directory name (see docs/design.md).
func WorkspaceDir(dataDir, id string) string {
	return filepath.Join(dataDir, "workspaces", id)
}
