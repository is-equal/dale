package process

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

const (
	childArg = "__child"
	daleArg  = "__dale"
)

// The test binary plays the programs, the dale that somebody kills, and the guardian.
func TestMain(m *testing.M) {
	if len(os.Args) > 1 {
		switch os.Args[1] {
		case GuardianArg:
			if code, played := playCopy(); played {
				os.Exit(code)
			}
			// dale gives the guardian no variables, so the GORACE below does not reach it. os.Exit(0) then sleeps for 1 s
			// under the race detector, and syscall.Exit does not.
			syscall.Exit(GuardianMain())
		case childArg:
			os.Exit(childMain(os.Args[2], os.Args[3], os.Args[4:]))
		case daleArg:
			os.Exit(daleMain(os.Args[2], os.Args[3]))
		}
	}
	// The race detector makes each program sleep for 1 s at its end.
	os.Setenv("GORACE", "atexit_sleep_ms=0")
	os.Exit(m.Run())
}

var children map[string]func(folder string, args []string) int

// The map is filled here because its functions reach it again.
func init() {
	children = map[string]func(folder string, args []string) int{
		"sleep": func(string, []string) int { time.Sleep(time.Minute); return 0 },
		"stubborn": func(string, []string) int {
			signal.Ignore(stubbornSignals...)
			fmt.Println("ready")
			time.Sleep(time.Minute)
			return 0
		},
		"polite": func(string, []string) int {
			stop := make(chan os.Signal, 1)
			signal.Notify(stop, os.Interrupt)
			fmt.Println("ready")
			<-stop
			fmt.Println("cleaned")
			return 0
		},
		"exit": func(_ string, args []string) int {
			fmt.Print("half")
			code, _ := strconv.Atoi(args[0])
			return code
		},
		"mixed": func(string, []string) int {
			for i := range 200 {
				fmt.Fprintf([]*os.File{os.Stdout, os.Stderr}[i%2], "%d\n", i)
			}
			return 0
		},
		"cat":   func(string, []string) int { _, _ = io.Copy(os.Stdout, os.Stdin); return 0 },
		"close": func(string, []string) int { os.Stdin.Close(); fmt.Print("ok"); return 0 },
		"flood": func(string, []string) int {
			w := bufio.NewWriter(os.Stdout)
			defer w.Flush()
			for range 20000 {
				fmt.Fprintln(w, "a line of a big log")
			}
			return 0
		},
		"args": func(_ string, args []string) int { fmt.Printf("%q", args); return 0 },
		"burn": func(string, []string) int {
			sum := 0
			for i := range 1_000_000_000 {
				sum += i & 3
			}
			return sum & 1
		},
		"memory": func(_ string, args []string) int {
			megabytes, _ := strconv.Atoi(args[0])
			block := make([]byte, megabytes<<20)
			for i := range block {
				block[i] = byte(i)
			}
			fmt.Println("ready")
			time.Sleep(time.Minute)
			return int(block[1])
		},
		"forgotten": func(folder string, _ []string) int { fmt.Print("done"); return begin(folder, true, "sleep") },
		"daemon":    func(folder string, _ []string) int { return begin(folder, false, "sleep") },
		"tree": func(folder string, args []string) int {
			begin(folder, true, args[0], args[1:]...)
			time.Sleep(time.Minute)
			return 0
		},
		"family": func(folder string, _ []string) int {
			begin(folder, true, "stubborn")
			begin(folder, true, "tree", "sleep")
			begin(folder, false, "daemon")
			begin(folder, false, "daemon")
			time.Sleep(time.Minute)
			return 0
		},
	}
}

// copies play another binary in the place of the copy of dale, such as the one of an update, by the kind of the program.
var copies = map[string]func(folder string, args []string) (code int, played bool){}

// playCopy reads the arguments of startCopy for a program of child.
func playCopy() (code int, played bool) {
	if len(os.Args) < 9 || os.Args[6] != childArg {
		return 0, false
	}
	play, ok := copies[os.Args[7]]
	if !ok {
		return 0, false
	}
	return play(os.Args[8], os.Args[9:])
}

// childMain writes the pid as the name of a file, because a daemon has no output.
func childMain(kind, folder string, args []string) int {
	if err := os.WriteFile(filepath.Join(folder, strconv.Itoa(os.Getpid())), []byte(kind), 0o600); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 99
	}
	return children[kind](folder, args)
}

// begin starts a program and does not wait for it. A program that is not attached leaves the outputs
// of its parent, and the group too if dale still finds it there.
func begin(folder string, attached bool, kind string, args ...string) int {
	cmd := exec.Command(os.Args[0], append([]string{childArg, kind, folder}, args...)...)
	if attached {
		cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	} else {
		detach(cmd)
	}
	if err := cmd.Start(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 98
	}
	return 0
}

func child(folder, kind string, args ...string) Command {
	return Command{Path: os.Args[0], Args: append([]string{childArg, kind, folder}, args...), Env: os.Environ()}
}

// daleMain is a dale that never ends on its own.
func daleMain(kind, folder string) int {
	if run, ok := terminalDales[kind]; ok {
		return run(folder)
	}
	p := New(Options{})
	for unit := range 2 {
		if _, err := p.Start(child(folder, kind), UnitID(unit)); err != nil {
			fmt.Fprintln(os.Stderr, err)
			return 1
		}
	}
	time.Sleep(time.Minute)
	return 0
}

func pidsIn(folder string) []int {
	entries, _ := os.ReadDir(folder)
	var pids []int
	for _, e := range entries {
		if pid, err := strconv.Atoi(e.Name()); err == nil {
			pids = append(pids, pid)
		}
	}
	return pids
}

func livingIn(folder string) []string {
	var living []string
	for _, pid := range alive(pidsIn(folder)) {
		kind, _ := os.ReadFile(filepath.Join(folder, strconv.Itoa(pid)))
		living = append(living, fmt.Sprintf("%s %d", kind, pid))
	}
	return living
}

func checkNoneLives(t *testing.T, folder string) {
	t.Helper()
	if living := livingIn(folder); len(living) > 0 {
		t.Fatalf("still alive: %s", strings.Join(living, ", "))
	}
}

// deadline is only for a test that hangs. No test waits for it when the rule holds. It is long, because PowerShell can take
// more than 60 s to start on a busy Windows.
const deadline = 3 * time.Minute

func waitFor(t *testing.T, what string, ok func() bool) {
	t.Helper()
	for begin := time.Now(); !ok(); time.Sleep(2 * time.Millisecond) {
		if time.Since(begin) > deadline {
			t.Fatalf("never saw %s", what)
		}
	}
}

func waitChildren(t *testing.T, folder string, count int) {
	t.Helper()
	waitFor(t, fmt.Sprintf("%d programs", count), func() bool { return len(pidsIn(folder)) >= count })
}
