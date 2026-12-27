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
		asCopy(lines)
	}
	if k.total > shownAgain {
		title = append(title, c.note(always(onlyLastText)))
	}
	c.held[task] = append(c.held[task], part{lines: append(title, lines...), isCopy: isShown})
}

// asCopy changes the lines of a program, because a copy is a message of dale. The other lines already are.
func asCopy(lines []chunk) {
	for i := range lines {
		if lines[i].again == nil {
			lines[i].stream, lines[i].isCopy = Stderr, true
		}
	}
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
	parts := c.held[task][from:]
	for i, p := range parts {
		if p.isCopy {
			continue
		}
		c.writer.put(append([]chunk{gapLine}, p.lines...))
		asCopy(p.lines)
		parts[i].isCopy = true
	}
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
