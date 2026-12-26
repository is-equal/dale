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
	spoke  map[string]time.Time // when each task last said something about itself
	groups *groups              // nil outside GitHub Actions
	fixes  []func()
}

func newPlain(dev device, now func() time.Time, gitHub bool) *plain {
	p := &plain{spoke: map[string]time.Time{}}
	if gitHub {
		p.groups = &groups{held: map[string]*kept{}}
	}
	p.init(dev, now, p)
	p.grouped = gitHub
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

func (p *plain) put(task string, lines []chunk) {
	if p.groups != nil && p.plan.many() && p.plan.find(task) >= 0 {
		// Without a temporary file, the output comes now in many groups, because no line can be missing.
		for _, output := range p.groups.hold(task, lines) {
			p.addFolded(task, output)
			output.close()
		}
		p.flush()
		return
	}
	p.waitAnswer()
	p.add(lines...)
	p.flush()
}

func (p *plain) partial(string, shown) {}

func (p *plain) Update(t Task) {
	p.mu.Lock()
	defer p.mu.Unlock()
	before := p.plan.update(t)
	p.addChanges(before, t)
	if t.failed() && !before.failed() && t.OthersContinue {
		p.add(p.notes(p.look().name(t) + " failed, the other tasks continue")...)
	}
	if startsWait(before, t) {
		p.say(t, p.look().waitText(t, p.now(), p.plan.many()))
	}
	if before.State != t.State || before.Step.Kind != t.Step.Kind || before.Item != t.Item {
		p.spoke[t.Name] = p.now()
	}
	if p.groups != nil && (t.failed() || t.State > Running) {
		p.endGroup(t)
	}
	// After endGroup, so that the line of an item stays with the output that follows it.
	if t.State == Running {
		p.addHeader(p.look(), t)
	}
	p.flush()
}

// endGroup shows what a task wrote. The output of a parallel task that failed waits for Close, and a
// long one is also in a group here, so that the end has only its last lines.
func (p *plain) endGroup(t Task) {
	output := p.groups.take(t.Name)
	if output == nil {
		return
	}
	defer output.close()
	title := p.notes("Output of " + p.look().name(t))
	if !t.failed() {
		p.addFolded(t.Name, output)
		return
	}
	if !t.Parallel {
		p.add(gapLine)
		p.add(title...)
		p.addWhole(output)
		return
	}
	if output.total > shownAgain {
		p.addFolded(t.Name, output)
		title = append(title, p.notes(onlyLastText)...)
	}
	p.held[t.Name] = append(p.held[t.Name], part{lines: append(title, output.last(shownAgain)...)})
}

// startsWait ignores the new numbers of a wait that goes on.
func startsWait(before, t Task) bool {
	if t.State != Waiting || !t.Wait.active() {
		return false
	}
	return !before.Wait.active() || before.Wait.Lock != t.Wait.Lock || before.Wait.Reason.Kind != t.Wait.Reason.Kind
}

func (p *plain) say(t Task, text shown) {
	p.spoke[t.Name] = p.now()
	p.add(p.notes(text)...)
}

// turn says what still waits, or runs with no output, for 30 s.
func (p *plain) turn() {
	p.mu.Lock()
	defer p.mu.Unlock()
	now := p.now()
	for _, t := range p.plan.tasks {
		if now.Sub(p.spoke[t.Name]) < pulseTime {
			continue
		}
		if t.State == Waiting && t.Wait.active() {
			p.say(t, p.look().waitText(t, now, p.plan.many()))
		}
		if t.State == Running && p.silent(t.Step.Kind) {
			p.say(t, p.look().pulse(t, now))
		}
	}
	p.flush()
}

func (p *plain) silent(k StepKind) bool {
	return k == Hidden || k == Check || k == Named && p.groups != nil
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
}

func (p *plain) Repair() string { return "" }

func (p *plain) Close() {
	if !p.end() {
		return
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	p.plan.end = p.now()
	if p.groups != nil {
		for _, t := range p.plan.tasks {
			p.endGroup(t)
		}
	}
	p.addHeld()
	p.addSummary(p.look().plainSummary(p.plan))
	p.flush()
}
