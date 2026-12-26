//go:build unix

package process

import (
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"slices"
	"sync"
	"syscall"
	"testing"
	"time"
)

// serverStarts are the usual ways to start a server. None gives the pid of the server to dale.
var serverStarts = []string{"npm", "script", "background", "make"}

func init() {
	for _, name := range serverStarts {
		terminalDales[name] = func(folder string) int { return runWithKeyboard(serverStart(folder, name)) }
		terminalDales[name+" with a timeout"] = func(folder string) int {
			c := serverStart(folder, name)
			c.Timeout = time.Second
			return runWithKeyboard(c)
		}
	}
	terminalDales["left behind"] = func(folder string) int {
		return runWithKeyboard(script("sh", folder, "%[1]s &\nsleep 1\n"))
	}
}

func serverStart(folder, name string) Command {
	switch name {
	case "script":
		return script("bash", folder, "%[1]s\necho end\n")
	case "background":
		return script("bash", folder, "%[1]s &\n%[1]s\n")
	case "make":
		write(folder, "Makefile", "serve:\n\t%[1]s && echo end\n")
		return tool(folder, "make", "serve")
	}
	write(folder, "package.json", `{"scripts": {"serve": "%[1]s && echo end"}}`)
	return tool(folder, "npm", "run", "serve")
}

func script(shell, folder, text string) Command {
	write(folder, "serve.sh", text)
	return tool(folder, shell, "serve.sh")
}

func write(folder, name, text string) {
	server := fmt.Sprintf("'%s' %s sleep '%s'", os.Args[0], childArg, folder)
	_ = os.WriteFile(filepath.Join(folder, name), fmt.Appendf(nil, text, server), 0o600)
}

func tool(folder, name string, args ...string) Command {
	path, _ := exec.LookPath(name)
	return Command{Path: path, Args: args, Dir: folder, Env: os.Environ()}
}

// eachStart skips a tool that this computer does not have.
func eachStart(t *testing.T, test func(t *testing.T, name string, servers int)) {
	for _, name := range serverStarts {
		t.Run(name, func(t *testing.T) {
			if serverStart(t.TempDir(), name).Path == "" {
				t.Skip("not installed")
			}
			servers := 1
			if name == "background" {
				servers = 2
			}
			test(t, name, servers)
		})
	}
}

func TestNoServerIsLeft(t *testing.T) {
	ends := map[string]func(p *Programs, r Running) error{
		"Ctrl-C":          func(p *Programs, r Running) error { p.Interrupt(os.Interrupt); r.Wait(); return nil },
		"end of the task": func(p *Programs, r Running) error { return p.End(1, defaultGrace) },
	}
	eachStart(t, func(t *testing.T, name string, servers int) {
		for how, end := range ends {
			folder := t.TempDir()
			p := programs(t, Options{})
			r := mustStart(t, p, serverStart(folder, name))
			waitChildren(t, folder, servers)
			if err := end(p, r); err != nil {
				t.Errorf("%s: %v", how, err)
			}
			checkNoneLives(t, folder)
		}
	})
}

// On a busy computer the timeout can come before the server starts, and that proves nothing.
func TestNoServerIsLeftAfterATimeout(t *testing.T) {
	eachStart(t, func(t *testing.T, name string, servers int) {
		for timeout := time.Second; timeout < deadline; timeout *= 2 {
			folder := t.TempDir()
			c := serverStart(folder, name)
			c.Timeout = timeout
			mustStart(t, programs(t, Options{}), c).Wait()
			checkNoneLives(t, folder)
			if len(pidsIn(folder)) >= servers {
				return
			}
		}
		t.Fatal("the server never started before the timeout")
	})
}

// The parent of the server can end while dale lists the programs.
func TestServerWithoutAParentEndsWithTheTask(t *testing.T) {
	folder := t.TempDir()
	c := script("sh", folder, "(%[1]s &) &\n")
	var all sync.WaitGroup
	for range 4 {
		p := programs(t, Options{})
		all.Go(func() {
			for task := range 100 {
				r, err := p.Start(c, UnitID(task))
				if err != nil {
					t.Error(err)
					return
				}
				r.Wait()
				if err := p.End(UnitID(task), defaultGrace); err != nil {
					t.Error(err)
				}
			}
		})
	}
	all.Wait()
	checkNoneLives(t, folder)
}

// Each program of this group starts the next one and ends, so one reading of the system can find neither of them. dale
// then takes the group for empty and never ends its server. The last program tells the end with a file, because on Linux
// the signal 0 also finds a program that ended and that nobody cleared yet.
func TestAGroupWithALivingProgramIsNeverEmpty(t *testing.T) {
	p := programs(t, Options{})
	var all sync.WaitGroup
	// More than the cores, so that the system stops a reading in the middle.
	for range 2 * runtime.GOMAXPROCS(0) {
		c := tool(t.TempDir(), "sh", "-c", `next() { if [ $1 -gt 0 ]; then next $(($1 - 1)) & else : > last; fi; }; next 500`)
		group := mustStart(t, p, c).(*running).tree.group
		isLast := func() bool { _, err := os.Stat(filepath.Join(c.Dir, "last")); return err == nil }
		all.Go(func() {
			begin := time.Now()
			for lists := 1; !isLast(); lists++ {
				if time.Since(begin) > deadline {
					t.Error("the last program never started")
					return
				}
				table, err := processesOf(group)
				isAlive := slices.ContainsFunc(table, func(p process) bool { return !p.zombie })
				if err != nil || !isAlive && !isLast() {
					t.Errorf("the list %d of a living group has no program: %v %v", lists, table, err)
					return
				}
			}
		})
	}
	all.Wait()
}

// A signal to a group misses a program that the script is starting at that moment. The one here does as if
// it did not get the first signal.
func TestAProgramThatMissesTheFirstSignalDoesNotTakeAllTheTime(t *testing.T) {
	p := programs(t, Options{Grace: 5 * time.Second})
	out := &text{}
	c := tool(t.TempDir(), "sh", "-c", `sh -c 'trap "trap - TERM" TERM; echo ready; while :; do sleep 0.05; done' & wait`)
	c.Stdout = out.sink()
	r := mustStart(t, p, c)
	out.waitFor(t, "ready")
	begin := time.Now()
	p.Interrupt(syscall.SIGTERM)
	r.Wait()
	if took := time.Since(begin); took > 3*time.Second {
		t.Errorf("it took %v", took)
	}
}

func TestNoServerIsLeftWithTheKeyboard(t *testing.T) {
	if signal.Ignored(os.Interrupt) {
		t.Skip("the shell that started the test in the background made it ignore Ctrl-C")
	}
	eachStart(t, func(t *testing.T, name string, servers int) {
		for how, end := range map[string]func(*session){
			"":                func(s *session) { waitChildren(t, s.folder, servers); s.press("\x03") },
			" with a timeout": func(*session) {}, // on a busy computer it can come before the server starts
		} {
			s := inTerminal(t, name+how)
			end(s)
			s.sees("normal true")
			checkNoneLives(t, s.folder)
		}
	})
}

func TestServerThatAScriptLeftInTheBackgroundEndsWithTheKeyboard(t *testing.T) {
	s := inTerminal(t, "left behind")
	s.sees("end 0")
	waitChildren(t, s.folder, 1)
	checkNoneLives(t, s.folder)
}

func TestNoServerIsLeftWhenDaleIsKilledByForce(t *testing.T) {
	eachStart(t, func(t *testing.T, name string, servers int) {
		for i := range 20 {
			s := &session{folder: t.TempDir()}
			if i%2 == 0 {
				s = inTerminal(t, name)
			} else {
				cmd := exec.Command(os.Args[0], daleArg, name, s.folder)
				cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
				if err := cmd.Start(); err != nil {
					t.Fatal(err)
				}
				s.dale = cmd.Process
			}
			waitChildren(t, s.folder, servers)
			_ = s.dale.Kill()
			if i%2 == 1 {
				_, _ = s.dale.Wait()
			}
			waitFor(t, "the end of the servers", func() bool { return len(livingIn(s.folder)) == 0 })
		}
	})
}

// The neighbor is the other side of a pipe, for example "dale test | tee log".
func TestNeighborInTheGroupOfDaleStaysAlive(t *testing.T) {
	s := inTerminal(t, "with a neighbor")
	s.sees("neighbor alive")
}
