package screen

import "github.com/is-equal/dale/internal/sched"

// changes gives the lines that every writer says when a task changes. The caller holds the lock.
func (c *common) changes(before, t Task) []chunk {
	var lines []chunk
	if t.Low.Kind == sched.LowMemory && before.State == Waiting && t.State == Running {
		lines = append(lines, c.notes(lowMemoryText(t))...)
	}
	if t.Step.Ready && !before.Step.Ready {
		lines = append(lines, c.notes("Ready after "+elapsed(c.now().Sub(t.Step.Start)))...)
	}
	return lines
}

// header gives the lines before the output of a program: one for the task and one for each item.
// A task alone in the call has no line of its own.
func (c *common) header(l look, t Task) []chunk {
	var lines []chunk
	last, seen := c.headed[t.Name]
	c.headed[t.Name] = t.Item
	if !seen && c.plan.many() {
		lines = append(lines, c.notes(l.header(t.Name, counted(c.plan.begun, len(c.plan.tasks))))...)
	}
	if t.Item.Total > 0 && last != t.Item {
		c.itemized = true
		lines = append(lines, c.notes(l.header(quoted(t.Item.Text), counted(t.Item.Number, t.Item.Total)))...)
	}
	return lines
}

// separate leaves an empty line before the end of a call. A task alone and without items ends right
// below the output of its programs.
func (c *common) separate() {
	if len(c.plan.tasks) == 1 && !c.itemized {
		return
	}
	c.add(gapLine)
}

func (c *common) addSummary(rows []string) {
	if len(rows) == 0 {
		return
	}
	c.separate()
	for _, row := range rows {
		c.add(c.notes(row)...)
	}
}
