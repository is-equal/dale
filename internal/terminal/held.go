package terminal

import (
	"slices"
	"strconv"

	"github.com/is-equal/dale/internal/diagnostic"
)

// shownAgain is how many lines the end repeats of an output that is whole above it.
const shownAgain = 50

// part is an output or an error of a parallel task. It waits for Close, because the lines of the other
// tasks would hide it.
type part struct {
	lines   []chunk
	isError bool
	isCopy  bool // the whole output is already above
}

// titled gives the lines of a part. An error needs the name of its task if no output with a title is before it.
func (c *common) titled(task string, p part, isFirst bool) []chunk {
	if !p.isError || !isFirst {
		return p.lines
	}
	return append([]chunk{c.note(func() shown { return "From " + c.name(task) })}, p.lines...)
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
	c.held[task] = append(c.held[task], part{lines: []chunk{c.errorNote(text)}, isError: true})
}

func (c *common) Waiting(task string) int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return len(c.held[task])
}

func (c *common) Handling(task string, from int) {
	c.mu.Lock()
	defer c.mu.Unlock()
	var outputs []part
	isFirst := true
	for _, p := range c.held[task][from:] {
		if !p.isCopy {
			c.writer.put(append([]chunk{gapLine}, c.titled(task, p, isFirst)...))
			isFirst = false
		}
		if p.isError {
			continue
		}
		asCopy(p.lines)
		p.isCopy = true
		outputs = append(outputs, p)
	}
	c.held[task] = append(c.held[task][:from], outputs...)
}

func (c *common) Handled(task string, from, to int) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.held[task] = slices.Delete(c.held[task], from, to)
}

// addHeld shows the failures one after the other, in the order of the file.
func (c *common) addHeld() {
	for _, t := range c.plan.tasks {
		for i, p := range c.held[t.Name] {
			c.add(gapLine)
			c.add(c.titled(t.Name, p, i == 0)...)
		}
	}
}
