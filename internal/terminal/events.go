package terminal

import (
	"strconv"
	"time"

	"github.com/is-equal/dale/internal/engine/schedule"
)

// addChanges writes what every writer says when a task changes. The caller holds the lock.
func (c *common) addChanges(before, t Task) {
	if t.Low.Kind == schedule.LowMemory && before.State == Waiting && t.State == Running {
		c.add(c.note(func() shown { return c.lookOf(0).lowMemoryText(t) }))
	}
	if before.State == Running && t.State == Waiting {
		delete(c.headed, t.Name) // it goes on below the output of other tasks
	}
	if t.Step.FailedTries > 0 && before.Step.FailedTries == 0 {
		now := c.now()
		c.putNamed(t.label(), c.note(func() shown { return c.lookOf(0).readyText(t.Step, now) }))
	}
}

func (l look) readyText(s Step, now time.Time) shown {
	tries := shown("1 try")
	if s.FailedTries > 1 {
		tries = shown(strconv.Itoa(s.FailedTries)) + " tries"
	}
	return "Ready after " + elapsed(now.Sub(s.Start)) + ", " + tries + " failed before: " + l.failure(s.LastTry)
}

// addHeader writes the lines before the first output: one for the task and one for each item.
// A task alone in the call has no line of its own. The one of a parallel task does not wait for its
// group, because it says that the task began. The caller holds the lock.
func (c *common) addHeader(l look, t Task) {
	last, seen := c.headed[t.Name]
	c.headed[t.Name] = t.Item
	if !seen && c.plan.many() {
		place := counted(len(c.plan.begun), len(c.plan.tasks))
		c.add(c.note(func() shown { return l.header(l.name(t), place) }))
	}
	if t.Item.Total > 0 && last != t.Item {
		c.itemized = true
		c.putNamed(t.label(), c.note(func() shown { return l.header(l.secrets.show(t.Item.Text), counted(t.Item.Number, t.Item.Total)) }))
	}
}

// separate leaves an empty line before the end of a call. A task alone and without items ends right
// below the output of its programs.
func (c *common) separate() {
	if len(c.plan.tasks) == 1 && !c.itemized {
		return
	}
	c.add(gapLine)
}

func (c *common) addSummary(rows []shown) {
	if len(rows) == 0 {
		return
	}
	c.separate()
	for _, row := range rows {
		c.add(c.note(always(row)))
	}
}
