// Package workspace stores browser-managed hosts and the runs created through them.
package workspace

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"syscall"
	"time"
	"unicode"

	"github.com/mikeyangyun/kitemux/internal/remote"
	"github.com/mikeyangyun/kitemux/internal/session"
)

var (
	ErrInvalid  = errors.New("invalid settings")
	ErrConflict = errors.New("already exists or in use")
	ErrNotFound = errors.New("not found")
)

type Host struct {
	Alias     string `json:"alias"`
	Label     string `json:"label"`
	Directory string `json:"directory"`
}

func (h Host) validate() error {
	if remote.ValidateTarget(h.Alias, h.Directory) != nil || len(h.Directory) > 4096 ||
		len(h.Label) > 128 || strings.IndexFunc(h.Label, unicode.IsControl) >= 0 {
		return ErrInvalid
	}
	return nil
}

type Run struct {
	Name      string       `json:"name"`
	Kind      session.Kind `json:"kind"`
	Host      string       `json:"host"`
	Directory string       `json:"directory"`
	Status    string       `json:"status"`
	UpdatedAt time.Time    `json:"updatedAt"`
}

// Keep the random tmux ID out of the browser response. Cross-check it against
// the immutable CLI record when reopening the workspace.
type binding struct {
	Run
	ID string `json:"id"`
}

type index struct {
	Hosts map[string]Host    `json:"hosts"`
	Runs  map[string]binding `json:"runs"`
}

type Workspace struct {
	ssh   runtime
	mu    sync.Mutex
	data  index
	busy  map[string]string
	store session.Store
	path  string
	lock  *os.File
}

// Open takes an exclusive lease for one management process. Ordinary CLI
// operations and explicitly shared terminals use the independent run records.
func Open(store session.Store) (*Workspace, error) {
	root := filepath.Dir(store.Dir)
	if err := os.MkdirAll(root, 0700); err != nil {
		return nil, err
	}
	lock, err := os.OpenFile(filepath.Join(root, "workspace.lock"), os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return nil, err
	}
	if err := syscall.Flock(int(lock.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		lock.Close()
		return nil, fmt.Errorf("cannot lock workspace, check for another management server: %w", err)
	}
	w := &Workspace{ssh: remote.Manager{}, lock: lock, store: store, path: filepath.Join(root, "workspace.json"), busy: make(map[string]string)}
	if err := w.load(); err != nil {
		w.Close()
		return nil, err
	}
	return w, nil
}

func (w *Workspace) Close() error { return w.lock.Close() }

func (w *Workspace) load() error {
	raw, err := os.ReadFile(w.path)
	if errors.Is(err, os.ErrNotExist) {
		w.data = index{Hosts: map[string]Host{}, Runs: map[string]binding{}}
		return nil
	}
	if err != nil {
		return err
	}
	if json.Unmarshal(raw, &w.data) != nil || w.data.Hosts == nil || w.data.Runs == nil {
		return errors.New("invalid workspace index")
	}
	for key, h := range w.data.Hosts {
		if key != h.Alias || h.validate() != nil {
			return errors.New("invalid workspace host")
		}
	}
	for name, r := range w.data.Runs {
		record, err := w.store.Load(name)
		// Only shells could be created in workspaces predating kind metadata.
		if record.Kind == "" {
			record.Kind = session.Shell
		}
		if r.Kind == "" {
			r.Kind = session.Shell
			w.data.Runs[name] = r
		}
		if err != nil || r.Name != name || record != r.record() || r.Kind == session.Counter ||
			remote.ValidateTarget(r.Host, r.Directory) != nil {
			return fmt.Errorf("cannot verify workspace run %q", name)
		}
		switch r.Status {
		case "ready", "unknown":
			if _, ok := w.data.Hosts[r.Host]; !ok {
				return fmt.Errorf("missing host for run %q", name)
			}
		case "stopped", "missing":
		default:
			return fmt.Errorf("invalid status for run %q", name)
		}
	}
	return nil
}

// Replace the entire small index under mu. Never keep the lock during SSH.
func (w *Workspace) update(change func(index)) error {
	next := index{Hosts: maps.Clone(w.data.Hosts), Runs: maps.Clone(w.data.Runs)}
	change(next)
	root := filepath.Dir(w.path)
	f, err := os.CreateTemp(root, ".workspace-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	err = json.NewEncoder(f).Encode(next)
	if err == nil {
		err = f.Sync()
	}
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	if err = os.Rename(f.Name(), w.path); err != nil {
		return err
	}
	w.data = next
	dir, err := os.Open(root)
	if err != nil {
		return err
	}
	defer dir.Close()
	return dir.Sync()
}

func (w *Workspace) Hosts() []Host {
	w.mu.Lock()
	defer w.mu.Unlock()
	result := make([]Host, 0, len(w.data.Hosts))
	for _, h := range w.data.Hosts {
		result = append(result, h)
	}
	sort.Slice(result, func(i, j int) bool { return result[i].Alias < result[j].Alias })
	return result
}

func (w *Workspace) SaveHost(h Host, edit bool) error {
	if err := h.validate(); err != nil {
		return err
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	_, exists := w.data.Hosts[h.Alias]
	if edit && !exists {
		return ErrNotFound
	}
	if !edit && exists {
		return ErrConflict
	}
	return w.update(func(next index) { next.Hosts[h.Alias] = h })
}

func (w *Workspace) RemoveHost(alias string) error {
	w.mu.Lock()
	defer w.mu.Unlock()
	if _, ok := w.data.Hosts[alias]; !ok {
		return ErrNotFound
	}
	for name, r := range w.data.Runs {
		if r.Host == alias && (w.busy[name] != "" || r.Status != "stopped" && r.Status != "missing") {
			return ErrConflict
		}
	}
	return w.update(func(next index) { delete(next.Hosts, alias) })
}
