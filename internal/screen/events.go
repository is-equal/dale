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
// A task that has items and is alone in the call needs only the items.
func (c *common) header(l look, t Task) []chunk {
	var lines []chunk
	last, seen := c.headed[t.Name]
	c.headed[t.Name] = t.Item
	if !seen && c.plan.many() {
		lines = append(lines, c.notes(l.header(t.Name, counted(c.plan.begun, len(c.plan.tasks))))...)
	}
	if !seen && !c.plan.many() && t.Item.Total == 0 {
		lines = append(lines, c.notes(l.header(t.Name, ""))...)
	}
	if t.Item.Total > 0 && last != t.Item {
		lines = append(lines, c.notes(l.header(quoted(t.Item.Text), counted(t.Item.Number, t.Item.Total)))...)
	}
	return lines
}

func (c *common) addSummary(rows []string) {
	if len(rows) == 0 {
		return
	}
	c.add(gapLine)
	for _, row := range rows {
		c.add(c.notes(row)...)
	}
}
