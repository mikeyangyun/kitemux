// Package session keeps the remote identity of each explicitly requested run.
package session

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
)

// Kind identifies the program requested at creation. It never selects a new
// command during attachment, inspection or stop.
type Kind string

const (
	Shell   Kind = "shell"
	Codex   Kind = "codex"
	Counter Kind = "counter"
)

func (k Kind) Valid() bool { return k == Shell || k == Codex || k == Counter }

type Record struct {
	Host string `json:"host"`
	ID   string `json:"id"`
	Kind Kind   `json:"kind,omitempty"`
}

type Store struct {
	Dir string
}

var (
	ErrReserved = errors.New("run name already reserved")
	validName   = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,47}$`)
	validID     = regexp.MustCompile(`^km-[0-9a-f]{32}$`)
)

func ValidName(name string) bool { return validName.MatchString(name) }

func (s Store) path(name string) (string, error) {
	if !ValidName(name) {
		return "", errors.New("use a run name of 1–48 lowercase letters, digits, hyphens or underscores, starting with a letter or digit")
	}
	return filepath.Join(s.Dir, name+".json"), nil
}

// Reserve publishes a complete record before any remote side effects. A name
// stays reserved after a lost response, process exit or explicit stop.
func (s Store) Reserve(name, host string, kind Kind) (Record, error) {
	if !kind.Valid() {
		return Record{}, errors.New("invalid session kind")
	}
	path, err := s.path(name)
	if err != nil {
		return Record{}, err
	}
	if err := os.MkdirAll(s.Dir, 0700); err != nil {
		return Record{}, err
	}

	var random [16]byte
	rand.Read(random[:])
	record := Record{Host: host, ID: "km-" + hex.EncodeToString(random[:]), Kind: kind}
	file, err := os.CreateTemp(s.Dir, ".pending-")
	if err != nil {
		return Record{}, err
	}
	defer os.Remove(file.Name())
	err = json.NewEncoder(file).Encode(record)
	if err == nil {
		err = file.Sync()
	}
	closeErr := file.Close()
	if err != nil {
		return Record{}, err
	}
	if closeErr != nil {
		return Record{}, closeErr
	}

	// A hard link publishes atomically without replacing a concurrent reservation.
	if err := os.Link(file.Name(), path); err != nil {
		if errors.Is(err, os.ErrExist) {
			return Record{}, fmt.Errorf("%w, use kitemux session inspect %s", ErrReserved, name)
		}
		return Record{}, err
	}
	// Persist the new directory entry before allowing a remote start.
	dir, err := os.Open(s.Dir)
	if err != nil {
		return Record{}, err
	}
	defer dir.Close()
	if err := dir.Sync(); err != nil {
		return Record{}, fmt.Errorf("sync run reservation: %w", err)
	}
	return record, nil
}

func (s Store) Load(name string) (Record, error) {
	path, err := s.path(name)
	if err != nil {
		return Record{}, err
	}
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return Record{}, fmt.Errorf("no local record for run %q", name)
	}
	if err != nil {
		return Record{}, err
	}
	var record Record
	// Existing shell and counter records have no program metadata.
	if json.Unmarshal(data, &record) != nil || record.Host == "" || !validID.MatchString(record.ID) ||
		(record.Kind != "" && !record.Kind.Valid()) {
		return Record{}, fmt.Errorf("invalid local record for run %q", name)
	}
	return record, nil
}
