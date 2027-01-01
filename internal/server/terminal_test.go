package server

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/mikeyangyun/kitemux/internal/session"
)

// Use the real upgrade, PTY and resize path without calling a user's SSH client.
func terminalServer(t *testing.T) (context.Context, string, string) {
	t.Helper()
	dir := t.TempDir()
	const script = `#!/bin/sh
set -eu
PATH=/bin:/usr/bin
stty raw -echo
printf 'READY '
stty size
while IFS= read -r line; do
  printf '%s ' "$line"
  stty size
done
`
	if err := os.WriteFile(filepath.Join(dir, "ssh"), []byte(script), 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir)
	s := httptest.NewUnstartedServer(nil)
	run := session.Record{Host: "studio", ID: "km-0123456789abcdef0123456789abcdef"}
	c := NewConsole(s.Listener.Addr().String(), map[string]session.Record{"demo": run, "alias": run})
	s.Config.Handler = c.Handler()
	s.Start()
	t.Cleanup(s.Close)
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	t.Cleanup(cancel)
	return ctx, s.URL, c.cookieName() + "=" + c.token
}

func TestTerminalAccess(t *testing.T) {
	ctx, base, cookie := terminalServer(t)
	const size = "cols=80&rows=24"
	for _, tc := range []struct {
		name, origin, cookie, query string
		status                      int
	}{
		{"demo", "", cookie, size, 403},
		{"demo", "http://other.example", cookie, size, 403},
		{"demo", base, "", size, 401},
		{"unshared", base, cookie, size, 404},
		{"demo", base, cookie, "cols=501&rows=24", 400},
		{"demo", base, cookie, "cols=80&rows=0", 400},
	} {
		header := http.Header{}
		if tc.origin != "" {
			header.Set("Origin", tc.origin)
		}
		if tc.cookie != "" {
			header.Set("Cookie", tc.cookie)
		}
		url := base + "/api/sessions/" + tc.name + "/terminal?" + tc.query
		conn, resp, err := websocket.Dial(ctx, url, &websocket.DialOptions{HTTPHeader: header})
		if conn != nil {
			conn.CloseNow()
		}
		if err == nil || resp == nil || resp.StatusCode != tc.status {
			t.Fatalf("terminal handshake for %s from %q: %v, want HTTP %d", url, tc.origin, err, tc.status)
		}
	}
}

func TestTerminalReconnect(t *testing.T) {
	ctx, base, cookie := terminalServer(t)
	connect := func(name string) *websocket.Conn {
		t.Helper()
		url := base + "/api/sessions/" + name + "/terminal?cols=80&rows=24"
		ws, _, err := websocket.Dial(ctx, url, &websocket.DialOptions{
			HTTPHeader: http.Header{"Origin": {base}, "Cookie": {cookie}},
		})
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { ws.CloseNow() })
		return ws
	}
	// PTY reads can split one line across several binary frames.
	expect := func(ws *websocket.Conn, want string) error {
		t.Helper()
		var got []byte
		for len(got) < len(want) {
			kind, chunk, err := ws.Read(ctx)
			if err != nil {
				return err
			}
			if kind != websocket.MessageBinary {
				t.Fatal("expected binary terminal data")
			}
			got = append(got, chunk...)
		}
		if string(got) != want {
			t.Fatalf("received %q, want %q", got, want)
		}
		return nil
	}
	first := connect("demo")
	if err := expect(first, "READY 24 80\n"); err != nil {
		t.Fatal(err)
	}
	_, _, err := connect("alias").Read(ctx)
	if websocket.CloseStatus(err) != 4009 {
		t.Fatalf("second writer: %v", err)
	}
	if err := first.Write(ctx, websocket.MessageText, []byte(`{"cols":43,"rows":15}`)); err != nil {
		t.Fatal(err)
	}
	if err := first.Write(ctx, websocket.MessageBinary, []byte("你好 world\n")); err != nil {
		t.Fatal(err)
	}
	if err := expect(first, "你好 world 15 43\n"); err != nil {
		t.Fatal(err)
	}
	first.CloseNow()

	// A dropped socket may still be releasing its PTY when a new tab opens.
	for {
		next := connect("demo")
		err := expect(next, "READY 24 80\n")
		if websocket.CloseStatus(err) == 4009 {
			time.Sleep(20 * time.Millisecond)
			continue
		}
		if err != nil {
			t.Fatal(err)
		}
		if err := next.Write(ctx, websocket.MessageText, []byte(`{"cols":1,"rows":15}`)); err != nil {
			t.Fatal(err)
		}
		_, _, err = next.Read(ctx)
		if websocket.CloseStatus(err) != websocket.StatusPolicyViolation {
			t.Fatalf("invalid resize: %v", err)
		}
		break
	}
}
