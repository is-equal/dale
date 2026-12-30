package terminal

import (
	"context"
	"errors"
	"io"
	"os"
	"slices"
	"strings"
	"sync"
	"time"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/is-equal/dale/internal/diagnostic"
)

// maxQueue makes a fast program wait for the terminal, or for an answer, and not fill the memory.
const maxQueue = 64 * 1024

// chunk is one line, or a message of several. The label is the task whose name goes in front of each line. It can wait
// until dale knows more secrets than when its text was made, so only current gives the text to write.
type chunk struct {
	stream Stream
	label  string
	text   shown
	gap    bool // an empty line, only if the line before it has text
	isCopy bool // spaces go in front, because the line is already above
	known  int  // the count of the secrets that the text hides
	// again makes the text once more, because its words of dale stay. Without it, all of the text is from a program.
	again func() shown
}

// newChunk counts the secrets first, because another task can tell one while the text is made.
func (c *common) newChunk(s Stream, text func() shown) chunk {
	known := c.secrets.count()
	return chunk{stream: s, text: text(), known: known, again: text}
}

// current gives the text without the secrets that dale learned since it was made.
func (c *common) current(line chunk) shown {
	if line.known == c.secrets.count() {
		return line.text
	}
	if line.again != nil {
		return line.again()
	}
	return shown(c.secrets.maskOutside(string(line.text)))
}

var gapLine = chunk{stream: Stderr, gap: true}

// writer is what the two writers do in their own way. The caller of each method holds the lock.
type writer interface {
	// put writes whole lines in this order, and nothing enters between them.
	put(lines []chunk)
	// partial shows a line that is not complete yet. An empty text removes it.
	partial(line chunk)
	// flush writes the queue if the writer does it now.
	flush()
}

// common is what the two writers share.
type common struct {
	dev     device
	now     func() time.Time
	secrets *secrets
	writer  writer

	mu       sync.Mutex
	plan     plan
	held     map[string][]part // of each parallel task, until Close
	headed   map[string]Item   // the last item with a header, for each task that has one
	labels   []string          // in the order in which they appeared, for the color
	width    int               // of the longest label, as long as dale knows widthFor secrets
	widthFor int
	queue    []chunk
	queued   int
	open     bool // the last line has text
	problem  bool // the last line is of an error
	itemized bool // the line of an item appeared
	unended  bool // the last byte of a direct program in the error output is not the end of a line
	asking   bool
	question string // the one on the screen, while asking
	closed   bool
	answered *sync.Cond
	failed   error         // the first error of a write that stops the work
	lost     chan struct{} // closed when failed has one

	questions sync.Mutex // one question at a time
	stop      chan struct{}
	loops     sync.WaitGroup
}

func (c *common) init(dev device, now func() time.Time, w writer) {
	c.dev, c.now, c.writer = dev, now, w
	c.secrets = &secrets{}
	c.headed = map[string]Item{}
	c.held = map[string][]part{}
	c.answered = sync.NewCond(&c.mu)
	c.stop, c.lost = make(chan struct{}), make(chan struct{})
}

func (c *common) lookOf(cols int) look { return newLook(c.secrets, c.dev.ascii, c.dev.color, cols) }

func (c *common) repeat(ticker *time.Ticker, turn func()) {
	c.loops.Go(func() {
		defer ticker.Stop()
		for {
			select {
			case <-c.stop:
				return
			case <-ticker.C:
				turn()
			}
		}
	})
}

// end stops the loop. It tells if this is the first call.
func (c *common) end() bool {
	c.mu.Lock()
	first := !c.closed
	c.closed = true
	c.answered.Broadcast()
	c.mu.Unlock()
	if first {
		close(c.stop)
		c.loops.Wait()
	}
	return first
}

func (c *common) Start(tasks []string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.plan = newPlan(tasks, c.now())
}

// Hurry takes no lock, because a write that does not end holds it.
func (c *common) Hurry() { c.dev.hurry() }

func (c *common) Hide(values ...string) { c.secrets.add(values) }

func (c *common) HasSecret(text diagnostic.Text) bool { return c.secrets.has(text) }

func (c *common) Program(p Program) *Output {
	o := newOutput(c, p)
	if o.shown() {
		c.mu.Lock()
		defer c.mu.Unlock()
		c.register(o.label())
	}
	return o
}

func (c *common) PrintText(s Stream, task string, line diagnostic.Text) {
	printed := c.newChunk(s, func() shown { return c.secrets.line(line) })
	c.mu.Lock()
	defer c.mu.Unlock()
	c.putNamed(task, printed)
}

func (c *common) Help(line diagnostic.Text) {
	help := c.newChunk(Stdout, func() shown { return c.secrets.show(line) })
	c.mu.Lock()
	defer c.mu.Unlock()
	c.putNamed("", help)
}

func (c *common) NoFiles(task string, search diagnostic.Text) {
	c.mu.Lock()
	defer c.mu.Unlock()
	l := c.lookOf(0)
	c.itemized = true
	c.putNamed(task, c.note(func() shown { return l.mark(Running) + " " + paint(l.bold, l.secrets.show(search)) + ": no files" }))
}

// putNamed writes the text of a parallel task with its name in front. An empty task
// means one that does not run in parallel. The caller holds the lock.
func (c *common) putNamed(task string, text chunk) {
	text.label = task
	c.writer.put([]chunk{text})
}

// Raw writes the bytes of a program that owns the output. It gives nil if that output is a
// terminal, because then the program writes to the terminal itself.
func (c *common) Raw(s Stream, stops bool) func([]byte) error {
	if c.dev.isTerminal(s) {
		return nil
	}
	return func(b []byte) error {
		c.mu.Lock()
		defer c.mu.Unlock()
		if s == Stderr {
			c.unended = len(b) > 0 && b[len(b)-1] != '\n'
		}
		_, err := c.dev.stream(s).Write(b)
		if stops {
			c.keepFailure(err)
		}
		return err
	}
}

func (c *common) Note(text diagnostic.Text) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.add(c.note(func() shown { return c.secrets.show(text) }))
	c.writer.flush()
}

func (c *common) Error(text diagnostic.Text) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.addError(text)
}

func (c *common) addError(text diagnostic.Text) {
	if c.problem {
		c.add(gapLine)
	} else {
		c.separate()
	}
	c.add(c.errorNote(text))
	c.problem = true
	c.writer.flush()
}

func (c *common) errorNote(text diagnostic.Text) chunk {
	l := c.lookOf(0)
	return c.note(func() shown { return l.problem(l.short(c.secrets.show(text))) })
}

// note makes a message of dale. The colors are of dale, because the values in the text lost theirs. text runs again if a
// secret becomes known before the message goes out, so it gives the same words each time.
func (c *common) note(text func() shown) chunk {
	return c.newChunk(Stderr, func() shown {
		if c.dev.color {
			return text()
		}
		return shown(ansi.Strip(string(text())))
	})
}

// always is a text for note without a value from outside.
func always(text shown) func() shown { return func() shown { return text } }

func (c *common) add(lines ...chunk) {
	for _, l := range lines {
		if l.gap && !c.open {
			continue
		}
		c.queue = append(c.queue, l)
		c.queued += len(l.text) + 1
		c.open = l.text != "" && !strings.HasSuffix(string(l.text), "\n")
		c.problem = false
	}
}

// waitAnswer keeps a program from filling the queue while a question is on the screen.
func (c *common) waitAnswer() {
	for c.asking && !c.closed && c.queued > maxQueue {
		c.answered.Wait()
	}
}

// write empties the queue into the two streams. before and after go to the error output.
func (c *common) write(before, after string) {
	names := c.lookOf(0)
	var text strings.Builder
	stream := Stderr
	send := func() {
		if text.Len() > 0 {
			_, err := io.WriteString(c.dev.stream(stream), text.String())
			if stream == Stdout {
				c.keepFailure(err)
			}
			text.Reset()
		}
	}
	turnTo := func(next Stream) {
		if next != stream {
			send()
			stream = next
		}
	}
	text.WriteString(before)
	prefix := ""
	for i, line := range c.queue {
		turnTo(line.stream)
		if i == 0 || line.label != c.queue[i-1].label || line.stream != c.queue[i-1].stream {
			prefix = c.prefix(names, line)
		}
		for row := range strings.SplitSeq(string(c.current(line)), "\n") {
			if !c.dev.gitHub || !isGitHubCommand(row) {
				text.WriteString(prefix)
			}
			if line.isCopy {
				text.WriteString("  ")
				if c.dev.gitHub {
					row = withoutCommands(row)
				}
			}
			text.WriteString(string(c.onDevice(line.stream, shown(row))) + "\n")
		}
	}
	turnTo(Stderr)
	text.WriteString(after)
	send()
	clear(c.queue) // the texts can go away, and the next lines use the same room
	c.queue, c.queued = c.queue[:0], 0
}

func (c *common) onDevice(s Stream, line shown) shown {
	if c.dev.isTerminal(s) {
		return lastWritten(line)
	}
	return line
}

// keepFailure leaves out a write that dale gave up after a signal, because the call already ends.
func (c *common) keepFailure(err error) {
	if err == nil || c.failed != nil || errors.Is(err, os.ErrDeadlineExceeded) {
		return
	}
	if isReaderGone(err) {
		err = ErrReaderGone
	}
	c.failed = err
	close(c.lost)
}

func (c *common) OutputLost() <-chan struct{} { return c.lost }

func (c *common) ReaderGone() bool {
	if !c.dev.readerGone() {
		return false
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.keepFailure(ErrReaderGone)
	return true
}

func (c *common) OutputError() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.failed
}

func (c *common) register(label string) int {
	if i := slices.Index(c.labels, label); i >= 0 {
		return i
	}
	c.labels = append(c.labels, label)
	c.width = max(c.width, widthOf(c.name(label)))
	return len(c.labels) - 1
}

// name is how the screen writes a task that a program or a line belongs to.
func (c *common) name(task string) shown {
	if i := c.plan.find(task); i >= 0 {
		return c.lookOf(0).name(c.plan.tasks[i])
	}
	return c.secrets.show(diagnostic.Outside(task))
}

func (c *common) prefix(names look, line chunk) string {
	if line.label == "" {
		return ""
	}
	i := c.register(line.label)
	if known := c.secrets.count(); known != c.widthFor { // the new one can hide a part of a label
		c.width, c.widthFor = 0, known
		for _, label := range c.labels {
			c.width = max(c.width, widthOf(c.name(label)))
		}
	}
	text := lipgloss.PlaceHorizontal(c.width, lipgloss.Left, string(c.name(line.label))) + " | "
	if line.stream == Stdout && !c.dev.outTerminal {
		return text
	}
	return names.labelStyle(i).Render(text)
}

// showFailure writes the output of a program that failed, near its error.
func (c *common) showFailure(p Program, k *kept) {
	if k.empty() || p.Kind == Serving {
		return
	}
	// The lock stays for all the parts, so that no other line comes between them. A question ends
	// first, because the lines that wait for it fill the memory.
	c.mu.Lock()
	defer c.mu.Unlock()
	title := []chunk{c.note(func() shown { return "Output of " + c.secrets.show(p.Name) + ", from " + c.name(p.Task) })}
	for c.asking && !c.closed {
		c.answered.Wait()
	}
	if p.Kind == Named || c.plan.isParallel(p.Task) {
		isShown := p.Kind == Named || k.total > shownAgain
		c.holdOutput(p.Task, title, k, isShown)
		if p.Kind == Named || !isShown {
			return
		}
	}
	title = append([]chunk{gapLine}, title...)
	if !c.plan.many() {
		title = nil
	}
	k.each(func(lines []chunk) {
		c.writer.put(append(title, lines...))
		title = nil
	})
}

func (c *common) CanAsk() bool { return c.dev.asks }

// ask holds the lines of the programs until the person answers. before and after run under the
// lock.
func (c *common) ask(ctx context.Context, question diagnostic.Text, before, after func()) (string, error) {
	if !c.CanAsk() {
		return "", ErrNoTerminal
	}
	c.questions.Lock()
	defer c.questions.Unlock()
	if ctx.Err() != nil { // the call ended while another question was on the screen
		return "", ctx.Err()
	}

	c.mu.Lock()
	before()
	c.asking = true
	// A key from before the question would answer it.
	c.dev.dropKeys()
	// Each value is cut, and not the line, because the words after a value also say what the person approves.
	c.question = string(c.secrets.showWith(question, c.lookOf(0).short))
	c.writeQuestion()
	c.mu.Unlock()

	answer, err := readLine(ctx, c.dev.in)

	c.mu.Lock()
	defer c.mu.Unlock()
	// The Enter of the person ended the line, so this is an empty line. After an error it is the
	// end of the line of the question.
	_, _ = io.WriteString(c.dev.err, "\n")
	c.asking = false
	c.open = err != nil || len(c.queue) > 0
	after()
	c.answered.Broadcast()
	return answer, err
}

// writeQuestion goes on after a Ctrl-Z too, because the shell wrote over the question.
func (c *common) writeQuestion() { _, _ = io.WriteString(c.dev.err, c.question) }

// readLine takes one byte at a time, because the rest of the input is for the next program.
func readLine(ctx context.Context, in io.Reader) (string, error) {
	type result struct {
		text string
		err  error
	}
	read := make(chan result, 1)
	go func() {
		var line []byte
		b := make([]byte, 1)
		for {
			n, err := in.Read(b)
			if err != nil {
				read <- result{err: err}
				return
			}
			if n > 0 && b[0] == '\n' {
				read <- result{text: strings.TrimSuffix(string(line), "\r")}
				return
			}
			line = append(line, b[:n]...)
		}
	}()
	select {
	case <-ctx.Done():
		return "", ctx.Err()
	case r := <-read:
		return r.text, r.err
	}
}
