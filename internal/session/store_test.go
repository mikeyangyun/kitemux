package session

import (
	"os"
	"path/filepath"
	"sync"
	"testing"
)

func TestConcurrentReservationSurvivesRestart(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "sessions")
	store := Store{Dir: dir}
	results := make(chan Record, 12)
	var wg sync.WaitGroup
	for range cap(results) {
		wg.Go(func() {
			if r, err := store.Reserve("build-1", "studio"); err == nil {
				results <- r
			}
		})
	}
	wg.Wait()
	if len(results) != 1 {
		t.Fatalf("%d reservations, want one", len(results))
	}
	want := <-results
	again := Store{Dir: dir}
	if _, err := again.Reserve("build-1", "other"); err == nil {
		t.Fatal("rebound an existing run")
	}
	got, err := again.Load("build-1")
	if err != nil || got != want || got.Host != "studio" {
		t.Fatalf("loaded %+v, %v", got, err)
	}
	another, err := again.Reserve("build-2", "studio")
	if err != nil || another.ID == got.ID {
		t.Fatalf("second identity %+v, %v", another, err)
	}
	info, err := os.Stat(filepath.Join(dir, "build-1.json"))
	if err != nil || info.Mode().Perm()&0077 != 0 {
		t.Fatal("record must be private")
	}
}

func TestRejectMissingInvalidOrDamagedRecord(t *testing.T) {
	s := Store{Dir: t.TempDir()}
	for _, name := range []string{"", "../other", "demo.foo", "run;id", "RUN", "-n"} {
		if _, err := s.Reserve(name, "lab"); err == nil {
			t.Errorf("accepted %q", name)
		}
	}
	if _, err := s.Load("absent"); err == nil {
		t.Fatal("expected missing record")
	}
	for _, contents := range []string{"{", `{"host":"lab","id":"*"}`, `{"host":"","id":"km-00000000000000000000000000000000"}`} {
		if err := os.WriteFile(filepath.Join(s.Dir, "bad.json"), []byte(contents), 0600); err != nil {
			t.Fatal(err)
		}
		if _, err := s.Load("bad"); err == nil {
			t.Fatal("accepted corrupt record")
		}
	}
}
