package server

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"io"
	"net/http"
	"net/netip"
	"sync"
	"time"
)

const (
	inviteLife = 2 * time.Minute
	phoneLife  = 12 * time.Hour
)

// One pending invitation or one paired browser per management server.
// The controller login code and cookie are never accepted on the phone listener.
type pairing struct {
	origin  string
	network netip.Prefix
	secure  bool

	mu       sync.Mutex
	invite   string
	deadline time.Time
	token    string
	session  context.Context
	cancel   context.CancelFunc
}

type pairState struct {
	Paired  bool   `json:"paired"`
	URL     string `json:"url,omitempty"`
	Seconds int    `json:"seconds,omitempty"`
}

// EnableLAN must be called before serving the controller. The two listeners
// share the workspace and writer lock, but have separate routes and credentials.
func (c *Console) EnableLAN(host string, network netip.Prefix, secure bool) http.Handler {
	scheme := "http"
	if secure {
		scheme = "https"
	}
	c.pairing = &pairing{origin: scheme + "://" + host, network: network.Masked(), secure: secure}
	phone := &Console{host: host, workspace: c.workspace, writers: c.writers, pairing: c.pairing, phone: true}
	return phone.Handler()
}

func (p *pairing) state(create bool) pairState {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.session != nil && p.session.Err() == nil {
		return pairState{Paired: true}
	}
	if create {
		p.invite = rand.Text()
		p.deadline = time.Now().Add(inviteLife)
		return pairState{URL: p.origin + "/#pair=" + p.invite, Seconds: int(inviteLife.Seconds())}
	}
	return pairState{}
}

func (p *pairing) redeem(code []byte) string {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.invite == "" || !time.Now().Before(p.deadline) || subtle.ConstantTimeCompare(code, []byte(p.invite)) != 1 {
		return ""
	}
	p.invite = ""
	p.token = rand.Text()
	p.session, p.cancel = context.WithTimeout(context.Background(), phoneLife)
	return p.token
}

func (p *pairing) revoke() {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.invite, p.token = "", ""
	if p.cancel != nil {
		p.cancel()
		p.session, p.cancel = nil, nil
	}
}

func (p *pairing) valid(token string) context.Context {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.session == nil || p.session.Err() != nil || subtle.ConstantTimeCompare([]byte(token), []byte(p.token)) != 1 {
		return nil
	}
	return p.session
}

func (c *Console) pairingRoutes(mux *http.ServeMux) {
	p := c.pairing
	if c.phone {
		mux.HandleFunc("POST /api/pair", c.exchange)
		return
	}
	mux.HandleFunc("GET /api/pairing", func(w http.ResponseWriter, r *http.Request) {
		if !c.authorized(w, r) || r.Header.Get("Origin") != "" && !sameOrigin(w, r) {
			return
		}
		writeJSON(w, 200, p.state(false))
	})
	mux.HandleFunc("POST /api/pairing", mutation(c, func(w http.ResponseWriter, r *http.Request, _ struct{}) {
		writeJSON(w, 200, p.state(true))
	}))
	mux.HandleFunc("DELETE /api/pairing", mutation(c, func(w http.ResponseWriter, r *http.Request, _ struct{}) {
		p.revoke()
		w.WriteHeader(http.StatusNoContent)
	}))
}

func (c *Console) exchange(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	if !sameOrigin(w, r) {
		return
	}
	code, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 128))
	if err == nil {
		if token := c.pairing.redeem(code); token != "" {
			http.SetCookie(w, &http.Cookie{Name: c.cookieName(), Value: token, Path: "/api/", HttpOnly: true,
				SameSite: http.SameSiteStrictMode, Secure: c.pairing.secure, MaxAge: int(phoneLife.Seconds())})
			w.WriteHeader(http.StatusNoContent)
			return
		}
	}
	http.Error(w, "Scan a new code on the controller", http.StatusUnauthorized)
}

type pairedRequest struct{}

// Tie every authenticated operation, including an upgraded WebSocket, to the
// phone lease so revocation also closes live attachments without stopping tmux.
func (c *Console) servePhone(mux http.Handler, w http.ResponseWriter, r *http.Request) {
	peer, err := netip.ParseAddrPort(r.RemoteAddr)
	if err != nil || !peer.Addr().IsPrivate() || !c.pairing.network.Contains(peer.Addr()) || (r.TLS != nil) != c.pairing.secure {
		http.Error(w, "Invalid LAN connection", http.StatusForbidden)
		return
	}
	if cookie, err := r.Cookie(c.cookieName()); err == nil {
		if lease := c.pairing.valid(cookie.Value); lease != nil {
			ctx, cancel := context.WithCancel(r.Context())
			defer cancel()
			stop := context.AfterFunc(lease, cancel)
			defer stop()
			r = r.WithContext(context.WithValue(ctx, pairedRequest{}, true))
		}
	}
	mux.ServeHTTP(w, r)
}
