package terminal

import (
	"context"
	"io"
	"strings"
	"time"

	"github.com/is-equal/dale/internal/diagnostic"
)

// pulseTime is how often the plain text says that a silent task still runs or waits.
const pulseTime = 30 * time.Second

// plain only adds lines. It writes no code of its own, only a return with --plain on a terminal.
type plain struct {
	common
	spoke map[string]time.Time // when each task last said something about itself
	fixes []func()
}

func newPlain(dev device, now func() time.Time) *plain {
	p := &plain{spoke: map[string]time.Time{}}
	p.init(dev, now, p)
	return p
}

func (p *plain) look() look { return newLook(p.secrets, p.dev.ascii, false, 0) }

// flush writes the queue now, or after the answer of a question.
func (p *plain) flush() {
	if !p.asking && len(p.queue) > 0 {
		p.write("", "")
	}
}

// Flush has no work, because put already wrote the lines.
func (p *plain) Flush() {}

func (p *plain) put(lines []chunk) {
	p.waitAnswer()
	p.add(lines...)
	p.flush()
}

func (p *plain) partial(chunk) {}

func (p *plain) Update(t Task) {
	p.mu.Lock()
	defer p.mu.Unlock()
	before := p.plan.update(t)
	p.addChanges(before, t)
	failsNow := t.failed() && !before.failed()
	if failsNow && t.OthersContinue {
		p.add(p.note(func() shown { return p.look().name(t) + " failed, the other tasks continue" }))
	}
	if startsWait(before, t) {
		p.sayWait(t, p.now())
	}
	if before.State != t.State || before.Step.Kind != t.Step.Kind || before.Item != t.Item {
		p.spoke[t.Name] = p.now()
	}
	// A failure is no output, so it brings no header to a task that showed nothing. The on exit can still bring one.
	if _, seen := p.headed[t.Name]; t.State == Running && (seen || !failsNow) {
		p.addHeader(p.look(), t)
	}
	p.flush()
}

// startsWait ignores the new numbers and reasons of a wait that goes on, because two of them can take turns all the time.
func startsWait(before, t Task) bool {
	return t.State == Waiting && t.Wait.active() && !t.Wait.Since.Equal(before.Wait.Since)
}

func (p *plain) say(t Task, text func() shown) {
	p.spoke[t.Name] = p.now()
	p.add(p.note(text))
}

func (p *plain) sayWait(t Task, now time.Time) {
	l, many := p.look(), p.plan.many()
	p.say(t, func() shown { return l.waitText(t, now, many) })
}

// turn says what still waits, or runs with no output, for 30 s. A person who thinks about a question gets no such line,
// because all of them would come together after the answer.
func (p *plain) turn() {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.asking {
		return
	}
	now := p.now()
	for _, t := range p.plan.tasks {
		if now.Sub(p.spoke[t.Name]) < pulseTime {
			continue
		}
		if t.State == Waiting && t.Wait.active() {
			p.sayWait(t, now)
		}
		if t.State == Running && (t.Step.Kind == Hidden || t.Step.Kind == Check) {
			p.say(t, func() shown { return p.look().pulse(t, now) })
		}
	}
	p.flush()
}

func (p *plain) Ask(ctx context.Context, question diagnostic.Text) (string, error) {
	before := func() {
		p.add(gapLine)
		p.flush()
	}
	return p.ask(ctx, question, before, p.flush)
}

func (p *plain) Suspend() {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.open = true
	p.fixes = append(p.fixes, p.dev.keepKeys())
}

func (p *plain) Resume() {
	p.mu.Lock()
	defer p.mu.Unlock()
	last := len(p.fixes) - 1
	p.fixes[last]()
	switch {
	case p.unended:
		p.unended = false
		_, _ = io.WriteString(p.dev.err, "\n")
	case p.dev.padsRow:
		// The program wrote to the terminal itself. A full row of spaces goes to the next row only
		// if the program left text on this one.
		cols, _ := p.dev.size()
		_, _ = io.WriteString(p.dev.err, strings.Repeat(" ", cols)+"\r")
	}
	p.fixes = p.fixes[:last]
	if p.asking {
		p.writeQuestion()
	}
}

func (p *plain) Repair() string { return "" }

func (p *plain) Close() {
	if !p.end() {
		return
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	p.plan.end = p.now()
	p.addHeld()
	p.addSummary(p.look().plainSummary(p.plan))
	p.flush()
}
