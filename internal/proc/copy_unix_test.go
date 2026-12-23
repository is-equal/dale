//go:build unix

package proc

import (
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"golang.org/x/sys/unix"
)

func init() {
	children["leaver that stays"] = func(folder string, _ []string) int {
		children["leaver"](folder, nil)
		time.Sleep(time.Minute)
		return 0
	}
}

func TestProgramThatLeftItsGroupDoesNotHideTheEndOfDaleFromTheGuardian(t *testing.T) {
	folder := t.TempDir()
	cmd := exec.Command(os.Args[0], daleArg, "leaver that stays", folder)
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	waitChildren(t, folder, 4)
	t.Cleanup(func() {
		for _, pid := range alive(pidsIn(folder)) {
			_ = unix.Kill(pid, unix.SIGKILL)
		}
	})
	_ = cmd.Process.Kill()
	_ = cmd.Wait()
	waitFor(t, "the end of the programs in their groups", func() bool { return len(livingIn(folder)) <= 2 })
	for _, name := range livingIn(folder) {
		if !strings.HasPrefix(name, "sleep ") {
			t.Errorf("still alive: %s", name)
		}
	}
}

func TestProgramThatCannotStartGivesTheReasonOfTheSystem(t *testing.T) {
	folder := t.TempDir()
	plain := filepath.Join(folder, "plain")
	if err := os.WriteFile(plain, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	p := programs(t, Options{})
	for name, step := range map[string]struct {
		command Command
		want    error
	}{
		"no program":    {Command{Path: filepath.Join(folder, "none")}, fs.ErrNotExist},
		"no permission": {Command{Path: plain}, fs.ErrPermission},
		"no folder":     {Command{Path: "/bin/sh", Dir: filepath.Join(folder, "none")}, fs.ErrNotExist},
	} {
		if _, err := p.Start(step.command, 1); !errors.Is(err, step.want) {
			t.Errorf("%s: got %v, want %v", name, err, step.want)
		}
	}
}

// Go obeys GODEBUG at the start of a program, and inittrace writes to the errors.
func TestProgramGetsItsExactEnvironmentAndNothingOfDale(t *testing.T) {
	path, err := exec.LookPath("env")
	if err != nil {
		t.Skip("not installed")
	}
	env := []string{"EMPTY=", "GODEBUG=inittrace=1", "TEXT=a:b=c\nd"}
	_, out := run(t, Command{Path: path, Env: env})
	if want := strings.Join(env, "\n") + "\n"; out != want {
		t.Errorf("got %q, want %q", out, want)
	}
}
