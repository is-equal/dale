//go:build unix

package process

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"golang.org/x/sys/unix"
)

// GuardianArg is the first argument of the guardian and of a copy of dale that becomes a program. The main function calls GuardianMain for it, before anything else.
const GuardianArg = "__dale-guardian"

// guardian is a second process of dale. It holds one end of a pipe and a list of groups. If somebody
// kills dale, the pipe closes, and the guardian kills these groups.
type guardian struct {
	pipe    *os.File
	process *os.Process
	list    listing     // for the trees of dale
	file    os.FileInfo // of dale, before the guardian came from it; nil if unknown. macOS compares it before each copy

	mu   sync.Mutex
	last int
}

// startGuardian starts the guardian again if a signal for the group of dale ended it at its birth, as startAlone does for a
// program of the cleanup, and until the end by force.
func startGuardian(forced <-chan struct{}) (*guardian, error) {
	file, _ := os.Stat(ownPath) // nil makes no copy on macOS
	for {
		g, ended, err := bearGuardian()
		if err != nil {
			return nil, fmt.Errorf("cannot start the guardian: %w", err)
		}
		if ended == nil {
			g.file = file
			return g, nil
		}
		if !isLostBirth(ended) {
			return nil, fmt.Errorf("the guardian ended at its start, with %v", ended)
		}
		if isForced(forced) {
			return nil, ErrInterrupted
		}
	}
}

// bearGuardian starts the guardian once. It gives the state of a guardian that ended before it wrote becomes. The
// guardian writes it after its exec, so then it is in its own session and no signal to the group of dale ends it.
func bearGuardian() (g *guardian, ended *os.ProcessState, err error) {
	read, write, err := os.Pipe()
	if err != nil {
		return nil, nil, err
	}
	defer read.Close()
	birth, born, err := os.Pipe()
	if err != nil {
		write.Close()
		return nil, nil, err
	}
	defer birth.Close()
	// With the root as its folder, it holds no folder of the project.
	p, err := os.StartProcess(ownPath, []string{ownPath, GuardianArg}, &os.ProcAttr{
		Dir: "/", Env: []string{}, Files: []*os.File{read, born}, Sys: &syscall.SysProcAttr{Setsid: true},
	})
	born.Close()
	if err != nil {
		write.Close()
		return nil, nil, err
	}
	sign := make([]byte, len(becomes))
	if _, err := io.ReadFull(birth, sign); err == nil && string(sign) == becomes {
		return &guardian{pipe: write, process: p, list: processesOf}, nil, nil
	}
	write.Close()
	ended, err = p.Wait()
	return nil, ended, err
}

const stoppedCheck = 100 * time.Millisecond

// watch is for work that waits for room in the pipe. If somebody stopped the guardian, nobody reads the pipe,
// so watch kills the guardian, and each write then fails at once. A guardian that only skips lines could go on
// later with an old list and kill a group of somebody else. One that is only slow is not touched.
func (g *guardian) watch() (stop func()) {
	done := make(chan struct{})
	go func() {
		ticker := time.NewTicker(stoppedCheck)
		defer ticker.Stop()
		for {
			select {
			case <-done:
				return
			case <-ticker.C:
				if isStopped(g.process.Pid) && g.isFull() {
					_ = g.process.Kill()
				}
			}
		}
	}()
	return func() { close(done) }
}

// isFull does not use Fd, which changes how the writes wait.
func (g *guardian) isFull() (full bool) {
	pipe, err := g.pipe.SyscallConn()
	if err != nil {
		return false
	}
	_ = pipe.Control(func(number uintptr) {
		ready, err := unix.Poll([]unix.PollFd{{Fd: int32(number), Events: unix.POLLOUT}}, 0)
		full = err == nil && ready == 0
	})
	return full
}

// send fails only if the guardian is dead. dale still stops the programs itself.
func (g *guardian) send(line string) {
	defer g.watch()()
	_, _ = fmt.Fprintln(g.pipe, line)
}

// close lets the guardian end, because its list is empty and no program is starting.
func (g *guardian) close() {
	g.send("closed")
	g.pipe.Close()
}

// next gives the number that a tree has in began and ended.
func (g *guardian) next() int {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.last++
	return g.last
}

// began is for a program that does not start as a copy of dale. A copy tells its group itself, in
// becomeProgram.
func (g *guardian) began(t *tree) {
	g.mu.Lock()
	defer g.mu.Unlock()
	line := fmt.Sprintf("began %d %d", t.number, t.group)
	if t.shared {
		line += " " + string(t.dale)
	}
	for other := range t.others {
		line += " " + string(other)
	}
	g.send(line)
}

func (g *guardian) ended(number int) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.send(fmt.Sprintf("ended %d", number))
}

// guard waits for the end of dale and kills the groups of the list. It says if dale closed the list itself.
func guard() (closed bool) {
	// This fails only for a dale that does not read it, such as an older version.
	_, _ = os.Stdout.WriteString(becomes)
	os.Stdout.Close()
	groups, closed := readGroups(os.Stdin)
	var all sync.WaitGroup
	for _, t := range groups {
		all.Go(func() { t.kill() })
	}
	all.Wait()
	return closed
}

// readGroups gives the groups that began and did not end, by the number of their tree. A last line without its end
// is not read: dale died while it wrote it, before it opened the program, and a part of the others is missing.
func readGroups(from io.Reader) (groups map[string]*tree, closed bool) {
	groups = map[string]*tree{}
	for lines := bufio.NewReader(from); ; {
		line, err := lines.ReadString('\n')
		if err != nil {
			return groups, closed
		}
		words := strings.Fields(line)
		closed = len(words) == 1 && words[0] == "closed"
		if len(words) == 2 && words[0] == "ended" {
			delete(groups, words[1])
		}
		if len(words) < 3 || words[0] != "began" {
			continue
		}
		group, err := strconv.Atoi(words[2])
		if err != nil || group <= 1 {
			continue
		}
		groups[words[1]] = readTree(group, words[3:])
	}
}

// readTree gets dale and the others of a shared group. For a group of its own there is none.
func readTree(group int, others []string) *tree {
	t := &tree{list: processesOf, group: group, ended: true, others: map[identity]bool{}}
	if len(others) == 0 {
		return t
	}
	t.shared, t.dale = true, identity(others[0])
	for _, other := range others {
		t.others[identity(other)] = true
	}
	return t
}
