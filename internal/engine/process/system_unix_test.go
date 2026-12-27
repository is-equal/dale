//go:build unix

package process

import (
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"slices"
	"syscall"
	"testing"
	"time"

	"golang.org/x/sys/unix"
)

var stubbornSignals = []os.Signal{syscall.SIGINT, syscall.SIGTERM, syscall.SIGHUP}

func detach(*exec.Cmd) {}

// alive does not count a zombie, because in a container nobody clears the orphans.
func alive(pids []int) []int {
	var living []int
	for _, pid := range pids {
		group, err := unix.Getpgid(pid)
		if err != nil {
			continue
		}
		table, _ := processesOf(group)
		if slices.ContainsFunc(table, func(p process) bool { return p.pid == pid && !p.zombie }) {
			living = append(living, pid)
		}
	}
	return living
}

func init() {
	children["counts"] = func(string, []string) int {
		asked := make(chan os.Signal, 8)
		signal.Notify(asked, syscall.SIGTERM)
		fmt.Println("ready")
		for end := time.After(time.Minute); ; {
			select {
			case <-asked:
				fmt.Println("asked")
				end = time.After(300 * time.Millisecond)
			case <-end:
				return 0
			}
		}
	}
	children["leaver"] = func(folder string, _ []string) int {
		cmd := exec.Command(os.Args[0], childArg, "sleep", folder)
		cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
		if cmd.Start() != nil {
			return 98
		}
		return 0
	}
}

func TestProgramThatLeftItsGroupIsNotOfDale(t *testing.T) {
	folder := t.TempDir()
	p := programs(t, Options{})
	mustStart(t, p, child(folder, "leaver")).Wait()
	waitChildren(t, folder, 2)
	if err := p.End(1, 0); err != nil {
		t.Error(err)
	}
	living := alive(pidsIn(folder))
	if len(living) != 1 {
		t.Fatalf("%d programs are alive, want 1", len(living))
	}
	_ = unix.Kill(living[0], unix.SIGKILL)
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

// A program that got one signal cleans, and a second one often ends it at once.
func TestAProgramThatAlreadyStopsGetsNoSecondSignal(t *testing.T) {
	for name, again := range map[string]func(*Programs, Running){
		"a stop":    func(_ *Programs, r Running) { r.Stop(time.Minute) },
		"a signal":  func(p *Programs, _ Running) { p.Interrupt(syscall.SIGTERM) },
		"a timeout": func(*Programs, Running) {},
	} {
		t.Run(name, func(t *testing.T) {
			out := &text{}
			c := child(t.TempDir(), "counts")
			c.Stdout = out.sink()
			if name == "a timeout" {
				c.Timeout = time.Second
			}
			p := programs(t, Options{})
			r := mustStart(t, p, c)
			out.waitFor(t, "ready")
			if name == "a timeout" {
				time.Sleep(850 * time.Millisecond) // so that the time ends while the program cleans
			}
			go r.Stop(time.Minute)
			out.waitFor(t, "asked")
			again(p, r)
			r.Wait()
			if out.String() != "ready\nasked\n" {
				t.Errorf("got %q", out)
			}
		})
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
