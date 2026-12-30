// Package terminal is the only place that writes to the terminal.
package terminal

import (
	"context"
	"errors"
	"os"
	"time"

	"github.com/is-equal/dale/internal/diagnostic"
)

type Stream int

const (
	Stdout Stream = iota
	Stderr
)

// ErrNoTerminal is the answer of Ask when no person can see the question and type.
var ErrNoTerminal = errors.New("there is no terminal to ask")

// ErrReaderGone is the OutputError of a pipe whose reader ended, as in dale build | head. It is not shown as an
// error, but nobody sees the rest of the output.
var ErrReaderGone = errors.New("nobody reads the output any more")

// Screen shows a run. The output of the programs keeps its own stream, and everything that dale
// says goes to the error output. Every method can be called from any goroutine.
//
// The screen hides the secrets only in what is from outside dale. A diagnostic.Text says which of its parts are.
type Screen interface {
	// Start gives the names of all the tasks of the plan. Each name is unique in it.
	Start(tasks []string)
	// Update gives the newest state of one task. The screen writes every line about it.
	Update(task Task)
	// Program receives the bytes of a program that does not own the terminal.
	Program(p Program) *Output
	// PrintText writes one line of a task. An empty task puts no name in front.
	PrintText(s Stream, task string, line diagnostic.Text)
	// Help writes one line of a help to the standard output. A text of the file keeps no color and no code there, unlike
	// in PrintText, because a person reads the help of a stranger before the first run.
	Help(line diagnostic.Text)
	// Version writes the version, beside the logo if a person sees it. A script gets only the text.
	Version(text string)
	// NoFiles says that a for of this task has no item, because its search found nothing.
	NoFiles(task string, search diagnostic.Text)
	// Note writes a message of dale, of one or more lines.
	Note(text diagnostic.Text)
	// Error writes the text of an error, with an empty line before it.
	Error(text diagnostic.Text)
	// TaskError is an Error about one task. The one of a parallel task comes at Close, with the end of
	// the output of its programs that failed.
	TaskError(task string, text diagnostic.Text)
	// Waiting counts the outputs and the errors of a parallel task that wait for Close. Take it before a step, to tell
	// Handling and Handled where the failure of that step begins, and after Handling, to know where it ends.
	Waiting(task string) int
	// Handling shows now what waits of a failure, because the file says next what to do with it. A copy of each output
	// stays for the end, beside the error, if the task does not go on.
	Handling(task string, from int)
	// Handled says that no error at the end needs that failure, so the end does not show it.
	Handled(task string, from, to int)
	// CanAsk tells whether a person can see a question and type. If not, Ask gives ErrNoTerminal.
	CanAsk() bool
	// Ask waits for the answer of the person. The lines of the programs wait too.
	Ask(ctx context.Context, question diagnostic.Text) (string, error)
	// Hide makes each secret appear as *** from now on. A secret that it already knows costs almost nothing.
	Hide(secrets ...string)
	// HasSecret tells whether the screen hides a part of this text, as far as it knows now.
	HasSecret(text diagnostic.Text) bool
	// Raw writes the bytes of a program to an output as they are. It is nil if that is a
	// terminal, which the program must have itself. stops tells that a write that fails also closes
	// OutputLost.
	Raw(s Stream, stops bool) func([]byte) error
	// Flush writes the lines that wait for the standard output, so that OutputLost has the answer about them. The lines
	// for a terminal, for the end of a question or for the group of a task still wait.
	Flush()
	// OutputLost closes when a write to the standard output fails, or one of Raw that stops the work.
	OutputLost() <-chan struct{}
	// ReaderGone looks whether the standard output is a pipe whose reader ended, because a program that writes there
	// itself sees it before dale. If so, OutputLost closes. It is always false on Windows, which cannot tell it.
	ReaderGone() bool
	// OutputError is the error that closed OutputLost, or nil. It is complete only after Close.
	OutputError() error
	// Hurry says that dale is ending, so an output that nobody reads does not hold it any more.
	Hurry()
	// Repair gives the codes that show the cursor again. It takes no lock, because the work of a dale that hangs can hold
	// it. The caller writes them itself, and dale ends after it.
	Repair() string
	// Suspend gives the terminal to a program, or to the shell after Ctrl-Z.
	Suspend()
	// Resume takes the terminal back and repairs what the program left.
	Resume()
	// Close writes the final list and puts the terminal back as it was.
	Close()
}

type Options struct {
	In, Out, Err *os.File
	Env          []string
	Plain        bool // --plain
	Now          func() time.Time
}

const (
	frameTime = 50 * time.Millisecond
	// pulseCheck is how often the plain text looks for a line that is due.
	pulseCheck = time.Second
)

// Open chooses the writer: a terminal with a live line, or plain text.
func Open(o Options) Screen {
	dev, chosen := detect(o)
	if chosen == liveKind {
		l := newLive(dev, o.Now)
		l.repeat(l.frames, l.turn)
		return l
	}
	p := newPlain(dev, o.Now)
	p.repeat(time.NewTicker(pulseCheck), p.turn)
	return p
}
