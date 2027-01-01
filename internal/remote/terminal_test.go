package remote

import (
	"bufio"
	"context"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mikeyangyun/kitemux/internal/session"
)

// A real PTY and a local stand-in for ssh keep these tests offline.
func openTestTerminal(t *testing.T, script string) (*Terminal, context.CancelFunc) {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "ssh"), []byte("#!/bin/sh\nset -eu\n"+script), 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+":/bin:/usr/bin")
	ctx, cancel := context.WithTimeout(t.Context(), 8*time.Second)
	t.Cleanup(cancel)
	r := session.Record{Host: "studio", ID: "km-0123456789abcdef0123456789abcdef"}
	term, err := OpenTerminal(ctx, r, 80, 24)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = term.Close() })
	return term, cancel
}

func TestTerminalRoundTrip(t *testing.T) {
	term, _ := openTestTerminal(t, `
test -t 0
test -t 1
test -t 2
test "$TERM" = xterm-256color
test "$1" = -e
test "$2" = none
test "$3" = -x
for arg do command=$arg; done
case "$command" in
 *new-session*|*kill-session*) exit 12 ;;
 *"exec tmux -u "*attach-session*km-0123456789abcdef0123456789abcdef*) ;;
 *) exit 13 ;;
esac
stty -echo
stty size
IFS= read -r line
printf '%s\n' "$line"
stty size
`)
	scanner := bufio.NewScanner(term)
	expect := func(want string) {
		t.Helper()
		if !scanner.Scan() || scanner.Text() != want {
			t.Fatalf("received %q (%v), want %q", scanner.Text(), scanner.Err(), want)
		}
	}
	expect("24 80")
	if err := term.Resize(43, 15); err != nil {
		t.Fatal(err)
	}
	if _, err := io.WriteString(term, "你好 world\n"); err != nil {
		t.Fatal(err)
	}
	expect("你好 world")
	expect("15 43")
	if scanner.Scan() || scanner.Err() != nil {
		t.Fatalf("expected EOF, got %q (%v)", scanner.Text(), scanner.Err())
	}
}

func TestTerminalExitError(t *testing.T) {
	term, _ := openTestTerminal(t, "echo unavailable >&2; exit 255")
	out, err := io.ReadAll(term)
	var exit *exec.ExitError
	if !errors.As(err, &exit) || exit.ExitCode() != 255 || !strings.Contains(string(out), "unavailable") {
		t.Fatalf("SSH output %q, exit %v", out, err)
	}
}

func TestTerminalCancelUnblocksIO(t *testing.T) {
	term, cancel := openTestTerminal(t, `
stty raw -echo
printf .
exec sleep 30
`)
	if _, err := io.ReadFull(term, make([]byte, 1)); err != nil {
		t.Fatal(err)
	}
	if err := term.Resize(43, 15); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 2)
	go func() { _, err := term.Read(make([]byte, 1)); done <- err }()
	go func() { _, err := term.Write(make([]byte, 1<<20)); done <- err }()
	select {
	case err := <-done:
		t.Fatalf("unexpected early I/O completion: %v", err)
	case <-time.After(50 * time.Millisecond):
	}
	if err := term.Resize(48, 16); err != nil {
		t.Fatal(err)
	}
	cancel()
	deadline := time.After(3 * time.Second)
	for range 2 {
		select {
		case err := <-done:
			if err == nil {
				t.Fatal("pending operation succeeded after cancel")
			}
		case <-deadline:
			t.Fatal("I/O blocked after cancel")
		}
	}
	select {
	case <-term.done:
	case <-deadline:
		t.Fatal("SSH process still running")
	}
	if err := term.Close(); err != nil {
		t.Fatal(err)
	}
	if err := term.Resize(80, 24); err == nil {
		t.Fatal("resized closed PTY")
	}
}
