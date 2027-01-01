package remote

import (
	"context"
	"errors"
	"os/exec"
	"regexp"
	"time"

	"github.com/mikeyangyun/kitemux/internal/session"
)

var (
	ErrUnavailable = errors.New("could not confirm the remote outcome")
	ErrDirectory   = errors.New("the remote working directory is inaccessible")
	ErrTmux        = errors.New("tmux is unavailable on the execution host")
	ErrCodex       = errors.New("Codex CLI is unavailable on the execution host")
	ErrMissing     = errors.New("the original tmux session is missing")
)

// Manager uses the CLI's remote scripts without exposing SSH diagnostics,
// command output or credentials to the browser or controller logs.
type Manager struct{}

func (Manager) Probe(ctx context.Context, host, dir string, kind session.Kind) error {
	if err := ValidateTarget(host, dir); err != nil {
		return err
	}
	return manage(ctx, host, probeFor(kind), dir)
}

func (Manager) Start(ctx context.Context, r session.Record, dir string) error {
	if err := ValidateTarget(r.Host, dir); err != nil {
		return err
	}
	if r.Kind != session.Shell && r.Kind != session.Codex {
		return ErrUnavailable
	}
	return manageRun(ctx, r, startScript, dir, r.ID, string(r.Kind))
}

func (Manager) Inspect(ctx context.Context, r session.Record) error {
	return manageRun(ctx, r, existing, r.ID)
}

func (Manager) Stop(ctx context.Context, r session.Record) error {
	return manageRun(ctx, r, stopScript, r.ID)
}

var managedID = regexp.MustCompile(`^km-[0-9a-f]{32}$`)

func manageRun(ctx context.Context, r session.Record, script string, args ...string) error {
	if !managedID.MatchString(r.ID) {
		return ErrUnavailable
	}
	return manage(ctx, r.Host, script, args...)
}

func manage(ctx context.Context, host, script string, args ...string) error {
	if err := ValidateTarget(host, ""); err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	options := []string{"-e", "none", "-x", "-o", "PermitLocalCommand=no"}
	options = append(options, sshArgs(host, false, shellCommand(script, args...))...)
	cmd := exec.CommandContext(ctx, "ssh", options...)
	err := cmd.Run()
	if ctx.Err() != nil {
		return ErrUnavailable
	}
	if err == nil {
		return nil
	}
	// Only known failures from the fixed preflight scripts are meaningful.
	// An SSH transport failure never constitutes evidence of an absent run.
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		switch exit.ExitCode() {
		case 70:
			return ErrTmux
		case 71:
			if script == probeScript || script == codexProbeScript || script == startScript {
				return ErrDirectory
			}
		case 72:
			if script == existing || script == stopScript {
				return ErrMissing
			}
		case 73:
			if script == codexProbeScript || script == startScript {
				return ErrCodex
			}
		}
	}
	return ErrUnavailable
}
