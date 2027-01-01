package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mikeyangyun/kitemux/internal/session"
)

// Model a lost start reply and record every call without contacting a host.
func TestLostReplyDoesNotStartTwice(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("PATH", home)
	script := `#!/bin/sh
for arg do command=$arg; done
printf '%s\n' "$command" >> "$HOME/calls"
exit "$SSH_RESULT"
`
	if err := os.WriteFile(filepath.Join(home, "ssh"), []byte(script), 0700); err != nil {
		t.Fatal(err)
	}

	t.Setenv("SSH_RESULT", "255")
	start := []string{"session", "start", "--counter", "studio", "demo"}
	if err := run(t.Context(), start); err == nil || !strings.Contains(err.Error(), "unknown") {
		t.Fatalf("lost reply: %v", err)
	}
	store := session.Store{Dir: filepath.Join(home, ".kitemux", "sessions")}
	before, err := store.Load("demo")
	if err != nil {
		t.Fatal(err)
	}
	if err := run(t.Context(), start); err == nil {
		t.Fatal("duplicate start accepted")
	}
	if err := run(t.Context(), []string{"session", "inspect", "demo"}); err == nil {
		t.Fatal("offline inspection reported success")
	}
	t.Setenv("SSH_RESULT", "0")
	for _, action := range []string{"inspect", "attach", "attach", "stop"} {
		if err := run(t.Context(), []string{"session", action, "demo"}); err != nil {
			t.Fatal(err)
		}
	}
	if err := run(t.Context(), start); err == nil {
		t.Fatal("reused a stopped run")
	}
	after, err := store.Load("demo")
	if err != nil || after != before {
		t.Fatalf("identity changed to %+v, %v", after, err)
	}
	data, err := os.ReadFile(filepath.Join(home, "calls"))
	if err != nil {
		t.Fatal(err)
	}
	calls := string(data)
	for op, want := range map[string]int{"exec /bin/sh": 6, "new-session": 1, "list-panes": 2, "attach-session": 2, "kill-session": 1, before.ID: 6} {
		if n := strings.Count(calls, op); n != want {
			t.Errorf("%s occurred %d times, want %d", op, n, want)
		}
	}
}

func TestCodexPreflightBeforeReservation(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("PATH", home)
	const fake = `#!/bin/sh
for arg do command=$arg; done
case "$command" in
 *new-session*) echo start >> "$HOME/calls" ;;
 *--version*) echo probe >> "$HOME/calls"; exit "$PROBE_STATUS" ;;
 *) exit 1 ;;
esac
`
	if err := os.WriteFile(filepath.Join(home, "ssh"), []byte(fake), 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PROBE_STATUS", "73")
	start := []string{"start", "--codex", "--dir", "/srv/my project", "studio", "task"}
	if err := runSession(t.Context(), start); err == nil {
		t.Fatal("started with a missing CLI")
	}
	t.Setenv("PROBE_STATUS", "0")
	if err := runSession(t.Context(), start); err != nil {
		t.Fatal(err)
	}
	store, err := sessionStore()
	if err != nil {
		t.Fatal(err)
	}
	if r, err := store.Load("task"); err != nil || r.Kind != session.Codex {
		t.Fatalf("wrong record: %+v %v", r, err)
	}
	if data, err := os.ReadFile(filepath.Join(home, "calls")); err != nil || string(data) != "probe\nprobe\nstart\n" {
		t.Fatalf("calls: %q %v", data, err)
	}
}

func TestInvalidRunNeverContactsSSH(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("PATH", home)
	if err := os.WriteFile(filepath.Join(home, "ssh"), []byte("#!/bin/sh\nexit 0\n"), 0700); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{
		{"start", "lab"}, {"start", "--dir", "relative", "lab", "invalid"},
		{"start", "lab", "../demo"}, {"start", "user@lab", "demo"},
		{"attach", "unknown"}, {"stop", "unknown"}, {"inspect", "demo", "extra"},
		{"start", "--codex", "--counter", "lab", "demo"}, {"start", "--codex", "lab", "invalid.name"},
	} {
		if err := runSession(t.Context(), args); err == nil {
			t.Errorf("accepted %v", args)
		}
	}
	if _, err := os.Stat(filepath.Join(home, ".kitemux")); !os.IsNotExist(err) {
		t.Fatal("created state for invalid command")
	}
}
