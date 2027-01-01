package workspace

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/mikeyangyun/kitemux/internal/session"
)

func newStore(t *testing.T) session.Store {
	t.Helper()
	return session.Store{Dir: filepath.Join(t.TempDir(), "account", "sessions")}
}

func TestLegacyShellAndConflictingKind(t *testing.T) {
	store := newStore(t)
	w := testWorkspace(t, store, &fakeSSH{})
	if err := w.SaveHost(Host{Alias: "studio"}, false); err != nil {
		t.Fatal(err)
	}
	if _, err := w.Create(t.Context(), "demo", "studio", "", session.Shell); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	for _, file := range []string{w.path, filepath.Join(store.Dir, "demo.json")} {
		data, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		old := bytes.Replace(data, []byte(`,"kind":"shell"`), nil, 1)
		if bytes.Equal(old, data) {
			t.Fatal("missing kind in new record")
		}
		if err := os.WriteFile(file, old, 0600); err != nil {
			t.Fatal(err)
		}
	}
	w = testWorkspace(t, store, &fakeSSH{})
	if w.Runs()[0].Kind != session.Shell {
		t.Fatal("legacy run should be a shell")
	}
	if _, err := w.Inspect(t.Context(), "demo"); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(w.path)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(w.path, bytes.Replace(data, []byte(`"shell"`), []byte(`"codex"`), 1), 0600); err != nil {
		t.Fatal(err)
	}
	if other, err := Open(store); err == nil {
		other.Close()
		t.Fatal("accepted mismatched program")
	}
}

func TestPrivateWorkspaceAndHostLifecycle(t *testing.T) {
	store := newStore(t)
	w, err := Open(store)
	if err != nil {
		t.Fatal(err)
	}
	if other, err := Open(store); err == nil {
		other.Close()
		t.Fatal("second writer opened the same index")
	}
	for _, h := range []Host{{Alias: "-o"}, {Alias: "bad;command"}, {Alias: "studio", Directory: "relative"}, {Alias: "lab", Label: "a\nb"}} {
		if !errors.Is(w.SaveHost(h, false), ErrInvalid) {
			t.Errorf("accepted %+v", h)
		}
	}
	host := Host{Alias: "studio", Label: "Mac", Directory: "/work/team's space"}
	if err := w.SaveHost(host, false); err != nil {
		t.Fatal(err)
	}
	if !errors.Is(w.SaveHost(host, false), ErrConflict) {
		t.Fatal("duplicate accepted")
	}
	host.Label = "Build host"
	if err := w.SaveHost(host, true); err != nil {
		t.Fatal(err)
	}
	if info, err := os.Stat(w.path); err != nil || info.Mode().Perm()&0077 != 0 {
		t.Fatal("index must be private")
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	w, err = Open(store)
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()
	if got := w.Hosts(); len(got) != 1 || got[0] != host {
		t.Fatalf("unexpected hosts: %+v", got)
	}
	if err = w.RemoveHost(host.Alias); err != nil {
		t.Fatal(err)
	}
	if len(w.Hosts()) != 0 || !errors.Is(w.SaveHost(host, true), ErrNotFound) {
		t.Fatal("removed host still available")
	}
}

func TestDamagedIndexDoesNotReset(t *testing.T) {
	store := newStore(t)
	if err := os.MkdirAll(store.Dir, 0700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(filepath.Dir(store.Dir), "workspace.json")
	if err := os.WriteFile(path, []byte("{"), 0600); err != nil {
		t.Fatal(err)
	}
	if w, err := Open(store); err == nil {
		w.Close()
		t.Fatal("accepted damaged index")
	}
}
