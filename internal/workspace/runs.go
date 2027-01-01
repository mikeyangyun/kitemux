package workspace

import (
	"context"
	"errors"
	"sort"
	"time"

	"github.com/mikeyangyun/kitemux/internal/remote"
	"github.com/mikeyangyun/kitemux/internal/session"
)

type runtime interface {
	Probe(context.Context, string, string, session.Kind) error
	Start(context.Context, session.Record, string) error
	Inspect(context.Context, session.Record) error
	Stop(context.Context, session.Record) error
}

func (w *Workspace) Runs() []Run {
	w.mu.Lock()
	defer w.mu.Unlock()
	result := make([]Run, 0, len(w.data.Runs))
	for name, b := range w.data.Runs {
		r := b.Run
		if action := w.busy[name]; action != "" {
			r.Status = action
		}
		result = append(result, r)
	}
	sort.Slice(result, func(i, j int) bool { return result[i].UpdatedAt.After(result[j].UpdatedAt) })
	return result
}

func (b binding) record() session.Record {
	return session.Record{Host: b.Host, ID: b.ID, Kind: b.Kind}
}

// Attachment can only resolve runs from this index. A name alone grants no
// access to other CLI records on the controller.
func (w *Workspace) Attachment(name string) (session.Record, bool) {
	w.mu.Lock()
	defer w.mu.Unlock()
	b, ok := w.data.Runs[name]
	return b.record(), ok && (b.Status == "ready" || b.Status == "unknown") && w.busy[name] == ""
}

func (w *Workspace) Probe(ctx context.Context, alias string) error {
	w.mu.Lock()
	h, ok := w.data.Hosts[alias]
	w.mu.Unlock()
	if !ok {
		return ErrNotFound
	}
	return w.ssh.Probe(ctx, h.Alias, h.Directory, session.Shell)
}

// A preflight failure leaves the name reusable. Once reserved, the immutable
// record and the workspace binding must both be durable before the SSH start.
func (w *Workspace) Create(ctx context.Context, name, alias, dir string, kind session.Kind) (Run, error) {
	if kind != session.Shell && kind != session.Codex {
		return Run{}, ErrInvalid
	}
	if !session.ValidName(name) || len(dir) > 4096 || remote.ValidateTarget(alias, dir) != nil {
		return Run{}, ErrInvalid
	}
	w.mu.Lock()
	h, ok := w.data.Hosts[alias]
	_, exists := w.data.Runs[name]
	w.mu.Unlock()
	if !ok {
		return Run{}, ErrNotFound
	}
	if exists {
		return Run{}, session.ErrReserved
	}
	if err := w.ssh.Probe(ctx, alias, dir, kind); err != nil {
		return Run{}, err
	}
	if err := ctx.Err(); err != nil {
		return Run{}, err
	}
	b, err := w.reserve(name, h, dir, kind)
	if err != nil {
		return b.Run, err
	}
	err = w.ssh.Start(ctx, b.record(), dir)
	return w.finish(b, err, "ready")
}

func (w *Workspace) reserve(name string, h Host, dir string, kind session.Kind) (binding, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.data.Hosts[h.Alias] != h {
		return binding{}, ErrConflict
	}
	r, err := w.store.Reserve(name, h.Alias, kind)
	if err != nil {
		return binding{}, err
	}
	b := binding{ID: r.ID, Run: Run{Name: name, Kind: r.Kind, Host: h.Alias, Directory: dir, Status: "unknown", UpdatedAt: time.Now().UTC()}}
	if err := w.update(func(next index) { next.Runs[name] = b }); err != nil {
		return b, err
	}
	w.busy[name] = "starting"
	return b, nil
}

func (w *Workspace) Inspect(ctx context.Context, name string) (Run, error) {
	b, err := w.begin(name, "checking")
	if err != nil {
		return Run{}, err
	}
	return w.finish(b, w.ssh.Inspect(ctx, b.record()), "ready")
}

func (w *Workspace) Stop(ctx context.Context, name string) (Run, error) {
	b, err := w.begin(name, "stopping")
	if err != nil {
		return Run{}, err
	}
	return w.finish(b, w.ssh.Stop(ctx, b.record()), "stopped")
}

func (w *Workspace) begin(name, action string) (binding, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	b, ok := w.data.Runs[name]
	if !ok {
		return binding{}, ErrNotFound
	}
	if _, ok := w.data.Hosts[b.Host]; !ok {
		return binding{}, ErrNotFound
	}
	if w.busy[name] != "" || b.Status == "stopped" || (action == "stopping" && b.Status == "missing") {
		return binding{}, ErrConflict
	}
	// An interrupted stop has no reliable outcome, including across restarts.
	if action == "stopping" {
		b.Status = "unknown"
		b.UpdatedAt = time.Now().UTC()
		if err := w.update(func(next index) { next.Runs[name] = b }); err != nil {
			return binding{}, err
		}
	}
	w.busy[name] = action
	return b, nil
}

func (w *Workspace) finish(b binding, operationErr error, success string) (Run, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	defer delete(w.busy, b.Name)
	b.UpdatedAt = time.Now().UTC()
	switch {
	case operationErr == nil:
		b.Status = success
	case errors.Is(operationErr, remote.ErrMissing):
		b.Status = "missing"
	default:
		b.Status = "unknown"
	}
	if err := w.update(func(next index) { next.Runs[b.Name] = b }); err != nil {
		return b.Run, err
	}
	return b.Run, operationErr
}
