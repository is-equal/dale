package terminal

import (
	"fmt"
	"slices"
	"time"
)

// rows gives the live line, and below it one row for each task that waits before its start.
func (l look) rows(p plan, now time.Time) []shown {
	var rows []shown
	if p.count(Running) > 0 {
		rows = append(rows, l.line(p, now))
	}
	for _, t := range p.tasks {
		if t.State != Waiting || !t.Wait.active() {
			continue
		}
		start := shown("  ")
		if len(rows) == 0 {
			start = l.spinner(now.Sub(p.start)) + " "
		}
		rows = append(rows, l.cut(start+l.waitText(t, now, p.many()), l.cols-1))
	}
	return rows
}

// fewer keeps the rows below the height of the terminal, because a row that scrolled away cannot
// be erased.
func (l look) fewer(rows []shown, most int) []shown {
	if len(rows) <= most {
		return rows
	}
	if most == 1 {
		return rows[:1]
	}
	return append(slices.Clone(rows[:most-1]), l.cut(shown(fmt.Sprintf("  and %d more", len(rows)-most+1)), l.cols-1))
}

// line shows all the tasks that run in one row. A task that failed and still runs its on exit
// counts as failed.
func (l look) line(p plan, now time.Time) shown {
	var failed []shown
	var active []Task
	var start time.Time
	for _, t := range p.tasks {
		if t.State == Running && (start.IsZero() || t.Start.Before(start)) {
			start = t.Start
		}
		if t.failed() {
			failed = append(failed, l.name(t))
			continue
		}
		if t.State == Running {
			active = append(active, t)
		}
	}
	first := l.failedText(failed) + l.spinner(now.Sub(p.start)) + " "
	clock := elapsed(now.Sub(start))
	if len(active) == 1 && active[0].Step.Kind == Serving {
		return l.serving(first, active[0], clock)
	}
	return l.fit(first, active, l.meters(p, active, now, clock))
}

func (l look) serving(first shown, t Task, clock shown) shown {
	name := first + paint(l.bold, l.name(t)) + "  "
	text := name + shown(l.dim.Render(fmt.Sprintf("%d running, Ctrl-C stops them", t.Step.Programs)))
	if !l.fits(text, clock) {
		text = name + paint(l.dim, "Ctrl-C stops")
	}
	return l.row(text, clock)
}

func (l look) failedText(names []shown) shown {
	switch len(names) {
	case 0:
		return ""
	case 1:
		return l.mark(Failed) + paint(l.bad, " "+names[0]+" failed") + "   "
	}
	return l.mark(Failed) + shown(l.bad.Render(fmt.Sprintf(" %d failed", len(names)))) + "   "
}

func checkTime(s Step, now time.Time) shown {
	return elapsed(now.Sub(s.Start)) + " of " + limitText(s.Limit)
}

// meters gives the right part of the line, from the widest to the narrowest: the bar goes away
// first, and then the counter. The items and the limit appear only when one task runs, because
// with more they would look like the numbers of all.
func (l look) meters(p plan, active []Task, now time.Time, clock shown) []shown {
	if len(active) == 1 && active[0].Step.Kind == Check {
		step := active[0].Step
		clock = checkTime(step, now)
		return []shown{join(l.bar(now.Sub(step.Start).Seconds(), step.Limit.Seconds()), clock), clock}
	}
	if len(active) == 1 && active[0].Item.Total > 0 {
		item := active[0].Item
		return l.countMeters(counted(item.Number, item.Total), item.Number-1, item.Total, clock)
	}
	if !p.many() {
		return []shown{clock}
	}
	ended := p.count(Done, Failed)
	return l.countMeters(counted(ended, len(p.tasks))+" done", ended, len(p.tasks), clock)
}

func (l look) countMeters(counter shown, ended, total int, clock shown) []shown {
	return []shown{join(counter, l.bar(float64(ended), float64(total)), clock), join(counter, clock), clock}
}

// fit uses the widest right part that leaves room for all the names. If none does, names go away.
func (l look) fit(first shown, active []Task, meters []shown) shown {
	all := first + l.activeText(active, len(active))
	for _, right := range meters {
		if l.fits(all, right) {
			return l.row(all, right)
		}
	}
	clock := meters[len(meters)-1]
	for some := len(active) - 1; some > 0; some-- {
		if left := first + l.activeText(active, some); l.fits(left, clock) {
			return l.row(left, clock)
		}
	}
	return l.row(first+l.activeText(active, min(len(active), 1)), clock)
}

// activeText has the names of the first tasks, and how many more there are.
func (l look) activeText(active []Task, first int) shown {
	if len(active) == 0 {
		return "on exit"
	}
	var names []shown
	for _, t := range active[:first] {
		names = append(names, l.name(t))
	}
	text := paint(l.bold, joined(names, ", "))
	if first < len(active) {
		return text + shown(fmt.Sprintf(" +%d", len(active)-first))
	}
	if len(active) == 1 && active[0].Item.Total > 0 {
		return text + "  " + l.secrets.showValue(active[0].Item.Text)
	}
	return text
}
