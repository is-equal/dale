package terminal

import (
	"math"
	"strconv"
	"strings"
	"time"

	"charm.land/lipgloss/v2"
	"charm.land/lipgloss/v2/table"
	"github.com/charmbracelet/x/ansi"

	"github.com/is-equal/dale/internal/diagnostic"
)

// nothingToList is also true for a task that failed alone, because the error already says it.
func (p plan) nothingToList() bool {
	return len(p.tasks) == 0 || len(p.tasks) == 1 && p.tasks[0].State == Failed
}

// grid puts the cells in columns. gaps has the spaces after each column.
func grid(rows [][]shown, gaps ...int) shown {
	cells := make([][]string, len(rows))
	for i, row := range rows {
		for _, text := range row {
			cells[i] = append(cells[i], string(text))
		}
	}
	cell := func(_, col int) lipgloss.Style { return lipgloss.NewStyle().PaddingRight(gaps[col]) }
	return shown(table.New().Border(lipgloss.HiddenBorder()).BorderTop(false).BorderBottom(false).BorderLeft(false).
		BorderRight(false).BorderColumn(false).StyleFunc(cell).Rows(cells...).String())
}

func trimmed(grid shown) []shown {
	var lines []shown
	for line := range strings.SplitSeq(string(grid), "\n") {
		lines = append(lines, shown(strings.TrimRight(line, " ")))
	}
	return lines
}

// failure gives npm test (exit code 1).
func (l look) failure(f Failure) shown {
	return l.short(l.secrets.show(f.Command)) + " (" + l.secrets.show(f.Reason) + ")"
}

// returnedText tells a task that ended early from one that did all its steps.
func returnedText(t Task) shown {
	if t.State != Done || t.ReturnedAt == 0 {
		return ""
	}
	return ", returned at line " + shown(strconv.Itoa(t.ReturnedAt))
}

func (l look) failuresText(t Task) shown {
	return l.namedFailures(t.Handled, "handled") + l.namedFailures(t.Ignored, "ignored")
}

// namedFailures names the first two failures, because a loop can have many.
func (l look) namedFailures(failures []Failure, what shown) shown {
	if len(failures) == 0 {
		return ""
	}
	var names []shown
	for _, one := range failures[:min(len(failures), 2)] {
		names = append(names, l.failure(one))
	}
	count := shown("1 failure ")
	if len(failures) > 1 {
		count = shown(strconv.Itoa(len(failures))) + " failures "
	}
	return ", " + count + what + ": " + joined(names, ", ")
}

// maxReason is the most columns of a value in the reason of a skipped step.
const maxReason = 40

// reason cuts a value and puts it in quotes. The secrets are already hidden, so no part of one is left.
func (l look) reason(value diagnostic.Text) shown {
	return shown(diagnostic.Quoted(string(l.cut(l.secrets.show(value), maxReason))))
}

// skippedText leaves the reason out if the room has no place for a part of it.
func (l look) skippedText(s SkippedSteps, room int) shown {
	if s.Count == 0 {
		return ""
	}
	count, label := shown(", 1 step skipped"), shown(": ")
	if s.Count > 1 {
		count, label = ", "+shown(strconv.Itoa(s.Count))+" steps skipped", ", first: "
	}
	label += shown(s.Name)
	if room < len(count+label) {
		return count
	}
	return l.cut(count+label+" is "+l.reason(s.Value)+", not "+l.reason(s.Wanted), room)
}

// tailText is the time and the wait of a task that ran, or the cause of one that did not, such as a task whose need failed.
func (l look) tailText(t Task, end time.Time) shown {
	cause := l.secrets.show(t.Cause)
	if t.State == Skipped || t.State == Waiting || t.State == Failed && t.Start.IsZero() {
		return cause
	}
	var parts []shown
	// A task that only asks for other tasks takes 0.0s, which says nothing.
	if text := took(spent(t, end)); text != "0.0s" || t.State != Done {
		parts = append(parts, text)
	}
	if t.Waited >= time.Second {
		waited := "waited " + elapsed(t.Waited)
		if reason := l.secrets.show(t.WaitedFor); reason != "" {
			waited += " for " + reason
		}
		parts = append(parts, waited)
	}
	if cause != "" {
		parts = append(parts, cause)
	}
	return joined(parts, ", ")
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
func (l look) plainSummary(p plan) []shown {
	if p.nothingToList() {
		return nil
	}
	var rows [][]shown
	for _, t := range p.tasks {
		state := shown(t.State.String()) + returnedText(t) + l.failuresText(t) + l.skippedText(t.SkippedSteps, math.MaxInt)
		rows = append(rows, []shown{l.title(t), state, l.tailText(t, p.end)})
	}
	return trimmed(grid(rows, 3, 3, 0))
}

func (l look) summary(p plan) []shown {
	if p.nothingToList() {
		return nil
	}
	var rows [][]shown
	titles, tails := 0, 0
	for _, t := range p.tasks {
		titles = max(titles, widthOf(l.mark(t.State)+" "+l.title(t)))
		tails = max(tails, widthOf(l.tailText(t, p.end)))
	}
	room := l.cols - 1 - titles - 2 - 3 - tails
	for _, t := range p.tasks {
		title := l.mark(t.State) + " " + paint(l.bold, l.title(t))
		state := paint(l.style(t.State), shown(t.State.String())) + returnedText(t) + l.failuresText(t)
		state += l.skippedText(t.SkippedSteps, room-widthOf(state))
		rows = append(rows, []shown{title, state, l.tailText(t, p.end)})
	}
	list := grid(rows, 2, 3, 0)
	if !p.many() {
		return trimmed(list)
	}
	if size := l.spanSize(); size > 0 && lipgloss.Width(string(list))+3+size < l.cols {
		for i, t := range p.tasks {
			rows[i] = append(rows[i], l.span(t, p, size))
		}
		list = grid(rows, 2, 3, 3, 0)
	}
	return append(trimmed(list), paint(l.bold, "Total "+took(p.end.Sub(p.start))))
}

// wrapped breaks a row at its spaces, because a narrow terminal breaks it inside a word.
func (l look) wrapped(row shown) shown {
	return joined(trimmed(shown(ansi.Wrap(string(row), l.cols-1, ""))), "\n")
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
func (l look) span(t Task, p plan, size int) shown {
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
	return shown(strings.Repeat(" ", from) + l.style(t.State).Render(strings.Repeat(mark, length)))
}
