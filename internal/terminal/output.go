package terminal

import (
	"sync"

	"github.com/is-equal/dale/internal/diagnostic"
)

// Program says who writes an Output and when its lines appear.
type Program struct {
	Task string
	Name diagnostic.Text // the program, for the title of the output that appears after a failure
	Kind StepKind        // Hidden, Named, Check or Serving
	// Label goes in front of each line of a Serving program. A Named one has the name of the task.
	Label string
}

// Output turns the bytes of one program into whole lines without secrets.
type Output struct {
	screen  *common
	program Program

	mu      sync.Mutex
	streams [2]lines
	ready   []chunk // the lines of one Write, which go to the screen together
	kept    kept
	known   int // the count of the secrets before the lines of this call were masked
}

func newOutput(c *common, p Program) *Output {
	o := &Output{screen: c, program: p, kept: kept{onlyEnd: p.Kind == Named, known: c.secrets.count()}}
	for s := range o.streams {
		o.streams[s] = lines{secrets: c.secrets, emit: func(line shown) { o.line(Stream(s), line) }}
	}
	return o
}

func (o *Output) Write(s Stream, b []byte) {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.known = o.screen.secrets.count()
	st := &o.streams[s]
	st.write(b)
	if o.shown() {
		o.showReady(st.partial())
	}
}

// Cut is for a program that did not write its output to the end, and comes before Close. Only then the last line can stop
// inside a secret. After a normal end, the last letters are what the program wanted to say.
func (o *Output) Cut() {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.known = o.screen.secrets.count()
	for s := range o.streams {
		o.streams[s].cut()
	}
}

// Close writes the end of the output. After a failure it shows what was hidden.
func (o *Output) Close(failed bool) {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.known = o.screen.secrets.count()
	for s := range o.streams {
		o.streams[s].flush()
	}
	if o.shown() {
		o.showReady("")
	}
	if failed {
		o.screen.showFailure(o.program, &o.kept)
	}
	o.kept.close()
}

func (o *Output) shown() bool { return o.program.Kind == Named || o.program.Kind == Serving }

func (o *Output) label() string {
	if o.program.Label != "" {
		return o.program.Label
	}
	return o.program.Task
}

func (o *Output) line(s Stream, text shown) {
	line := chunk{stream: s, text: text, known: o.known}
	if o.program.Kind != Serving {
		o.kept.add(line)
	}
	if o.shown() {
		line.label = o.label()
		o.ready = append(o.ready, line)
	}
}

// showReady gives the screen the whole lines, and the one that is not complete.
func (o *Output) showReady(unended shown) {
	o.screen.mu.Lock()
	defer o.screen.mu.Unlock()
	if len(o.ready) > 0 {
		o.screen.writer.put(o.ready)
	}
	o.screen.writer.partial(chunk{stream: Stderr, label: o.label(), text: unended, known: o.known, again: func() shown {
		masked, _ := o.screen.secrets.maskOpen(string(unended))
		return o.screen.secrets.output(masked)
	}})
	clear(o.ready)
	o.ready = o.ready[:0]
}
