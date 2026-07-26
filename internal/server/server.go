// Package server implements the two ContainerSSH HTTP webhooks (pubkey auth and
// config) on top of a workspace.Service.
package server

import (
	"encoding/json"
	"errors"
	"net/http"

	"github.com/longlodw/vessel/internal/containerssh"
	"github.com/longlodw/vessel/internal/workspace"
)

// New returns an http.Handler (a *http.ServeMux) exposing the two ContainerSSH
// webhooks. The routes are fixed; the deploy config must match them:
//
//	POST /pubkey   -> auth (pubkey) webhook
//	POST /config   -> config webhook
func New(svc *workspace.Service) http.Handler {
	h := &handler{svc: svc}
	mux := http.NewServeMux()
	// Method-prefixed patterns: the mux itself returns 405 for other methods.
	mux.HandleFunc("POST /pubkey", h.pubkey)
	mux.HandleFunc("POST /config", h.config)
	return mux
}

type handler struct {
	svc *workspace.Service
}

// pubkey implements the auth webhook. It always replies HTTP 200 on a
// well-formed request; the success field carries the authentication result.
func (h *handler) pubkey(w http.ResponseWriter, r *http.Request) {
	var req containerssh.AuthRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid request body", http.StatusBadRequest)
		return
	}

	user, err := h.svc.Authenticate(r.Context(), req.PublicKey)
	if err != nil {
		// Unknown key (or unparseable key) is a normal negative result.
		writeJSON(w, http.StatusOK, containerssh.AuthResponse{Success: false})
		return
	}

	writeJSON(w, http.StatusOK, containerssh.AuthResponse{
		Success:               true,
		AuthenticatedUsername: user.Username,
		Metadata: map[string]containerssh.MetadataValue{
			containerssh.MetadataUserID: {Value: user.ID, Sensitive: false},
		},
	})
}

// config implements the config webhook. On success it returns HTTP 200 with the
// partial ContainerSSH config; on denial (not owned / not found) it returns 403.
func (h *handler) config(w http.ResponseWriter, r *http.Request) {
	var req containerssh.ConfigRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid request body", http.StatusBadRequest)
		return
	}

	userID, err := h.userID(r, req)
	if err != nil {
		respondErr(w, err)
		return
	}

	resp, err := h.svc.Resolve(r.Context(), userID, req.Username)
	if err != nil {
		respondErr(w, err)
		return
	}

	writeJSON(w, http.StatusOK, resp)
}

// respondErr maps a workspace error to an HTTP status: a denial (unknown user
// or workspace not owned / not found) is 403; anything else is 500. The client
// sees only a generic message.
func respondErr(w http.ResponseWriter, err error) {
	if errors.Is(err, workspace.ErrNotFound) {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	http.Error(w, "internal error", http.StatusInternalServerError)
}

// userID resolves the user id for a config request, preferring the metadata
// carried from the auth webhook and falling back to a lookup by
// authenticatedUsername.
func (h *handler) userID(r *http.Request, req containerssh.ConfigRequest) (string, error) {
	if mv, ok := req.Metadata[containerssh.MetadataUserID]; ok && mv.Value != "" {
		return mv.Value, nil
	}
	return h.svc.UserIDForName(r.Context(), req.AuthenticatedUsername)
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
