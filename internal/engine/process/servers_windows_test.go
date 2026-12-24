package process

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

// serverStarts are the usual ways to start a server. None gives the pid of the server to dale.
var serverStarts = map[string]func(folder string) Command{
	"command file": func(folder string) Command { return Command{Path: serverFile(folder), Env: os.Environ()} },
	"cmd":          func(folder string) Command { return tool("cmd", "/d", "/c", serverFile(folder)) },
	"powershell": func(folder string) Command {
		return tool("powershell", "-NoProfile", "-Command", fmt.Sprintf("& '%s' %s sleep '%s'; echo end", os.Args[0], childArg, folder))
	},
}

func init() {
	for name, server := range serverStarts {
		terminalDales[name] = func(folder string) int {
			r, err := New(Options{}).Start(server(folder), 1)
			if err != nil {
				fmt.Fprintln(os.Stderr, err)
				return 1
			}
			r.Wait()
			return 0
		}
	}
}

func serverFile(folder string) string {
	file := filepath.Join(folder, "serve.cmd")
	_ = os.WriteFile(file, fmt.Appendf(nil, "@\"%s\" %s sleep \"%s\"\r\n@echo end\r\n", os.Args[0], childArg, folder), 0o600)
	return file
}

// tool gives the path with "/", as the search of dale does.
func tool(name string, args ...string) Command {
	path, _ := exec.LookPath(name)
	return Command{Path: filepath.ToSlash(path), Args: args, Env: os.Environ()}
}

func TestNoServerIsLeftAtTheEndOfTheTask(t *testing.T) {
	for name, server := range serverStarts {
		t.Run(name, func(t *testing.T) {
			folder := t.TempDir()
			p := programs(t, Options{})
			mustStart(t, p, server(folder))
			waitChildren(t, folder, 1)
			if err := p.End(1, 100*time.Millisecond); err != nil {
				t.Error(err)
			}
			checkNoneLives(t, folder)
		})
	}
}

// PowerShell can take 10 s to start, too long for a test of the time.
func TestNoServerIsLeftAfterATimeout(t *testing.T) {
	for _, name := range []string{"command file", "cmd"} {
		t.Run(name, func(t *testing.T) {
			folder := t.TempDir()
			c := serverStarts[name](folder)
			c.Timeout = 2 * time.Second
			r := mustStart(t, programs(t, Options{Grace: 100 * time.Millisecond}), c)
			waitChildren(t, folder, 1)
			r.Wait()
			checkNoneLives(t, folder)
		})
	}
}

func TestNoServerIsLeftWhenDaleIsKilledByForce(t *testing.T) {
	servers := map[string]int{"command file": 1, "cmd": 1, "powershell": 1, "forgotten": 4}
	for name, count := range servers {
		t.Run(name, func(t *testing.T) {
			folder := t.TempDir()
			dale := exec.Command(os.Args[0], daleArg, name, folder)
			if err := dale.Start(); err != nil {
				t.Fatal(err)
			}
			waitChildren(t, folder, count)
			_ = dale.Process.Kill()
			_ = dale.Wait()
			waitFor(t, "the end of the servers", func() bool { return len(livingIn(folder)) == 0 })
		})
	}
}
