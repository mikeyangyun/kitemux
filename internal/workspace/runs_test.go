package workspace

import (
	"context"
	"errors"
	"testing"

	"github.com/mikeyangyun/kitemux/internal/remote"
	"github.com/mikeyangyun/kitemux/internal/session"
)

type fakeSSH struct {
	probe, op        error
	starts           int
	probed           session.Kind
	target           session.Record
	entered, release chan struct{}
}

func (f *fakeSSH) Probe(_ context.Context, _, _ string, kind session.Kind) error {
	f.probed = kind
	return f.probe
}
func (f *fakeSSH) Start(_ context.Context, r session.Record, _ string) error {
	f.starts++
	f.target = r
	if f.entered != nil {
		close(f.entered)
		<-f.release
	}
	return f.op
}
func (f *fakeSSH) Inspect(_ context.Context, r session.Record) error {
	f.target = r
	return f.op
}
func (f *fakeSSH) Stop(ctx context.Context, r session.Record) error { return f.Inspect(ctx, r) }

func testWorkspace(t *testing.T, store session.Store, ssh runtime) *Workspace {
	t.Helper()
	w, err := Open(store)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { w.Close() })
	w.ssh = ssh
	return w
}

func TestRunRecoveryAndStop(t *testing.T) {
	store := newStore(t)
	ssh := &fakeSSH{probe: remote.ErrDirectory}
	w := testWorkspace(t, store, ssh)
	ctx := t.Context()
	if err := w.SaveHost(Host{Alias: "studio"}, false); err != nil {
		t.Fatal(err)
	}
	if _, err := w.Create(ctx, "run", "studio", "/bad", session.Shell); !errors.Is(err, remote.ErrDirectory) {
		t.Fatal(err)
	}
	if len(w.Runs()) != 0 {
		t.Fatal("preflight consumed a name")
	}
	ssh.probe = nil
	ssh.op = remote.ErrUnavailable
	run, err := w.Create(ctx, "run", "studio", "/my work", session.Codex)
	if err == nil || run.Status != "unknown" || run.Kind != session.Codex || ssh.probed != session.Codex || ssh.target.Kind != session.Codex {
		t.Fatalf("%+v %v", run, err)
	}
	original := ssh.target
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	w = testWorkspace(t, store, ssh)
	if _, err := w.Create(ctx, "run", "studio", "", session.Shell); !errors.Is(err, session.ErrReserved) || ssh.starts != 1 {
		t.Fatal("duplicate start")
	}
	if err := w.RemoveHost("studio"); !errors.Is(err, ErrConflict) {
		t.Fatal("lost an uncertain host")
	}
	ssh.op = nil
	run, err = w.Inspect(ctx, "run")
	if err != nil || run.Status != "ready" || run.Directory != "/my work" || ssh.target != original {
		t.Fatalf("%+v %v", run, err)
	}
	if r, ok := w.Attachment("run"); !ok || r != original {
		t.Fatal("lost original identity")
	}
	ssh.op = remote.ErrUnavailable
	run, err = w.Stop(ctx, "run")
	if err == nil || run.Status != "unknown" {
		t.Fatal("stop reported success without reply")
	}
	ssh.op = nil
	run, err = w.Stop(ctx, "run")
	if err != nil || run.Status != "stopped" || ssh.target != original {
		t.Fatalf("%+v %v", run, err)
	}
	if _, ok := w.Attachment("run"); ok || ssh.starts != 1 {
		t.Fatal("reattached to stopped run")
	}
	if err := w.RemoveHost("studio"); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	w = testWorkspace(t, store, ssh)
	if len(w.Hosts()) != 0 || w.Runs()[0].Status != "stopped" {
		t.Fatal("stop was not persisted")
	}
}

func TestStartInFlight(t *testing.T) {
	ssh := &fakeSSH{entered: make(chan struct{}), release: make(chan struct{})}
	w := testWorkspace(t, newStore(t), ssh)
	ctx := t.Context()
	if err := w.SaveHost(Host{Alias: "studio"}, false); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { _, err := w.Create(ctx, "work", "studio", "", session.Shell); done <- err }()
	select {
	case <-ssh.entered:
	case err := <-done:
		t.Fatalf("unexpected early result: %v", err)
	}
	if w.Runs()[0].Status != "starting" {
		t.Error("missing starting state")
	}
	if _, err := w.Create(ctx, "work", "studio", "", session.Codex); !errors.Is(err, session.ErrReserved) {
		t.Error("duplicate request")
	}
	if _, err := w.Stop(ctx, "work"); !errors.Is(err, ErrConflict) {
		t.Error("stop raced start")
	}
	if _, ok := w.Attachment("work"); ok {
		t.Error("attached before start completed")
	}
	close(ssh.release)
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	ssh.op = remote.ErrMissing
	if run, _ := w.Inspect(ctx, "work"); run.Status != "missing" {
		t.Fatal("missing session not identified")
	}
	if err := w.RemoveHost("studio"); err != nil {
		t.Fatal(err)
	}
}
