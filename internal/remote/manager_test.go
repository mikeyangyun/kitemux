package remote

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mikeyangyun/kitemux/internal/session"
)

const testID = "km-0123456789abcdef0123456789abcdef"

// Run the actual /bin/sh operations with local SSH and tmux stand-ins.
func setupManager(t *testing.T) (Manager, session.Record, string) {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("PATH", dir)
	t.Setenv("LOG", filepath.Join(dir, "calls"))
	t.Setenv("SSH_RESULT", "")
	t.Setenv("TMUX_ERROR", "")
	files := map[string]string{
		"ssh": `#!/bin/sh
set -eu
test "$1" = -e && test "$2" = none && test "$3" = -x || exit 2
test "$4" = -o && test "$5" = PermitLocalCommand=no && test "$6" = -T || exit 2
if [ -n "$SSH_RESULT" ]; then
 echo "private details" >&2
 exit "$SSH_RESULT"
fi
for arg do command=$arg; done
PATH="$PATH:/bin:/usr/bin"
exec /bin/sh -c "$command"
`,
		"tmux": `#!/bin/sh
printf '%s | %s\n' "$PWD" "$*" >> "$LOG"
if [ -n "$TMUX_ERROR" ]; then
 echo "$TMUX_ERROR" >&2
 exit 1
fi
`,
	}
	for name, body := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0700); err != nil {
			t.Fatal(err)
		}
	}
	return Manager{}, session.Record{Host: "studio", ID: testID}, dir
}

func TestManagedShell(t *testing.T) {
	m, r, dir := setupManager(t)
	work := filepath.Join(dir, "today's work #() $(echo data)")
	if err := os.Mkdir(work, 0700); err != nil {
		t.Fatal(err)
	}
	ctx := t.Context()
	if err := m.Probe(ctx, r.Host, work); err != nil {
		t.Fatal(err)
	}
	if err := m.Start(ctx, r, work); err != nil {
		t.Fatal(err)
	}
	if err := m.Inspect(ctx, r); err != nil {
		t.Fatal(err)
	}
	if err := m.Stop(ctx, r); err != nil {
		t.Fatal(err)
	}
	log, err := os.ReadFile(os.Getenv("LOG"))
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(string(log)), "\n")
	socket := "-L " + r.ID + " -f /dev/null "
	check := socket + "has-session -t =" + r.ID
	if len(lines) != 5 || !strings.HasSuffix(lines[0], filepath.Base(work)+" | -V") ||
		!strings.Contains(lines[1], filepath.Base(work)+" | "+socket+"new-session -d -s "+r.ID+" ") ||
		!strings.HasSuffix(lines[2], check) || !strings.HasSuffix(lines[3], check) ||
		!strings.HasSuffix(lines[4], "-L "+r.ID+" kill-session -t ="+r.ID) {
		t.Fatalf("unexpected operations: %s", log)
	}
}

func TestManagerRequiresPositiveEvidenceOfAbsence(t *testing.T) {
	m, r, dir := setupManager(t)
	ctx := t.Context()
	if err := m.Probe(ctx, r.Host, filepath.Join(dir, "missing")); !errors.Is(err, ErrDirectory) {
		t.Fatalf("directory error: %v", err)
	}
	for _, tc := range []struct {
		message string
		want    error
	}{
		{"no server running on /tmp/tmux-501/" + r.ID, ErrMissing},
		{"error connecting to /tmp/tmux-501/" + r.ID + " (No such file or directory)", ErrMissing},
		{"can't find session: =" + r.ID, ErrMissing},
		{"no server running on /tmp/tmux-501/other", ErrUnavailable},
		{"error connecting to /tmp/tmux-501/" + r.ID + " (Permission denied)", ErrUnavailable},
		{"unexpected response with private details", ErrUnavailable},
	} {
		t.Setenv("TMUX_ERROR", tc.message)
		if err := m.Stop(ctx, r); err != tc.want {
			t.Fatalf("stop for %q: %v, want %v", tc.message, err, tc.want)
		}
	}
	for _, tc := range []struct {
		code string
		want error
	}{{"255", ErrUnavailable}, {"70", ErrTmux}, {"5", ErrUnavailable}} {
		t.Setenv("SSH_RESULT", tc.code)
		if err := m.Inspect(ctx, r); err != tc.want {
			t.Fatalf("status %s: %v", tc.code, err)
		}
	}
	data, err := os.ReadFile(os.Getenv("LOG"))
	if err != nil || strings.Contains(string(data), "kill-session") {
		t.Fatal("stop must fail closed", err)
	}
}
