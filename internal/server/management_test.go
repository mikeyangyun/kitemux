package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mikeyangyun/kitemux/internal/session"
	"github.com/mikeyangyun/kitemux/internal/workspace"
)

const managementHost = "127.0.0.1:8787"
const localOrigin = "http://" + managementHost

func managementFixture(t *testing.T) (*Console, session.Store) {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("PATH", dir)
	t.Setenv("SSH_RESULT", "0")
	t.Setenv("SSH_LOG", filepath.Join(dir, "calls"))
	const fake = `#!/bin/sh
echo called >> "$SSH_LOG"
echo private-diagnostic >&2
exit "$SSH_RESULT"
`
	if err := os.WriteFile(filepath.Join(dir, "ssh"), []byte(fake), 0700); err != nil {
		t.Fatal(err)
	}
	store := session.Store{Dir: filepath.Join(dir, "sessions")}
	w, err := workspace.Open(store)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { w.Close() })
	return NewManagement(managementHost, w), store
}

func managementRequest(c *Console, method, path, body, origin string, login bool) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, localOrigin+path, strings.NewReader(body))
	if origin != "" {
		r.Header.Set("Origin", origin)
	}
	if body != "" {
		r.Header.Set("Content-Type", "application/json")
	}
	if login {
		r.AddCookie(&http.Cookie{Name: c.cookieName(), Value: c.token})
	}
	rec := httptest.NewRecorder()
	c.Handler().ServeHTTP(rec, r)
	return rec
}

func TestManagementBoundary(t *testing.T) {
	c, store := managementFixture(t)
	private, err := store.Reserve("private", "studio", session.Shell)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		method, path, body, origin string
		login                      bool
		status                     int
	}{
		{"GET", "/api/hosts", "", "", false, 401},
		{"GET", "/api/sessions", "", "", false, 401},
		{"POST", "/api/sessions", "{}", localOrigin, false, 401},
		{"POST", "/api/hosts", "{}", "", true, 403},
		{"DELETE", "/api/hosts/studio", "{}", "http://127.0.0.1:9000", true, 403},
		{"POST", "/api/hosts", `{"alias":"lab","command":"invalid"}`, localOrigin, true, 400},
		{"POST", "/api/sessions", `{"name":"test","host":"absent"}`, localOrigin, true, 404},
		{"POST", "/api/sessions/private/stop", `{"confirm":"private"}`, localOrigin, true, 404},
		{"GET", "/api/sessions/private/terminal?cols=80&rows=24", "", localOrigin, true, 404},
	} {
		got := managementRequest(c, tc.method, tc.path, tc.body, tc.origin, tc.login)
		if got.Code != tc.status {
			t.Errorf("%s %s: got %d, want %d", tc.method, tc.path, got.Code, tc.status)
		}
	}
	for _, other := range []*Console{NewConsole(managementHost, nil), NewConsole(managementHost, map[string]session.Record{"private": private})} {
		if got := managementRequest(other, "GET", "/api/hosts", "", "", true); got.Code != 404 {
			t.Errorf("hosts available outside management mode: %d", got.Code)
		}
		got := managementRequest(other, "POST", "/api/sessions/private/stop", `{"confirm":"private"}`, localOrigin, true)
		if got.Code != 404 && got.Code != 405 {
			t.Errorf("stop enabled outside management mode: %d", got.Code)
		}
	}
	if _, err := os.Stat(os.Getenv("SSH_LOG")); !os.IsNotExist(err) {
		t.Fatal("rejected requests reached SSH")
	}
}

func TestManagedHostAndSession(t *testing.T) {
	c, store := managementFixture(t)
	if _, err := store.Reserve("private", "studio", session.Shell); err != nil {
		t.Fatal(err)
	}
	request := func(method, path, body string, want int) string {
		t.Helper()
		rec := managementRequest(c, method, path, body, localOrigin, true)
		if rec.Code != want {
			t.Fatalf("%s %s: got %d, want %d", method, path, rec.Code, want)
		}
		if strings.Contains(rec.Body.String(), "private-diagnostic") {
			t.Fatal("leaked SSH output")
		}
		return rec.Body.String()
	}
	const host = `{"alias":"studio","label":"Studio","directory":"/work"}`
	request("POST", "/api/hosts", host, 201)
	request("PUT", "/api/hosts/studio", `{"alias":"studio","label":"Edited","directory":"/team"}`, 200)
	if !strings.Contains(request("GET", "/api/hosts", "", 200), "Edited") {
		t.Fatal("edit missing from host list")
	}
	t.Setenv("SSH_RESULT", "255")
	failed := managementRequest(c, "POST", "/api/hosts/studio/probe", "{}", localOrigin, true)
	if failed.Code < 500 || strings.Contains(failed.Body.String(), "private-diagnostic") {
		t.Fatal("expected a sanitized probe failure")
	}
	t.Setenv("SSH_RESULT", "0")
	request("POST", "/api/hosts/studio/probe", "{}", 200)

	const start = `{"name":"demo","host":"studio","directory":"/project space"}`
	created := request("POST", "/api/sessions", start, 201)
	request("POST", "/api/sessions", start, 409)
	request("DELETE", "/api/hosts/studio", "{}", 409)
	record, err := store.Load("demo")
	if err != nil {
		t.Fatal(err)
	}
	listed := request("GET", "/api/sessions", "", 200)
	var runs []workspace.Run
	if err := json.Unmarshal([]byte(listed), &runs); err != nil {
		t.Fatal(err)
	}
	if len(runs) != 1 || runs[0].Name != "demo" || runs[0].Kind != session.Shell || runs[0].Directory != "/project space" || runs[0].Status != "ready" {
		t.Fatal("expected only the browser-created run and its requested directory")
	}
	if strings.Contains(created+listed, record.ID) {
		t.Fatal("disclosed the tmux identifier")
	}
	request("POST", "/api/sessions/demo/stop", "{}", 400)
	request("POST", "/api/sessions/demo/stop", `{"confirm":"other"}`, 400)
	request("POST", "/api/sessions/demo/inspect", "{}", 200)
	request("POST", "/api/sessions/demo/stop", `{"confirm":"demo"}`, 200)
	request("GET", "/api/sessions/demo/terminal?cols=80&rows=24", "", 404)
	request("DELETE", "/api/hosts/studio", "{}", 204)
}

func TestCodexCreation(t *testing.T) {
	c, store := managementFixture(t)
	post := func(body string, status int) string {
		t.Helper()
		got := managementRequest(c, "POST", "/api/sessions", body, localOrigin, true)
		if got.Code != status || strings.Contains(got.Body.String(), "private-diagnostic") {
			t.Fatalf("unexpected response: %d %s", got.Code, got.Body.String())
		}
		return got.Body.String()
	}
	if got := managementRequest(c, "POST", "/api/hosts", `{"alias":"studio"}`, localOrigin, true); got.Code != 201 {
		t.Fatal(got.Body.String())
	}
	const fields = `{"host":"studio","name":"project","directory":"/srv/work",`
	for _, invalid := range []string{`"kind":"counter"`, `"kind":"codex --help"`, `"kind":"codex","args":[]`, `"command":"codex"`} {
		post(fields+invalid+"}", 400)
	}
	if _, err := os.Stat(os.Getenv("SSH_LOG")); !os.IsNotExist(err) {
		t.Fatal("invalid session type reached SSH")
	}
	const start = fields + `"kind":"codex"}`
	t.Setenv("SSH_RESULT", "73")
	if body := post(start, 422); !strings.Contains(body, "codex --version") || strings.Contains(body, "reserved") {
		t.Fatalf("missing CLI must allow retry: %s", body)
	}
	t.Setenv("SSH_RESULT", "0")
	created := post(start, 201)
	post(start, 409)
	record, err := store.Load("project")
	if err != nil || record.Kind != session.Codex {
		t.Fatalf("unexpected record: %+v, %v", record, err)
	}
	list := managementRequest(c, "GET", "/api/sessions", "", "", true)
	for _, body := range []string{created, list.Body.String()} {
		if !strings.Contains(body, `"kind":"codex"`) || strings.Contains(body, record.ID) {
			t.Fatalf("unexpected run representation: %s", body)
		}
	}
}
