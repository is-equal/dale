package terminal

import (
	"io"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/charmbracelet/x/ansi"
)

var noon = time.Date(2026, 12, 23, 12, 0, 0, 0, time.UTC)

// terminal keeps what a person sees. As most terminals do, it wraps the lines again when the
// window changes.
type terminal struct {
	t          *testing.T
	cols, rows int

	mu     sync.Mutex
	raw    strings.Builder
	lines  []row
	y, x   int
	hidden bool
	echo   bool
}

type cell struct {
	text  string
	width int
}

// row is one line of the window. It is wrapped if its text goes on in the next one.
type row struct {
	cells   []cell
	wrapped bool
}

func newTerminal(t *testing.T, cols, rows int) *terminal {
	return &terminal{t: t, cols: cols, rows: rows, lines: make([]row, 1), echo: true}
}

func (term *terminal) Write(b []byte) (int, error) {
	term.mu.Lock()
	defer term.mu.Unlock()
	term.raw.Write(b)
	text := strings.ReplaceAll(string(b), repair, "")
	var state byte
	for len(text) > 0 {
		seq, width, n, next := ansi.DecodeSequence(text, state, nil)
		text, state = text[n:], next
		term.apply(seq, width)
	}
	return len(b), nil
}

func (term *terminal) apply(seq string, width int) {
	switch {
	case width > 0:
		term.put(cell{seq, width})
	case seq == "\n":
		term.down(false)
	case seq == "\r":
		term.x = 0
	case seq == ansi.EraseScreenBelow:
		term.lines = term.lines[:term.y+1]
		term.eraseRight()
	case seq == ansi.EraseLineRight:
		term.eraseRight()
	case seq == ansi.HideCursor:
		term.hidden = true
	case seq == ansi.ShowCursor:
		term.hidden = false
	case strings.HasSuffix(seq, "A"):
		term.up(strings.Trim(seq, "\x1b[A"))
	case seq == ansi.SetModeSynchronizedOutput, seq == ansi.ResetModeSynchronizedOutput, colorCode.MatchString(seq):
	default:
		term.t.Errorf("the terminal got the code %q", seq)
	}
}

func (term *terminal) line() *row { return &term.lines[term.y] }

func (term *terminal) eraseRight() {
	line := term.line()
	line.cells, line.wrapped = line.cells[:min(term.x, len(line.cells))], false
}

func (term *terminal) up(digits string) {
	n := 0
	for _, digit := range digits {
		n = n*10 + int(digit-'0')
	}
	top := max(len(term.lines)-term.rows, 0)
	term.y = max(term.y-max(n, 1), top)
}

func (term *terminal) down(wrapped bool) {
	term.line().wrapped = wrapped
	term.y, term.x = term.y+1, 0
	if term.y == len(term.lines) {
		term.lines = append(term.lines, row{})
	}
}

// put uses one element for each column, and an empty one after a wide character.
func (term *terminal) put(c cell) {
	if term.x+c.width > term.cols {
		term.down(true)
	}
	line := term.line()
	for len(line.cells) < term.x+c.width {
		line.cells = append(line.cells, cell{" ", 1})
	}
	line.cells[term.x] = c
	if c.width == 2 {
		line.cells[term.x+1] = cell{}
	}
	term.x += c.width
}

// resize expects the cursor in the first column, where dale leaves it.
func (term *terminal) resize(cols int) {
	term.mu.Lock()
	defer term.mu.Unlock()
	old, oldY, newY := term.lines, term.y, 0
	term.cols, term.lines, term.y, term.x = cols, make([]row, 1), 0, 0
	for i, line := range old {
		if i == oldY {
			newY = term.y
		}
		for _, c := range line.cells {
			if c.width > 0 {
				term.put(c)
			}
		}
		if i < len(old)-1 && !line.wrapped {
			term.down(false)
		}
	}
	term.y, term.x = newY, 0
}

// text is every line as the programs wrote it, without the breaks of the window.
func (term *terminal) text() string {
	term.mu.Lock()
	defer term.mu.Unlock()
	var all strings.Builder
	for _, r := range term.lines {
		for _, c := range r.cells {
			all.WriteString(c.text)
		}
		if !r.wrapped {
			all.WriteString("\n")
		}
	}
	return all.String()
}

func (term *terminal) bytes() string {
	term.mu.Lock()
	defer term.mu.Unlock()
	return term.raw.String()
}

func (term *terminal) hasEcho() bool {
	term.mu.Lock()
	defer term.mu.Unlock()
	return term.echo
}

func (term *terminal) setEcho(on bool) {
	term.mu.Lock()
	defer term.mu.Unlock()
	term.echo = on
}

func (term *terminal) size() (cols, rows int) {
	term.mu.Lock()
	defer term.mu.Unlock()
	return term.cols, term.rows
}

func (term *terminal) checkRestored() {
	term.t.Helper()
	if !term.hasEcho() {
		term.t.Error("the keyboard has no echo")
	}
	term.mu.Lock()
	defer term.mu.Unlock()
	if term.hidden {
		term.t.Error("the cursor is hidden")
	}
	if term.x != 0 {
		term.t.Errorf("the cursor is at column %d", term.x)
	}
}

func (term *terminal) device() device {
	restore := func() { term.setEcho(true) }
	return device{
		in: strings.NewReader(""), out: term, err: term, size: term.size,
		asks: true, outTerminal: true, errTerminal: true, color: true,
		hideKeys: func() func() {
			term.setEcho(false)
			return restore
		},
		keepKeys:   func() func() { return restore },
		readerGone: func() bool { return false },
		dropKeys:   func() {},
	}
}

type clock struct {
	mu  sync.Mutex
	now time.Time
}

func (c *clock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func (c *clock) pass(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = c.now.Add(d)
}

// liveRun is a live screen on a terminal. A test calls turn, as the loop does every 50 ms.
type liveRun struct {
	*live
	term  *terminal
	clock *clock
}

func startLive(t *testing.T, cols int, tasks ...string) *liveRun {
	t.Helper()
	term, clock := newTerminal(t, cols, 24), &clock{now: noon}
	r := &liveRun{live: newLive(term.device(), clock.Now), term: term, clock: clock}
	r.Start(tasks)
	return r
}

func (r *liveRun) after(d time.Duration) string {
	r.clock.pass(d)
	r.turn()
	return r.term.text()
}

// plainRun is a screen without a terminal. A test calls turn, as the loop does every second.
type plainRun struct {
	*plain
	out, err *strings.Builder
	clock    *clock
}

func startPlain(gitHub bool, tasks ...string) *plainRun {
	r := &plainRun{out: &strings.Builder{}, err: &strings.Builder{}, clock: &clock{now: noon}}
	r.plain = newPlain(pipes(r.out, r.err), r.clock.Now, gitHub)
	r.Start(tasks)
	return r
}

func pipes(out, err io.Writer) device {
	nothing := func() func() { return func() {} }
	return device{
		in: strings.NewReader(""), out: out, err: err, hideKeys: nothing, keepKeys: nothing, readerGone: func() bool { return true },
		dropKeys: func() {},
		size:     func() (int, int) { return 80, 24 },
	}
}

func running(name string, kind StepKind) Task {
	return Task{Name: name, State: Running, Start: noon, Step: Step{Kind: kind, Start: noon}}
}

func ended(name string, state State) Task {
	return Task{Name: name, State: state, Start: noon, End: noon.Add(2 * time.Second)}
}

func parallel(t Task) Task {
	t.Parallel = true
	return t
}

// squeeze makes the spaces between two words one, because the columns are not a rule.
func squeeze(text string) string { return strings.Join(strings.Fields(text), " ") }

// expectInOrder fails if a part is missing or comes before the one that precedes it.
func expectInOrder(t *testing.T, text string, parts ...string) {
	t.Helper()
	rest := squeeze(text)
	for _, part := range parts {
		_, after, found := strings.Cut(rest, squeeze(part))
		if !found {
			t.Errorf("no %q at its place in:\n%s", part, text)
			return
		}
		rest = after
	}
}

func expectNone(t *testing.T, text string, parts ...string) {
	t.Helper()
	for _, part := range parts {
		if strings.Contains(text, part) {
			t.Errorf("%q is in:\n%s", part, text)
		}
	}
}
