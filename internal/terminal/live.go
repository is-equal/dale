package terminal

import (
	"context"
	"io"
	"slices"
	"strings"
	"time"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/is-equal/dale/internal/diagnostic"
)

// showDelay avoids a flash in a short task. cargo uses the same value.
const showDelay = 500 * time.Millisecond

// live keeps the live rows below the lines. On each turn it erases them, writes the new lines and
// draws them again, so a line never mixes with them.
type live struct {
	common
	part      chunk // the line that a program did not end yet
	drawn     []shown
	suspended int
	showAt    time.Time
	frames    *time.Ticker // runs only while dale has the terminal
	showKeys  func()       // puts the echo of the keyboard back
	fixKeys   func()       // puts the keyboard as it was before a program had it
}

func newLive(dev device, now func() time.Time) *live {
	l := &live{frames: time.NewTicker(frameTime)}
	l.init(dev, now, l)
	l.take()
	return l
}

func (l *live) turn() {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.suspended == 0 && !l.asking {
		l.draw(true)
	}
}

func (l *live) look() look {
	cols, _ := l.dev.size()
	return l.lookOf(cols)
}

func (l *live) Update(t Task) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.addChanges(l.plan.update(t), t)
	if t.State == Running && !t.Parallel && (t.Step.Kind == Direct || t.Step.Kind == Printing) {
		l.addHeader(l.look(), t)
	}
	l.flush()
}

// flush leaves the lines for the next turn. It writes them now if there are many, or if a program
// owns the terminal, because then no turn draws.
func (l *live) flush() {
	if !l.asking && (l.suspended > 0 || l.queued > maxQueue) {
		l.draw(l.suspended == 0)
	}
}

// Flush leaves the lines of a terminal for the next turn, because it takes them as long as there is one.
func (l *live) Flush() {
	l.mu.Lock()
	defer l.mu.Unlock()
	waits := slices.ContainsFunc(l.queue, func(line chunk) bool { return line.stream == Stdout })
	if waits && !l.dev.outTerminal && !l.asking {
		l.draw(l.suspended == 0)
	}
}

func (l *live) put(_ string, lines []chunk) {
	l.waitAnswer()
	l.add(lines...)
	l.flush()
}

func (l *live) partial(label string, text shown) {
	if text != "" || l.part.label == label {
		l.part = chunk{stream: Stderr, label: label, text: text}
	}
}

// draw writes the queue and, if visible, the live rows. It writes nothing if nothing changed.
func (l *live) draw(visible bool) {
	cols, height := l.dev.size()
	var rows []shown
	if visible && !l.now().Before(l.showAt) {
		rows = l.rows(cols, height)
	}
	if len(l.queue) == 0 && slices.Equal(rows, l.drawn) {
		return
	}
	var before, after strings.Builder
	before.WriteString(ansi.SetModeSynchronizedOutput)
	if n := heightOf(l.drawn, cols); n > 0 {
		before.WriteString("\r" + ansi.CursorUp(n) + ansi.EraseScreenBelow)
	}
	if len(rows) > 0 && len(l.drawn) == 0 {
		before.WriteString(ansi.HideCursor)
	}
	if len(rows) == 0 && len(l.drawn) > 0 {
		before.WriteString(ansi.ShowCursor)
	}
	for _, row := range rows {
		after.WriteString(string(row) + "\n")
	}
	l.write(before.String(), after.String()+ansi.ResetModeSynchronizedOutput)
	l.drawn = rows
}

// heightOf counts the lines of the terminal, because a window that got narrower wraps the rows
// that are already on it.
func heightOf(rows []shown, cols int) int {
	if len(rows) == 0 {
		return 0
	}
	return lipgloss.Height(ansi.Hardwrap(string(joined(rows, "\n")), cols, true))
}

func (l *live) rows(cols, height int) []shown {
	look := l.look()
	var rows []shown
	if l.part.text != "" {
		text := l.prefix(look, l.part) + strings.ReplaceAll(string(l.part.text), "\t", " ")
		rows = append(rows, look.cut(shown(text), cols-1))
	}
	rows = append(rows, look.rows(l.plan, l.now())...)
	return look.fewer(rows, max(height-2, 1))
}

// take gets the terminal for the live rows.
func (l *live) take() {
	l.showAt = l.now().Add(showDelay)
	l.showKeys = l.dev.hideKeys()
	l.frames.Reset(frameTime)
}

func (l *live) release() {
	l.frames.Stop()
	l.draw(false)
	l.showKeys()
}

func (l *live) Ask(ctx context.Context, question diagnostic.Text) (string, error) {
	unlessSuspended := func(do func()) func() {
		return func() {
			if l.suspended == 0 {
				do()
			}
		}
	}
	before := func() {
		unlessSuspended(l.release)()
		l.clean()
		_, _ = io.WriteString(l.dev.err, ansi.EraseScreenBelow)
	}
	return l.ask(ctx, question, before, unlessSuspended(l.take))
}

func (l *live) Suspend() {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.suspended++
	if l.suspended > 1 {
		return
	}
	if !l.asking {
		l.release()
	}
	l.fixKeys = l.dev.keepKeys()
	l.open = true
}

func (l *live) Resume() {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.suspended--
	if l.suspended > 0 {
		return
	}
	l.fixKeys()
	l.clean()
	if !l.asking {
		l.take()
	}
}

// repair leaves the second screen, a part of the screen that scrolls alone, the characters for
// drawing and the insert mode, and turns the wrap on. Terminals ignore what they do not know.
const repair = ansi.ResetModeAltScreen + ansi.SaveCursor + "\x1b[r" + ansi.RestoreCursor + "\x1b(B\x0f" +
	ansi.ResetModeInsertReplace + ansi.SetModeAutoWrap

// clean repairs the terminal, and puts the cursor in the first column. A full row of spaces goes
// to the next row only if the program left text on this one.
func (l *live) clean() {
	cols, _ := l.dev.size()
	_, _ = io.WriteString(l.dev.err, repair+ansi.ResetStyle+ansi.ShowCursor+strings.Repeat(" ", cols)+"\r"+ansi.EraseLineRight)
}

func (l *live) Repair() string {
	return ansi.ResetModeSynchronizedOutput + ansi.ResetStyle + ansi.ShowCursor
}

func (l *live) Close() {
	if !l.end() {
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	l.plan.end = l.now()
	l.addHeld()
	look := l.look()
	rows := look.summary(l.plan)
	for i, row := range rows {
		rows[i] = look.wrapped(row)
	}
	l.addSummary(rows)
	l.release()
}
