package terminal

import (
	"strconv"
	"strings"
	"time"

	"charm.land/lipgloss/v2"
	"charm.land/lipgloss/v2/table"
)

// nothingToList is also true for a task that failed alone, because the error already says it.
func (p plan) nothingToList() bool {
	return len(p.tasks) == 0 || len(p.tasks) == 1 && p.tasks[0].State == Failed
}

// grid puts the cells in columns. gaps has the spaces after each column.
func grid(rows [][]string, gaps ...int) string {
	cell := func(_, col int) lipgloss.Style { return lipgloss.NewStyle().PaddingRight(gaps[col]) }
	return table.New().Border(lipgloss.HiddenBorder()).BorderTop(false).BorderBottom(false).BorderLeft(false).
		BorderRight(false).BorderColumn(false).StyleFunc(cell).Rows(rows...).String()
}

func trimmed(grid string) []string {
	lines := strings.Split(grid, "\n")
	for i, line := range lines {
		lines[i] = strings.TrimRight(line, " ")
	}
	return lines
}

// String gives npm test (exit code 1).
func (f Failure) String() string {
	words := make([]string, len(f.Command))
	for i, word := range f.Command {
		words[i] = quoted(word)
	}
	return strings.Join(words, " ") + " (" + f.Reason + ")"
}

// ignoredText names the first two failures, because a loop can ignore many.
func ignoredText(ignored []Failure) string {
	if len(ignored) == 0 {
		return ""
	}
	var names []string
	for _, one := range ignored[:min(len(ignored), 2)] {
		names = append(names, one.String())
	}
	count := "1 failure"
	if len(ignored) > 1 {
		count = strconv.Itoa(len(ignored)) + " failures"
	}
	return ", " + count + " ignored: " + strings.Join(names, ", ")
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
	if p.nothingToList() {
		return nil
	}
	var rows [][]string
	for _, t := range p.tasks {
		rows = append(rows, []string{t.title(), t.State.String() + ignoredText(t.Ignored), tailText(t, p.end)})
	}
	return trimmed(grid(rows, 3, 3, 0))
}

func (l look) summary(p plan) []string {
	if p.nothingToList() {
		return nil
	}
	var rows [][]string
	for _, t := range p.tasks {
		title := l.mark(t.State) + " " + l.bold.Render(t.title())
		rows = append(rows, []string{title, l.style(t.State).Render(t.State.String()) + ignoredText(t.Ignored), tailText(t, p.end)})
	}
	list := grid(rows, 2, 3, 0)
	if !p.many() {
		return trimmed(list)
	}
	if size := l.spanSize(); size > 0 && lipgloss.Width(list)+3+size < l.cols {
		for i, t := range p.tasks {
			rows[i] = append(rows[i], l.span(t, p, size))
		}
		list = grid(rows, 2, 3, 3, 0)
	}
	return append(trimmed(list), l.bold.Render("Total "+took(p.end.Sub(p.start))))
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
