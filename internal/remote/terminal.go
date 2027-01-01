package remote

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"sync"
	"syscall"
	"time"

	"github.com/creack/pty"
	"github.com/mikeyangyun/kitemux/internal/session"
)

// Terminal owns one local SSH attachment. Closing it leaves the remote run intact.
type Terminal struct {
	master  *os.File
	done    chan struct{}
	exitErr error
	close   func() error
}

// OpenTerminal starts an SSH client in a local PTY. The caller must close it.
// Authentication and remote errors arrive on the terminal after startup.
func OpenTerminal(ctx context.Context, r session.Record, cols, rows uint16) (*Terminal, error) {
	if err := ValidateTarget(r.Host, ""); err != nil {
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	// Browser input must never reach OpenSSH's local escape commands.
	args := []string{"-e", "none", "-x", "-o", "PermitLocalCommand=no"}
	args = append(args, sshArgs(r.Host, true, shellCommand(browserAttachScript, r.ID))...)
	cmd := exec.Command("ssh", args...)
	cmd.Env = append(os.Environ(), "TERM=xterm-256color")
	master, err := pty.StartWithSize(cmd, &pty.Winsize{Cols: cols, Rows: rows})
	if err != nil {
		return nil, fmt.Errorf("start SSH terminal: %w", err)
	}
	master, err = pollableMaster(master)
	if err != nil {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
		return nil, fmt.Errorf("prepare SSH terminal: %w", err)
	}
	t := &Terminal{master: master, done: make(chan struct{})}
	t.close = sync.OnceValue(func() error {
		err := master.Close()
		_ = cmd.Process.Kill()
		<-t.done
		return err
	})
	stop := context.AfterFunc(ctx, func() { _ = t.Close() })
	go func() {
		t.exitErr = cmd.Wait()
		close(t.done)
		stop()
	}()
	return t, nil
}

// On macOS the PTY may be opened as a blocking descriptor. Give Go a
// nonblocking copy so Close can wake pending reads and writes on disconnect.
func pollableMaster(master *os.File) (*os.File, error) {
	if master.SetDeadline(time.Time{}) == nil {
		return master, nil
	}
	defer master.Close()
	syscall.ForkLock.RLock()
	fd, err := syscall.Dup(int(master.Fd()))
	if err == nil {
		syscall.CloseOnExec(fd)
	}
	syscall.ForkLock.RUnlock()
	if err != nil {
		return nil, err
	}
	if err := syscall.SetNonblock(fd, true); err != nil {
		_ = syscall.Close(fd)
		return nil, err
	}
	file := os.NewFile(uintptr(fd), master.Name())
	if err := file.SetDeadline(time.Time{}); err != nil {
		_ = file.Close()
		return nil, err
	}
	return file, nil
}

func (t *Terminal) Read(p []byte) (int, error) {
	n, err := t.master.Read(p)
	// Linux reports EIO when the last process closes the slave side.
	if errors.Is(err, syscall.EIO) || errors.Is(err, io.EOF) {
		<-t.done
		if t.exitErr != nil {
			return n, t.exitErr
		}
		return n, io.EOF
	}
	return n, err
}

func (t *Terminal) Write(p []byte) (int, error) { return t.master.Write(p) }

func (t *Terminal) Resize(cols, rows uint16) error {
	return pty.Setsize(t.master, &pty.Winsize{Cols: cols, Rows: rows})
}

func (t *Terminal) Close() error { return t.close() }
