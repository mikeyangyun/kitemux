package server

import (
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"

	"github.com/mikeyangyun/kitemux/internal/remote"
	"github.com/mikeyangyun/kitemux/internal/session"
	"github.com/mikeyangyun/kitemux/internal/workspace"
)

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(value)
}

type failure struct {
	Error    string `json:"error"`
	Reserved bool   `json:"reserved,omitempty"`
}

// Do not expose SSH diagnostics, local paths or key material to HTTP clients.
func managementError(w http.ResponseWriter, err error, reserved bool) {
	status, message := 500, "Could not save the workspace. Refresh before taking further action."
	switch {
	case errors.Is(err, workspace.ErrInvalid):
		status, message = 400, "Check the host alias, session type, name and absolute directory."
	case errors.Is(err, workspace.ErrNotFound):
		status, message = 404, "This host or session is not in the workspace. Refresh the list."
	case errors.Is(err, session.ErrReserved):
		status, message = 409, "This name is already reserved. Check the original session or choose a new name."
	case errors.Is(err, workspace.ErrConflict):
		status, message = 409, "The item already exists or is in use. Refresh the list and check its sessions."
	case errors.Is(err, remote.ErrDirectory):
		status, message = 422, "The remote directory is missing or inaccessible. Check the path and permissions."
	case errors.Is(err, remote.ErrTmux):
		status, message = 422, "tmux is unavailable. Check the execution host’s non-interactive SSH PATH."
	case errors.Is(err, remote.ErrCodex):
		status, message = 422, "Codex CLI is unavailable. Install it on this host and check that codex --version works over SSH."
	case errors.Is(err, remote.ErrMissing):
		status, message = 410, "The original tmux session was not found. No replacement was created."
	case errors.Is(err, remote.ErrUnavailable):
		status, message = 502, "SSH could not confirm the result. Check connectivity, the host key and authentication."
	}
	if reserved {
		message += " The name is reserved. Check this session before starting more work."
	}
	writeJSON(w, status, failure{message, reserved})
}

func (c *Console) managementRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/hosts", func(w http.ResponseWriter, r *http.Request) {
		if !c.authorized(w, r) || r.Header.Get("Origin") != "" && !sameOrigin(w, r) {
			return
		}
		writeJSON(w, 200, c.workspace.Hosts())
	})
	mux.HandleFunc("POST /api/hosts", mutation(c, c.saveHost))
	mux.HandleFunc("PUT /api/hosts/{alias}", mutation(c, c.saveHost))
	mux.HandleFunc("POST /api/hosts/{alias}/probe", mutation(c, c.probeHost))
	mux.HandleFunc("DELETE /api/hosts/{alias}", mutation(c, c.removeHost))
	mux.HandleFunc("POST /api/sessions", mutation(c, c.startRun))
	mux.HandleFunc("POST /api/sessions/{name}/inspect", mutation(c, c.inspectRun))
	mux.HandleFunc("POST /api/sessions/{name}/stop", mutation(c, c.stopRun))
}

// All management writes require the console cookie, an exact browser origin
// and a single bounded JSON object. Each route accepts its own fixed schema.
func mutation[T any](c *Console, handle func(http.ResponseWriter, *http.Request, T)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !c.authorized(w, r) || !sameOrigin(w, r) {
			return
		}
		media, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
		if err != nil || media != "application/json" {
			writeJSON(w, 415, failure{Error: "Expected JSON."})
			return
		}
		var body *T
		decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<10))
		decoder.DisallowUnknownFields()
		if decoder.Decode(&body) != nil || body == nil || decoder.Decode(new(any)) != io.EOF {
			writeJSON(w, 400, failure{Error: "Invalid request body."})
			return
		}
		handle(w, r, *body)
	}
}

func (c *Console) saveHost(w http.ResponseWriter, r *http.Request, h workspace.Host) {
	edit := r.Method == http.MethodPut
	if edit && h.Alias != r.PathValue("alias") {
		managementError(w, workspace.ErrInvalid, false)
		return
	}
	if err := c.workspace.SaveHost(h, edit); err != nil {
		managementError(w, err, false)
		return
	}
	status := http.StatusCreated
	if edit {
		status = http.StatusOK
	}
	writeJSON(w, status, h)
}

func (c *Console) probeHost(w http.ResponseWriter, r *http.Request, _ struct{}) {
	if err := c.workspace.Probe(r.Context(), r.PathValue("alias")); err != nil {
		managementError(w, err, false)
		return
	}
	writeJSON(w, 200, map[string]bool{"reachable": true})
}

func (c *Console) removeHost(w http.ResponseWriter, r *http.Request, _ struct{}) {
	err := c.workspace.RemoveHost(r.PathValue("alias"))
	if errors.Is(err, workspace.ErrConflict) {
		writeJSON(w, 409, failure{Error: "Check or stop this host’s remaining sessions before removing it."})
		return
	}
	if err != nil {
		managementError(w, err, false)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

type startRequest struct {
	Name, Host, Directory string
	Kind                  session.Kind
}

func (c *Console) startRun(w http.ResponseWriter, r *http.Request, req startRequest) {
	if req.Kind == "" {
		req.Kind = session.Shell // Older clients only create shells.
	}
	run, err := c.workspace.Create(r.Context(), req.Name, req.Host, req.Directory, req.Kind)
	if err != nil {
		managementError(w, err, run.Name != "")
		return
	}
	writeJSON(w, 201, run)
}

func (c *Console) inspectRun(w http.ResponseWriter, r *http.Request, _ struct{}) {
	run, err := c.workspace.Inspect(r.Context(), r.PathValue("name"))
	if err != nil {
		managementError(w, err, false)
		return
	}
	writeJSON(w, 200, run)
}

type stopRequest struct{ Confirm string }

func (c *Console) stopRun(w http.ResponseWriter, r *http.Request, req stopRequest) {
	name := r.PathValue("name")
	if req.Confirm != name {
		writeJSON(w, 400, failure{Error: "Confirm the exact session name."})
		return
	}
	run, err := c.workspace.Stop(r.Context(), name)
	if err != nil {
		managementError(w, err, false)
		return
	}
	writeJSON(w, 200, run)
}
