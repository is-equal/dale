package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/is-equal/dale/internal/engine/schedule"
)

// stopTheOthers holds the lock that all the dales of the stage share.
func (s *stage) stopTheOthers() {
	s.t.Helper()
	for _, pair := range s.env {
		if name, value, _ := strings.Cut(pair, "="); name == "HOME" || name == "XDG_CACHE_HOME" || name == "LOCALAPPDATA" {
			s.t.Setenv(name, value)
		}
	}
	cache, err := os.UserCacheDir()
	if err != nil {
		s.t.Fatal(err)
	}
	store, err := schedule.OpenStore(filepath.Join(cache, "dale"), nil)
	if err != nil {
		s.t.Fatal(err)
	}
	ledger, err := store.Ledger()
	if err != nil {
		s.t.Fatal(err)
	}
	held, free, ended := make(chan struct{}), make(chan struct{}), make(chan struct{})
	go func() {
		defer close(ended)
		ledger.Update(func(c []schedule.Claim) []schedule.Claim {
			close(held)
			<-free
			return c
		})
		ledger.Close()
	}()
	<-held
	s.t.Cleanup(func() {
		close(free)
		<-ended
	})
}

func TestACallBesideADaleThatCannotGoOnRunsAndSaysIt(t *testing.T) {
	s := newStage(t, "task a {\n  run act a\n}\n", "DALE_RESOURCES=")
	s.stopTheOthers()
	output, order := s.perform(0, nil, "a")
	expectOrder(t, order, "a")
	if strings.Count(output, "another dale keeps the lock of the folder") != 1 {
		t.Errorf("dale does not say it once:\n%s", output)
	}
}

func TestACallWithoutACacheFolderWorksAndSaysItOnceOnlyIfItChangesTheRun(t *testing.T) {
	const file = `
task all {
  needs parallel {
    a
    b
  }
}

task a {
  run act a
}

task b {
  run act b
}
`
	s := newStage(t, file, "DALE_RESOURCES=")
	s.joined = true
	const message = "warning: dale cannot use its cache folder\n  Cause: "
	if output, _ := s.perform(0, nil, "all"); strings.Contains(output, message) {
		t.Errorf("the folder works, and dale warns:\n%s", output)
	}

	// A folder cannot be inside a file, also for an administrator and on Windows.
	blocked := filepath.Join(s.folder, "tasks.dale")
	s.env = append(s.env, "HOME="+blocked, "XDG_CACHE_HOME="+blocked, "LOCALAPPDATA="+blocked)
	output, order := s.perform(0, nil, "all")
	if strings.Count(output, message) != 1 || strings.Index(output, message) > strings.Index(output, "done") || len(order) != 2 {
		t.Errorf("dale does not say it once before the tasks, and run them:\n%s", output)
	}
	expectText(t, output, blocked)

	for name, args := range map[string][]string{"one task": {"a"}, "a dry run": {"all", "--dry-run"}} {
		if output, _ := s.perform(0, nil, args...); strings.Contains(output, message) {
			t.Errorf("%s warns:\n%s", name, output)
		}
	}
	s.env = append(s.env, "DALE_RESOURCES=off")
	if output, _ := s.perform(0, nil, "all"); strings.Contains(output, message) {
		t.Errorf("DALE_RESOURCES=off warns:\n%s", output)
	}
}
