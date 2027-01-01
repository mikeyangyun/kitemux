//go:build webui

package server

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestEmbeddedConsole(t *testing.T) {
	handler := NewHandler()
	for _, c := range []struct{ path, contentType, contains string }{
		{"/", "text/html", `id="root"`},
		{"/manifest.webmanifest", "application/manifest+json", "KiteMux"},
		{"/icon-192.png", "image/png", "PNG"},
		{"/icon-512.png", "image/png", "PNG"},
	} {
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, c.path, nil))
		if rec.Code != http.StatusOK || !strings.HasPrefix(rec.Header().Get("Content-Type"), c.contentType) || !strings.Contains(rec.Body.String(), c.contains) {
			t.Errorf("GET %s returned %d %q without the expected console content", c.path, rec.Code, rec.Header().Get("Content-Type"))
		}
	}
}
