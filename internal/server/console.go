package server

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/json"
	"io"
	"net/http"
	"sort"
	"strings"
	"sync"

	"github.com/mikeyangyun/kitemux/internal/session"
	"github.com/mikeyangyun/kitemux/internal/workspace"
)

// Console pins the explicitly selected records for this server's lifetime.
type Console struct {
	workspace   *workspace.Workspace
	host        string
	allowed     map[string]session.Record
	code, token string
	writers     *sync.Map // remote run ID -> active browser attachment
	pairing     *pairing
	phone       bool
}

func NewConsole(host string, allowed map[string]session.Record) *Console {
	return &Console{host: host, allowed: allowed, code: rand.Text(), token: rand.Text(), writers: &sync.Map{}}
}

func (c *Console) Code() string { return c.code }

func NewManagement(host string, w *workspace.Workspace) *Console {
	c := NewConsole(host, nil)
	c.workspace = w
	return c
}

func (c *Console) protected() bool { return c.workspace != nil || len(c.allowed) > 0 }

func (c *Console) cookieName() string {
	return "kitemux-" + strings.ReplaceAll(c.host, ":", "-")
}

func sameOrigin(w http.ResponseWriter, r *http.Request) bool {
	origins := r.Header.Values("Origin")
	scheme := "http"
	if r.TLS != nil {
		scheme = "https"
	}
	if len(origins) != 1 || origins[0] != scheme+"://"+r.Host {
		http.Error(w, "Invalid console origin", http.StatusForbidden)
		return false
	}
	return true
}

func (c *Console) login(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	if !sameOrigin(w, r) {
		return
	}
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 128))
	if err != nil || subtle.ConstantTimeCompare(body, []byte(c.code)) != 1 {
		http.Error(w, "Invalid access code", http.StatusUnauthorized)
		return
	}
	http.SetCookie(w, &http.Cookie{Name: c.cookieName(), Value: c.token, Path: "/api/", HttpOnly: true, SameSite: http.SameSiteStrictMode})
	w.WriteHeader(http.StatusNoContent)
}

func (c *Console) authorized(w http.ResponseWriter, r *http.Request) bool {
	w.Header().Set("Cache-Control", "no-store")
	cookie, err := r.Cookie(c.cookieName())
	valid := r.Context().Value(pairedRequest{}) == true
	if !c.phone {
		valid = err == nil && subtle.ConstantTimeCompare([]byte(cookie.Value), []byte(c.token)) == 1
	}
	if !valid {
		http.Error(w, "Unlock the console first", http.StatusUnauthorized)
		return false
	}
	return true
}

func (c *Console) sessions(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	if r.Header.Get("Origin") != "" && !sameOrigin(w, r) {
		return
	}
	if c.workspace != nil {
		w.Header().Set("X-KiteMux-Mode", "manage")
	}
	if c.phone {
		w.Header().Set("X-KiteMux-Pairing", "phone")
	} else if c.pairing != nil {
		w.Header().Set("X-KiteMux-Pairing", "controller")
	}
	if c.protected() && !c.authorized(w, r) {
		return
	}
	if c.workspace != nil {
		writeJSON(w, http.StatusOK, c.workspace.Runs())
		return
	}
	type entry struct {
		Name string       `json:"name"`
		Host string       `json:"host"`
		Kind session.Kind `json:"kind,omitempty"`
	}
	list := make([]entry, 0, len(c.allowed))
	for name, record := range c.allowed {
		list = append(list, entry{name, record.Host, record.Kind})
	}
	sort.Slice(list, func(i, j int) bool { return list[i].Name < list[j].Name })
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(list)
}
