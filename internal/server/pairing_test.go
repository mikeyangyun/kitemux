package server

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestPhoneBoundary(t *testing.T) {
	for _, secure := range []bool{false, true} {
		t.Run(map[bool]string{false: "HTTP", true: "HTTPS"}[secure], func(t *testing.T) {
			c, _ := managementFixture(t)
			const host = "192.168.4.2:8787"
			const peer = "192.168.4.99:1234"
			origin := "http://" + host
			if secure {
				origin = "https://" + host
			}
			phone := c.EnableLAN(host, netip.MustParsePrefix("192.168.4.2/24"), secure)
			request := func(method, path, ref, body, remote string, cookie *http.Cookie, want int) *httptest.ResponseRecorder {
				t.Helper()
				r := httptest.NewRequest(method, origin+path, strings.NewReader(body))
				r.RemoteAddr = remote
				r.Header.Set("X-Forwarded-For", "192.168.4.99")
				if ref != "" {
					r.Header.Set("Origin", ref)
				}
				if cookie != nil {
					r.AddCookie(cookie)
				}
				r.Header.Set("Content-Type", "application/json")
				w := httptest.NewRecorder()
				phone.ServeHTTP(w, r)
				if w.Code != want {
					t.Fatalf("%s %s = %d want %d", method, path, w.Code, want)
				}
				return w
			}
			const path = "/api/pairing"
			issue := func() pairState {
				w := managementRequest(c, "POST", path, "{}", localOrigin, true)
				var s pairState
				if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &s) != nil || w.Header().Get("Cache-Control") != "no-store" {
					t.Fatal("invalid pairing response")
				}
				return s
			}
			if managementRequest(c, "POST", path, "{}", localOrigin, false).Code != 401 ||
				managementRequest(c, "POST", path, "{}", origin, true).Code != 403 {
				t.Fatal("unauthorized pairing")
			}
			localCookie := &http.Cookie{Name: c.cookieName(), Value: c.token}
			request("GET", "/api/sessions", "", "", peer, localCookie, 401)
			request("GET", "/api/hosts", "", "", "192.168.5.99:1234", nil, 403)
			request("GET", "/", "", "", "198.51.100.11:8888", nil, 403)
			for _, other := range []string{managementHost, "127.0.0.1:5173", "example.org"} {
				r := httptest.NewRequest("GET", origin+"/", nil)
				r.Host = other
				r.RemoteAddr = peer
				w := httptest.NewRecorder()
				phone.ServeHTTP(w, r)
				if w.Code != 403 {
					t.Fatal("accepted other Host")
				}
			}
			first := issue()
			second := issue()
			prefix := origin + "/#pair="
			if !strings.HasPrefix(second.URL, prefix) || second.Seconds != 120 || first.URL == second.URL {
				t.Fatal("bad QR link")
			}
			exchange := func(ref, url string, want int) *httptest.ResponseRecorder {
				t.Helper()
				return request("POST", "/api/pair", ref, strings.TrimPrefix(url, prefix), peer, nil, want)
			}
			exchange(origin, first.URL, 401)
			exchange(origin, c.Code(), 401)
			exchange("", second.URL, 403)
			exchange(localOrigin, second.URL, 403)
			response := exchange(origin, second.URL, 204)
			if response.Header().Get("Cache-Control") != "no-store" {
				t.Fatal("cacheable exchange")
			}
			cookie := response.Result().Cookies()[0]
			if !cookie.HttpOnly || cookie.Secure != secure || cookie.SameSite != http.SameSiteStrictMode ||
				cookie.MaxAge != 43200 || cookie.Path != "/api/" || cookie.Value == c.token || strings.Contains(second.URL, cookie.Value) {
				t.Fatal("bad phone cookie")
			}
			exchange(origin, second.URL, 401)
			if state := issue(); !state.Paired || state.URL != "" {
				t.Fatal("already paired")
			}
			request("GET", "/api/sessions", "", "", peer, cookie, 200)
			request("POST", "/api/hosts", origin, `{"alias":"studio"}`, peer, cookie, 201)
			request("POST", "/api/hosts", localOrigin, `{"alias":"test"}`, peer, cookie, 403)
			for _, path := range []string{"/api/login", "/api/pairing"} {
				r := httptest.NewRequest("POST", origin+path, strings.NewReader(c.Code()))
				r.Header.Set("Origin", origin)
				r.RemoteAddr = peer
				r.AddCookie(cookie)
				w := httptest.NewRecorder()
				phone.ServeHTTP(w, r)
				if w.Code < 400 {
					t.Fatalf("exposed %s", path)
				}
			}
			lease := c.pairing.valid(cookie.Value)
			if lease == nil || managementRequest(c, "DELETE", path, "{}", localOrigin, true).Code != 204 {
				t.Fatal("failed to revoke")
			}
			if lease.Err() != context.Canceled {
				t.Fatal("active request survived revocation")
			}
			request("GET", "/api/sessions", "", "", peer, cookie, 401)
			request("GET", "/api/sessions/demo/terminal?cols=80&rows=24", origin, "", peer, cookie, 401)
			if issue().URL == "" {
				t.Fatal("cannot re-pair")
			}
		})
	}
}

func TestInvitationIsSingleUse(t *testing.T) {
	p := &pairing{}
	p.state(true)
	p.deadline = time.Now().Add(-time.Second)
	if p.redeem([]byte(p.invite)) != "" {
		t.Fatal("accepted expired invitation")
	}
	p.state(true)
	secret := []byte(p.invite)
	var group sync.WaitGroup
	wins := make(chan string, 8)
	for range cap(wins) {
		group.Go(func() {
			if token := p.redeem(secret); token != "" {
				wins <- token
			}
		})
	}
	group.Wait()
	defer p.revoke()
	if len(wins) != 1 {
		t.Fatal("expected one redemption")
	}
	token := <-wins
	p.cancel()
	if p.valid(token) != nil || p.state(true).URL == "" {
		t.Fatal("expired session blocks pairing")
	}
	pending := p.invite
	p.revoke()
	if p.redeem([]byte(pending)) != "" {
		t.Fatal("revoked QR accepted")
	}
}
