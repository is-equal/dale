package main

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/is-equal/dale/internal/engine/schedule"
)

// stopTheOthers holds the lock that all the dales of the stage share, until the test ends or calls release.
func (s *stage) stopTheOthers() (release func()) {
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
	ledger := store.Ledger()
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
	release = sync.OnceFunc(func() {
		close(free)
		<-ended
	})
	s.t.Cleanup(release)
	return release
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

func TestACallUsesItsFolderAgainWhenTheOtherDaleGoesOn(t *testing.T) {
	s := newStage(t, "task a {\n  run act a\n}\n", "DALE_RESOURCES=")
	release := s.stopTheOthers()
	c := s.start("a")
	a := s.next()
	release()
	cache, err := os.UserCacheDir() // stopTheOthers gave the test the folders of the stage
	if err != nil {
		t.Fatal(err)
	}
	other, err := schedule.OpenStore(filepath.Join(cache, "dale"), nil)
	if err != nil {
		t.Fatal(err)
	}
	ledger := other.Ledger()
	defer ledger.Close()
	seen := func() (task string) {
		err := ledger.Update(func(claims []schedule.Claim) []schedule.Claim {
			for _, claim := range claims {
				task = claim.Task
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
		return task
	}
	for limit := time.Now().Add(10 * time.Second); seen() != "a"; time.Sleep(20 * time.Millisecond) {
		if time.Now().After(limit) {
			t.Fatal("the other dale does not see the task")
		}
	}
	a.end(0, "")
	s.expect(c, 0)
	if files, _ := filepath.Glob(filepath.Join(cache, "dale", "history", "*.json")); len(files) != 1 {
		t.Errorf("dale kept %d histories, want 1", len(files))
	}
}

func TestTheCauseOfNoCacheFolderHasTheStepAndTheOtherOwner(t *testing.T) {
	if runtime.GOOS == "windows" || os.Getuid() == 0 {
		t.Skip("needs a common user of Unix, because the root of the disk belongs to another one")
	}
	// dale cannot see the last folder, as below a folder of root, so the owner is the one of the folder above.
	denied := &fs.PathError{Op: "mkdir", Path: "/dale-is-not-here/history", Err: syscall.EACCES}
	got := cacheReason(fmt.Errorf("make the state folder: %w", denied)).String()
	if got != "mkdir /dale-is-not-here/history: permission denied, and / belongs to root" {
		t.Errorf("got %q", got)
	}
	mine := &fs.PathError{Op: "open", Path: t.TempDir(), Err: syscall.EACCES}
	if got := cacheReason(mine).String(); got != "open "+mine.Path+": permission denied" {
		t.Errorf("got %q for a folder of the person", got)
	}
	file := &fs.PathError{Op: "mkdir", Path: "/x/dale", Err: syscall.EEXIST}
	if got := cacheReason(file).String(); got != "/x/dale is not a folder" {
		t.Errorf("got %q for a file or a link to nothing", got)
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
