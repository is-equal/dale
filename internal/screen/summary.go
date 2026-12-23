package screen

import (
	"strings"
	"time"

	"github.com/charmbracelet/x/ansi"
)

// result is one line of the final list, in columns.
type result struct {
	task               Task
	title, state, tail string
}

// A task that failed alone has no result, because the error already says it.
func results(p plan) []result {
	if len(p.tasks) == 1 && p.tasks[0].State == Failed {
		return nil
	}
	var list []result
	title, state := 0, 0
	for _, t := range p.tasks {
		r := result{task: t, title: t.title(), state: t.State.String(), tail: tailText(t, p.end)}
		title, state = max(title, ansi.StringWidth(r.title)), max(state, len(r.state))
		list = append(list, r)
	}
	for i := range list {
		list[i].title, list[i].state = pad(list[i].title, title), pad(list[i].state, state)
	}
	return list
}

// tailText is the time and the wait of a task that ran, or the cause of one that did not.
func tailText(t Task, end time.Time) string {
	if t.State == Skipped || t.State == Waiting {
		return t.Cause
	}
	var parts []string
	// A task that only asks for other tasks takes 0.0s, which says nothing.
	if text := took(spent(t, end)); text != "0.0s" || t.State != Done {
		parts = append(parts, text)
	}
	if t.Waited >= time.Second {
		parts = append(parts, strings.TrimSuffix("waited "+elapsed(t.Waited)+" for "+t.WaitedFor, " for "))
	}
	if t.Cause != "" {
		parts = append(parts, t.Cause)
	}
	return strings.Join(parts, ", ")
}

func spent(t Task, end time.Time) time.Duration {
	if t.Start.IsZero() {
		return 0
	}
	if t.End.IsZero() {
		return end.Sub(t.Start)
	}
	return t.End.Sub(t.Start)
}

// plainSummary is also for a program that reads it: task, parameters, state and time.
func (l look) plainSummary(p plan) []string {
	var rows []string
	for _, r := range results(p) {
		rows = append(rows, strings.TrimRight(r.title+"   "+r.state+"   "+r.tail, " "))
	}
	return rows
}

func (l look) summary(p plan) []string {
	list := results(p)
	var rows []string
	widest := 0
	for _, r := range list {
		state := l.style(r.task.State).Render(strings.TrimRight(r.state, " "))
		row := l.mark(r.task.State) + " " + l.bold.Render(r.title) + "  " + pad(state, len(r.state)+3) + r.tail
		rows = append(rows, strings.TrimRight(row, " "))
		widest = max(widest, ansi.StringWidth(row))
	}
	if !p.many() {
		return rows
	}
	if size := l.spanSize(); size > 0 && widest+3+size < l.cols {
		for i, r := range list {
			rows[i] = strings.TrimRight(pad(rows[i], widest+3)+l.span(r.task, p, size), " ")
		}
	}
	return append(rows, l.bold.Render("Total "+took(p.end.Sub(p.start))))
}

func (l look) spanSize() int {
	if l.cols < spanCols {
		return 0
	}
	if l.cols < wideCols {
		return 12
	}
	return 24
}

// span draws when a task ran inside the whole time.
func (l look) span(t Task, p plan, size int) string {
	total := p.end.Sub(p.start)
	if t.Start.IsZero() || total <= 0 {
		return ""
	}
	cells := func(d time.Duration) int { return int(float64(size)*d.Seconds()/total.Seconds() + .5) }
	from := max(min(cells(t.Start.Sub(p.start)), size-1), 0)
	length := min(max(cells(spent(t, p.end)), 1), size-from)
	mark := "━"
	if l.ascii {
		mark = "#"
	}
	return strings.Repeat(" ", from) + l.style(t.State).Render(strings.Repeat(mark, length))
}
