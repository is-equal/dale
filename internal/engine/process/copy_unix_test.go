//go:build unix

package process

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

// programVariable has the file of the programs, because the file of dale goes away in these tests.
const programVariable = "DALE_TEST_PROGRAM"

var upgrades = map[string]func(dale string) error{
	"deleted": os.Remove,
	"replaced": func(dale string) error {
		other := dale + ".new"
		if err := os.WriteFile(other, []byte("#!/bin/sh\n"), 0o700); err != nil {
			return err
		}
		return os.Rename(other, dale)
	},
}

func init() {
	for name, upgrade := range upgrades {
		terminalDales[name] = func(folder string) int { return upgradedDale(folder, upgrade) }
	}
}

func upgradedDale(folder string, upgrade func(string) error) int {
	p := New(Options{})
	c := child(folder, "tree", "sleep")
	c.Path = os.Getenv(programVariable)
	_, first := p.Start(c, 0)
	changed := upgrade(os.Args[0])
	_, second := p.Start(c, 1)
	if err := errors.Join(first, changed, second); err != nil {
		_ = os.WriteFile(filepath.Join(folder, "failed"), []byte(err.Error()), 0o600)
		return 1
	}
	_ = os.WriteFile(filepath.Join(folder, "started"), nil, 0o600)
	time.Sleep(time.Minute)
	return 0
}

func TestUpgradeOfDaleDoesNotStopTheNextProgram(t *testing.T) {
	self, err := os.ReadFile(os.Args[0])
	if err != nil {
		t.Fatal(err)
	}
	program, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	for name := range upgrades {
		t.Run(name, func(t *testing.T) {
			folder, dale := t.TempDir(), filepath.Join(t.TempDir(), "dale")
			if err := os.WriteFile(dale, self, 0o700); err != nil {
				t.Fatal(err)
			}
			cmd := exec.Command(dale, daleArg, name, folder)
			cmd.Env = append(os.Environ(), programVariable+"="+program)
			if err := cmd.Start(); err != nil {
				t.Fatal(err)
			}
			waitFor(t, "the start of both programs", func() bool {
				if reason, err := os.ReadFile(filepath.Join(folder, "failed")); err == nil {
					t.Fatalf("dale said: %s", reason)
				}
				_, err := os.Stat(filepath.Join(folder, "started"))
				return err == nil
			})
			waitChildren(t, folder, 4)
			_ = cmd.Process.Kill()
			_ = cmd.Wait()
			waitFor(t, "the end of every program", func() bool { return len(livingIn(folder)) == 0 })
		})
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
