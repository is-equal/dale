//go:build unix

package proc

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
	"sync"
	"syscall"
)

// GuardianArg is the only argument of the guardian. The main function calls GuardianMain for it,
// before anything else.
const GuardianArg = "__dale-guardian"

// guardian is a second process of dale. It holds one end of a pipe and a list of groups. If somebody
// kills dale, the pipe closes, and the guardian kills these groups.
type guardian struct {
	pipe *os.File

	mu   sync.Mutex
	last int
}

func startGuardian() (*guardian, error) {
	self, err := os.Executable()
	if err != nil {
		return nil, err
	}
	read, write, err := os.Pipe()
	if err != nil {
		return nil, err
	}
	defer read.Close()
	// With the root as its folder, it holds no folder of the project. In a session of its own, no
	// signal to the group of dale ends it.
	p, err := os.StartProcess(self, []string{self, GuardianArg}, &os.ProcAttr{
		Dir: "/", Env: []string{}, Files: []*os.File{read}, Sys: &syscall.SysProcAttr{Setsid: true},
	})
	if err != nil {
		write.Close()
		return nil, fmt.Errorf("cannot start the guardian: %w", err)
	}
	return &guardian{pipe: write}, p.Release()
}

// close lets the guardian end, because its list is empty.
func (g *guardian) close() { g.pipe.Close() }

// began gives the number to use in ended.
func (g *guardian) began(t *tree) int {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.last++
	line := fmt.Sprintf("began %d %d", g.last, t.group)
	for pid := range t.others {
		line += " " + strconv.Itoa(pid)
	}
	// This fails only if somebody killed the guardian. dale still stops the programs itself.
	_, _ = fmt.Fprintln(g.pipe, line)
	return g.last
}

func (g *guardian) ended(number int) {
	g.mu.Lock()
	defer g.mu.Unlock()
	_, _ = fmt.Fprintln(g.pipe, "ended", number)
}

// GuardianMain waits for the end of dale and gives back the exit code of the guardian.
func GuardianMain() int {
	var all sync.WaitGroup
	for _, t := range readGroups(os.Stdin) {
		all.Go(func() { t.kill() })
	}
	all.Wait()
	return 0
}

func readGroups(from io.Reader) map[int]*tree {
	groups := map[int]*tree{}
	for lines := bufio.NewScanner(from); lines.Scan(); {
		kind, rest, _ := strings.Cut(lines.Text(), " ")
		var numbers []int
		for word := range strings.FieldsSeq(rest) {
			n, err := strconv.Atoi(word)
			if err != nil {
				return groups
			}
			numbers = append(numbers, n)
		}
		switch {
		case kind == "ended" && len(numbers) == 1:
			delete(groups, numbers[0])
		case kind == "began" && len(numbers) >= 2 && numbers[1] > 1:
			t := &tree{group: numbers[1], shared: len(numbers) > 2, ended: true, others: map[int]bool{}}
			for _, pid := range numbers[2:] {
				t.others[pid] = true
			}
			groups[numbers[0]] = t
		}
	}
	return groups
}
