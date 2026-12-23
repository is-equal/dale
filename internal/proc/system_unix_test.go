//go:build unix

package proc

import (
	"os"
	"path/filepath"
	"slices"
	"syscall"
	"testing"
	"time"
)

var stubbornSignals = []os.Signal{syscall.SIGINT, syscall.SIGTERM, syscall.SIGHUP}

// alive does not count a zombie, because in a container nobody clears the orphans.
func alive(pids []int) []int {
	table, _ := processes()
	var living []int
	for _, p := range table {
		if !p.zombie && slices.Contains(pids, p.pid) {
			living = append(living, p.pid)
		}
	}
	return living
}

func TestSignalGivesTheCodeOfTheShell(t *testing.T) {
	folder := t.TempDir()
	r := mustStart(t, programs(t, Options{}), child(folder, "sleep"))
	waitChildren(t, folder, 1)
	r.Stop(0)
	if exit, _ := r.Wait(); exit.Code != 137 || exit.Signal != 9 {
		t.Errorf("got %+v", exit)
	}
}

func TestProgramCanCleanUpAfterAnInterrupt(t *testing.T) {
	out := &text{}
	c := child(t.TempDir(), "polite")
	c.Stdout = out.sink()
	p := programs(t, Options{})
	r := mustStart(t, p, c)
	out.waitFor(t, "ready")
	p.Interrupt(os.Interrupt)
	if exit, _ := r.Wait(); exit.Code != 0 || out.String() != "ready\ncleaned\n" {
		t.Errorf("got %+v %q", exit, out)
	}
}

func TestDaemonOfAProgramThatEndedStopsWithTheTask(t *testing.T) {
	for range 20 {
		folder := t.TempDir()
		p := New(Options{})
		mustStart(t, p, child(folder, "daemon")).Wait()
		waitChildren(t, folder, 2)
		if err := p.End(1, 100*time.Millisecond); err != nil {
			t.Fatal(err)
		}
		checkNoneLives(t, folder)
		p.Close()
	}
}

func TestNewFileKeepsTheModeAndTheLink(t *testing.T) {
	folder := t.TempDir()
	path, link := filepath.Join(folder, "real"), filepath.Join(folder, "link")
	if err := os.WriteFile(path, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("real", link); err != nil {
		t.Fatal(err)
	}
	c := child(t.TempDir(), "exit", "0")
	c.Stdout = ReplaceFile(link)
	run(t, c)
	info, err := os.Lstat(path)
	if err != nil || info.Mode() != 0o600 || info.Size() != 4 {
		t.Errorf("got %v %v", info, err)
	}
	if info, _ := os.Lstat(link); info.Mode()&os.ModeSymlink == 0 {
		t.Error("the link became a file")
	}
}
