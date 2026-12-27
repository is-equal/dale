package terminal

import (
	"strconv"

	"github.com/is-equal/dale/internal/diagnostic"
)

// shownAgain is how many lines the end repeats of an output that is whole above it.
const shownAgain = 50

// part is an output or an error of a parallel task. It waits for Close, because the lines of the other
// tasks would hide it.
type part struct {
	lines  []chunk
	isCopy bool // the whole output is already above
}

// holdOutput keeps the end of an output. The caller holds the lock.
func (c *common) holdOutput(task string, title []chunk, k *kept, isShown bool) {
	lines := k.last(shownAgain)
	if isShown {
		// A copy is a message of dale, and not the output of a program.
		for i := range lines {
			lines[i].stream, lines[i].isCopy = Stderr, true
		}
	}
	if k.total > shownAgain {
		title = append(title, c.note(always(onlyLastText)))
	}
	c.held[task] = append(c.held[task], part{lines: append(title, lines...), isCopy: isShown})
}

var onlyLastText = "(the last " + shown(strconv.Itoa(shownAgain)) + " lines, because the whole output is above)"

func (c *common) TaskError(task string, text diagnostic.Text) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if !c.plan.isParallel(task) {
		c.addError(text)
		return
	}
	var lines []chunk
	if len(c.held[task]) == 0 {
		lines = append(lines, c.note(func() shown { return "From " + c.name(task) }))
	}
	c.held[task] = append(c.held[task], part{lines: append(lines, c.errorNote(text))})
}

func (c *common) Waiting(task string) int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return len(c.held[task])
}

func (c *common) Handling(task string, from int) {
	c.mu.Lock()
	defer c.mu.Unlock()
	copies := c.held[task][:from:from]
	for _, p := range c.held[task][from:] {
		if p.isCopy {
			copies = append(copies, p)
			continue
		}
		c.writer.put(append([]chunk{gapLine}, p.lines...))
	}
	c.held[task] = copies
}

func (c *common) Handled(task string, from int) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.held[task] = c.held[task][:from]
}

// addHeld shows the failures one after the other, in the order of the file.
func (c *common) addHeld() {
	for _, t := range c.plan.tasks {
		for _, p := range c.held[t.Name] {
			c.add(gapLine)
			c.add(p.lines...)
		}
	}
}
