// Package remote runs fixed operations on a trusted SSH target.
package remote

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"regexp"
	"strings"
	"time"
	"unicode"

	"github.com/mikeyangyun/kitemux/internal/session"
)

var hostAlias = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.-]{0,252}$`)

// ValidateTarget checks caller input before the CLI reserves a run name.
func ValidateTarget(host, dir string) error {
	if !hostAlias.MatchString(host) {
		return errors.New("use an SSH host alias without a user, port or options")
	}
	if dir != "" && (!strings.HasPrefix(dir, "/") || strings.IndexFunc(dir, unicode.IsControl) >= 0) {
		return errors.New("--dir must be an absolute remote path without control characters")
	}
	return nil
}

// OpenSSH sends one command string to the login shell. Pass data as quoted
// positional arguments to a fixed script, including paths with apostrophes.
func shellCommand(script string, args ...string) string {
	quote := func(s string) string { return "'" + strings.ReplaceAll(s, "'", "'\\''") + "'" }
	cmd := "exec /bin/sh -eu -c " + quote(script) + " kitemux"
	for _, arg := range args {
		cmd += " " + quote(arg)
	}
	return cmd
}

func sshArgs(host string, interactive bool, command string) []string {
	tty := "-T"
	if interactive {
		tty = "-t"
	}
	return []string{
		tty, "-o", "BatchMode=yes", "-o", "StrictHostKeyChecking=yes",
		"-o", "ConnectTimeout=8", "-o", "ServerAliveInterval=10", "-o", "ServerAliveCountMax=3",
		"-o", "ForwardAgent=no", "-o", "ClearAllForwardings=yes",
		"-o", "ControlPath=none", "-o", "RemoteCommand=none",
		"--", host, command,
	}
}

func ssh(ctx context.Context, host string, interactive bool, script string, args ...string) error {
	if err := ValidateTarget(host, ""); err != nil {
		return err
	}
	if !interactive {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, 20*time.Second)
		defer cancel()
	}

	cmd := exec.CommandContext(ctx, "ssh", sshArgs(host, interactive, shellCommand(script, args...))...)
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	if interactive {
		cmd.Stdin = os.Stdin
	}
	if err := cmd.Run(); err != nil {
		if ctx.Err() != nil {
			return fmt.Errorf("SSH interrupted, remote outcome unknown: %w", ctx.Err())
		}
		var exit *exec.ExitError
		if errors.As(err, &exit) && exit.ExitCode() == 255 {
			return fmt.Errorf("SSH connection failed, remote outcome unknown: %w", err)
		}
		return fmt.Errorf("SSH operation failed: %w", err)
	}
	return nil
}

const prerequisites = `
PATH="$PATH:/opt/homebrew/bin:/usr/local/bin"
if ! command -v tmux >/dev/null 2>&1; then
 echo 'KiteMux requires tmux on the execution host. Check the non-interactive SSH PATH.' >&2
 exit 70
fi
`

const workdir = `
if [ -n "$1" ]; then cd "$1" || exit 71; else cd "$HOME" || exit 71; fi
`

const probeScript = prerequisites + workdir + `
printf 'host=%s user=%s directory=%s\n' "$(hostname)" "$(id -un)" "$(pwd -P)"
tmux -V
`

// Resolve an executable in the SSH account's PATH. Reject relative results
// so selecting a working directory cannot select a program from that tree.
const findCodex = `
PATH="$PATH:$HOME/.local/bin"
codex_bin=$(command -v codex || :)
case "$codex_bin" in
 /*) ;;
 *) echo 'Codex CLI is unavailable on the SSH PATH.' >&2; exit 73 ;;
esac
`

const codexProbeScript = probeScript + findCodex + `
"$codex_bin" --version || exit 73
`

func probeFor(kind session.Kind) string {
	if kind == session.Codex {
		return codexProbeScript
	}
	return probeScript
}

// Probe checks the same remote directory and tools used to start a session.
func Probe(ctx context.Context, host, dir string, kind session.Kind) error {
	if err := ValidateTarget(host, dir); err != nil {
		return err
	}
	return ssh(ctx, host, false, probeFor(kind), dir)
}
