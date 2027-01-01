// Package server assembles the HTTP interface for KiteMux.
package server

import (
	"io"
	"net/http"

	"github.com/mikeyangyun/kitemux/web"
)

func NewHandler() http.Handler {
	return NewConsole("", nil).Handler()
}

func (c *Console) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/health", health)
	mux.HandleFunc("GET /api/sessions", c.sessions)
	if c.workspace != nil {
		c.managementRoutes(mux)
	}
	if c.pairing != nil {
		c.pairingRoutes(mux)
	}
	if c.protected() {
		if !c.phone {
			mux.HandleFunc("POST /api/login", c.login)
		}
		mux.HandleFunc("GET /api/sessions/{name}/terminal", c.terminal)
	}
	mux.Handle("GET /", web.Handler())
	ws := "ws://"
	if c.phone && c.pairing.secure {
		ws = "wss://"
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Content-Security-Policy", "default-src 'self'; style-src 'self' 'unsafe-inline'; connect-src 'self' "+ws+c.host+"; frame-ancestors 'none'; object-src 'none'; base-uri 'none'")
		if c.protected() && r.Host != c.host && !(web.Development && c.pairing == nil && (r.Host == "127.0.0.1:5173" || r.Host == "127.0.0.1:4173")) {
			http.Error(w, "Invalid console host", http.StatusForbidden)
			return
		}
		if c.phone {
			c.servePhone(mux, w, r)
			return
		}
		mux.ServeHTTP(w, r)
	})
}

func health(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	io.WriteString(w, `{"status":"ok"}`)
}
