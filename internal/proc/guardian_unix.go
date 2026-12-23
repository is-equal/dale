//go:build unix

package proc

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"golang.org/x/sys/unix"
)

// GuardianArg is the only argument of the guardian. The main function calls GuardianMain for it,
// before anything else.
const GuardianArg = "__dale-guardian"

const (
	// guardianLimit is for a program that the system does not let the guardian kill.
	guardianLimit = 10 * time.Second
	// quietTime is how long nothing may be alive before the guardian believes it, because a process
	// that is starting is not in the table yet.
	quietTime = 30 * time.Millisecond
)

// guardian is a second process of dale. It holds one end of a pipe. If somebody kills dale, the pipe
// closes, and the guardian kills the programs.
type guardian struct {
	process *os.Process
	pipe    *os.File
}

func startGuardian(command []string, w *watcher) (*guardian, error) {
	if command == nil {
		self, err := os.Executable()
		if err != nil {
			return nil, err
		}
		command = []string{self, GuardianArg}
	}
	read, write, err := os.Pipe()
	if err != nil {
		return nil, err
	}
	defer read.Close()
	readyRead, readyWrite, err := os.Pipe()
	if err != nil {
		write.Close()
		return nil, err
	}
	defer readyRead.Close()
	// The folder is the root, so that the guardian holds no folder of the project. The environment has
	// the mark of an outer dale, which also has to find this guardian.
	p, err := os.StartProcess(command[0], command, &os.ProcAttr{
		Dir: "/", Files: []*os.File{read, readyWrite}, Sys: &syscall.SysProcAttr{Setsid: true},
	})
	readyWrite.Close()
	if err != nil {
		write.Close()
		return nil, fmt.Errorf("cannot start the guardian: %w", err)
	}
	if identity, err := identify(p.Pid); err == nil {
		w.ignored[identity.id] = true
	}
	g := &guardian{process: p, pipe: write}
	g.tell("dale %d %d %d %s %d", w.self.pid, w.self.id, w.self.version, w.run, w.brand)
	// A program that starts before the guardian is ready can lose its child from sight.
	if _, err := readyRead.Read(make([]byte, 1)); err != nil {
		g.dismiss()
		return nil, fmt.Errorf("the guardian did not start: %w", err)
	}
	return g, nil
}

func (g *guardian) session(sid int) { g.tell("session %d", sid) }

func (g *guardian) member(p process) { g.tell("member %d %d %d", p.pid, p.id, p.version) }

func (g *guardian) tell(format string, args ...any) {
	// This fails only if somebody killed the guardian. dale still stops the programs itself.
	_, _ = fmt.Fprintf(g.pipe, format+"\n", args...)
}

func (g *guardian) dismiss() {
	g.tell("bye")
	g.pipe.Close()
	_, _ = g.process.Wait()
}

// GuardianMain waits for the end of dale and gives back the exit code of the guardian.
func GuardianMain() int {
	signal.Ignore(unix.SIGINT, unix.SIGTERM, unix.SIGHUP, unix.SIGQUIT)
	w, err := readCharge(os.Stdin, os.Stdout)
	if err != nil {
		return 1
	}
	if w != nil {
		w.killAll()
	}
	return 0
}

var errCharge = errors.New("unknown message")

// readCharge reads the messages of dale until it dies. It gives back nothing if dale said goodbye.
func readCharge(from io.Reader, ready io.Writer) (*watcher, error) {
	var w *watcher
	lines := bufio.NewScanner(from)
	for lines.Scan() {
		kind, rest, _ := strings.Cut(lines.Text(), " ")
		if kind == "bye" {
			return nil, nil
		}
		if kind == "dale" {
			var err error
			if w, err = newCharge(rest); err != nil {
				return nil, err
			}
			if _, err := fmt.Fprintln(ready); err != nil {
				return nil, err
			}
			continue
		}
		if w == nil {
			return nil, errCharge
		}
		if err := w.note(kind, rest); err != nil {
			return nil, err
		}
	}
	if w == nil {
		return nil, errCharge
	}
	return w, lines.Err()
}

func newCharge(message string) (*watcher, error) {
	var dale process
	var run string
	var b brand
	if _, err := fmt.Sscan(message, &dale.pid, &dale.id, &dale.version, &run, &b); err != nil {
		return nil, err
	}
	self, err := identify(os.Getpid())
	if err != nil {
		return nil, err
	}
	w := newWatcher(dale, run, b)
	w.ignored[self.id] = true
	// What dale started in its last moment is a child of dale and nothing more.
	w.members[dale.id] = w.strays
	w.record(dale, w.strays)
	// Between the death of dale and the first search, a program can still start others.
	forks, err := watchForks(w)
	if err != nil {
		return nil, err
	}
	w.onAdd = forks.add
	return w, nil
}

func (w *watcher) note(kind, rest string) error {
	w.mu.Lock()
	defer w.mu.Unlock()
	switch kind {
	case "session":
		var sid int
		if _, err := fmt.Sscan(rest, &sid); err != nil {
			return err
		}
		w.sessions[sid] = w.strays
	case "member":
		var p process
		if _, err := fmt.Sscan(rest, &p.pid, &p.id, &p.version); err != nil {
			return err
		}
		w.join(p, w.strays)
	default:
		return errCharge
	}
	return nil
}

func (w *watcher) killAll() {
	begin := time.Now()
	for quiet := time.Now(); time.Since(quiet) < quietTime && time.Since(begin) < guardianLimit; {
		if w.strays.alive() {
			w.strays.kill()
			quiet = time.Now()
		}
		time.Sleep(killPause)
	}
}
