package server

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/mikeyangyun/kitemux/internal/session"
)

func TestConsoleAccess(t *testing.T) {
	const host = "127.0.0.1:8787"
	const origin = "http://" + host
	c := NewConsole(host, map[string]session.Record{"dev": {Host: "studio", ID: "private-id"}})
	h := c.Handler()
	request := func(method, path, originHeader, code string, cookie *http.Cookie, status int) *http.Response {
		t.Helper()
		r := httptest.NewRequest(method, origin+path, strings.NewReader(code))
		if originHeader != "" {
			r.Header.Set("Origin", originHeader)
		}
		if cookie != nil {
			r.AddCookie(cookie)
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, r)
		if rec.Code != status {
			t.Fatalf("%s %s: got %d, want %d", method, path, rec.Code, status)
		}
		if rec.Header().Get("Cache-Control") != "no-store" {
			t.Fatal("credentialed route can be cached")
		}
		return rec.Result()
	}
	request("GET", "/api/sessions", "", "", nil, 401)
	for _, v := range []string{"", "null", "http://example.org", "http://127.0.0.1:9999"} {
		request("POST", "/api/login", v, c.Code(), nil, 403)
	}
	request("POST", "/api/login", origin, "wrong", nil, 401)
	request("POST", "/api/login", origin, strings.Repeat("a", 129), nil, 401)
	res := request("POST", "/api/login", origin, c.Code(), nil, 204)
	cookie := res.Cookies()[0]
	if !cookie.HttpOnly || cookie.Path != "/api/" || cookie.SameSite != http.SameSiteStrictMode || cookie.Value == c.Code() {
		t.Fatal("unexpected cookie scope or secret")
	}
	response := request("GET", "/api/sessions", "", "", cookie, 200)
	body, _ := io.ReadAll(response.Body)
	if strings.TrimSpace(string(body)) != `[{"name":"dev","host":"studio"}]` {
		t.Fatalf("unexpected list: %s", body)
	}
	r := httptest.NewRequest("GET", "http://outside.example/api/sessions", nil)
	r.AddCookie(cookie)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, r)
	if rec.Code != 403 {
		t.Fatal("accepted untrusted Host")
	}
	h = NewConsole(host, c.allowed).Handler()
	request("GET", "/api/sessions", "", "", cookie, 401)
	h = NewHandler()
	empty := request("GET", "/api/sessions", "", "", nil, 200)
	body, _ = io.ReadAll(empty.Body)
	if strings.TrimSpace(string(body)) != "[]" {
		t.Fatal("default server exposed sessions")
	}
}
