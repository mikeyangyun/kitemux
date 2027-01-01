//go:build webui

package server

import (
	"net/http"
	"net/http/httptest"
	"net/netip"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/mikeyangyun/kitemux/internal/session"
	"github.com/mikeyangyun/kitemux/internal/workspace"
)

// Exercise the real bundled handlers over two loopback listeners in CI. Only
// the phone's network address and test certificate differ from a home LAN.
func TestPhoneBrowser(t *testing.T) {
	root := os.Getenv("KITEMUX_TEST_ROOT")
	if root == "" {
		t.Skip("run make test-browser for the isolated SSH fixture")
	}
	ws, err := workspace.Open(session.Store{Dir: filepath.Join(root, ".kitemux", "sessions")})
	if err != nil {
		t.Fatal(err)
	}
	defer ws.Close()
	local := httptest.NewUnstartedServer(nil)
	phone := httptest.NewUnstartedServer(nil)
	c := NewManagement(local.Listener.Addr().String(), ws)
	mobile := c.EnableLAN(phone.Listener.Addr().String(), netip.MustParsePrefix("192.168.1.2/24"), true)
	defer c.pairing.revoke()
	phone.Config.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.RemoteAddr = "192.168.1.23:49301"
		mobile.ServeHTTP(w, r)
	})
	local.Config.Handler = c.Handler()
	local.Start()
	defer local.Close()
	phone.StartTLS()
	defer phone.Close()
	browser := exec.CommandContext(t.Context(), "node", "../../web/tests/phone.mjs")
	browser.Env = append(os.Environ(), "KITEMUX_TEST_URL="+local.URL, "KITEMUX_TEST_CODE="+c.Code(), "KITEMUX_TEST_TLS=1")
	if out, err := browser.CombinedOutput(); err != nil {
		t.Fatalf("phone browser: %v\n%s", err, out)
	} else {
		t.Log(string(out))
	}
}
