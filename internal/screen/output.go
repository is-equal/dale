package screen

import "sync"

// maxKept limits the output that dale keeps to show after a failure.
const maxKept = 1 << 20

// Program says who writes an Output and when its lines appear.
type Program struct {
	Task string
	Name string   // the program, for the title of the output that appears after a failure
	Kind StepKind // Hidden, Named, Check or Serving
	// Label goes in front of each line of a Serving program. A Named one has the name of the task.
	Label string
}

// Output turns the bytes of one program into whole lines without secrets.
type Output struct {
	screen  *common
	program Program

	mu      sync.Mutex
	streams [2]stream
	kept    kept
}

type stream struct {
	masker masker
	lines  lines
}

func newOutput(c *common, p Program) *Output {
	o := &Output{screen: c, program: p}
	for s := range o.streams {
		o.streams[s] = stream{
			masker: masker{secrets: c.secrets},
			lines:  lines{emit: func(line string) { o.line(Stream(s), line) }},
		}
	}
	return o
}

func (o *Output) Write(s Stream, b []byte) {
	o.mu.Lock()
	defer o.mu.Unlock()
	st := &o.streams[s]
	st.lines.write(st.masker.write(b))
	if o.shown() {
		o.screen.writer.partial(o.label(), st.lines.partial())
	}
}

// Close writes the end of the output. After a failure it shows what was hidden, and repeats what
// was between the lines of the other tasks.
func (o *Output) Close(failed bool) {
	o.mu.Lock()
	defer o.mu.Unlock()
	for s := range o.streams {
		st := &o.streams[s]
		st.lines.write(st.masker.flush())
		st.lines.flush()
	}
	if o.shown() {
		o.screen.writer.partial(o.label(), "")
	}
	if failed {
		o.screen.showFailure(o.program, o.kept)
	}
}

func (o *Output) shown() bool { return o.program.Kind == Named || o.program.Kind == Serving }

func (o *Output) label() string {
	if o.program.Label != "" {
		return o.program.Label
	}
	return o.program.Task
}

func (o *Output) line(s Stream, text string) {
	line := chunk{stream: s, text: text}
	if o.program.Kind != Serving {
		o.kept.add(line)
	}
	if !o.shown() {
		return
	}
	line.label = o.label()
	task := o.program.Task
	if o.program.Kind == Serving {
		task = ""
	}
	o.screen.writer.put(task, []chunk{line})
}

// kept is the last part of an output.
type kept struct {
	lines []chunk
	size  int
	cut   bool
}

func (k *kept) add(c chunk) {
	k.lines = append(k.lines, c)
	k.size += len(c.text) + 1
	for k.size > maxKept && len(k.lines) > 1 {
		k.size -= len(k.lines[0].text) + 1
		k.lines, k.cut = k.lines[1:], true
	}
}
