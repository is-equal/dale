package terminal

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"charm.land/bubbles/v2/progress"
	"charm.land/bubbles/v2/spinner"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

const (
	// maxWidth keeps the live line short, so most window changes do not wrap it.
	maxWidth = 74
	// wideCols is the least width for the long bar, and spanCols for the bars of the final list.
	wideCols = 80
	spanCols = 60
)

// look draws the state of a run as text. It has no side effect.
type look struct {
	cols  int
	ascii bool

	ok, run, bad, dim, bold lipgloss.Style
	names                   []lipgloss.Style
}

func newLook(ascii, color bool, cols int) look {
	l := look{cols: cols, ascii: ascii, names: []lipgloss.Style{{}}}
	if !color {
		return l
	}
	// The 16 colors of the terminal follow the theme of the person, light or dark.
	colored := func(c string) lipgloss.Style { return lipgloss.NewStyle().Foreground(lipgloss.Color(c)) }
	l.ok, l.run, l.bad = colored("2"), colored("6"), colored("1")
	// Faint and not the color 8, because some themes give the color 8 to the background.
	l.dim, l.bold = lipgloss.NewStyle().Faint(true), lipgloss.NewStyle().Bold(true)
	l.names = []lipgloss.Style{colored("6"), colored("5"), colored("4")}
	return l
}

func (l look) name(i int) lipgloss.Style { return l.names[i%len(l.names)] }

func (l look) width() int { return max(min(l.cols-1, maxWidth), 1) }

func (l look) style(s State) lipgloss.Style {
	switch s {
	case Done:
		return l.ok
	case Failed, Stopped:
		return l.bad
	case Running:
		return l.run
	}
	return l.dim
}

func (l look) mark(s State) string {
	symbols := [...]string{Waiting: "·", Running: "▸", Done: "✓", Failed: "✗", Skipped: "·", Stopped: "✗"}
	if l.ascii {
		symbols = [...]string{Waiting: "-", Running: ">", Done: "+", Failed: "x", Skipped: "-", Stopped: "x"}
	}
	return l.style(s).Render(symbols[s])
}

// spinner picks the frame with our clock, because the model of Bubbles moves only with messages of Bubble Tea.
func (l look) spinner(d time.Duration) string {
	s := spinner.MiniDot
	if l.ascii {
		s = spinner.Line
	}
	// FPS is the time of one frame.
	return l.run.Render(s.Frames[int(max(d, 0)/s.FPS)%len(s.Frames)])
}

func (l look) bar(part, total float64) string {
	size, on, off := 12, '━', '─'
	if l.cols >= wideCols {
		size = 20
	}
	if l.ascii {
		on, off = '#', '-'
	}
	share := 0.0
	if total > 0 {
		share = part / total
	}
	// The bar comes without color, because Bubbles gives the empty part a color and not Faint.
	bar := progress.New(progress.WithWidth(size), progress.WithoutPercentage(),
		progress.WithFillCharacters(on, off), progress.WithColors(lipgloss.NoColor{}))
	bar.EmptyColor = lipgloss.NoColor{}
	plain := bar.ViewAs(share)
	full := strings.TrimRight(plain, string(off))
	text := l.run.Render(full) + l.dim.Render(plain[len(full):])
	if l.ascii {
		return "[" + text + "]"
	}
	return text
}

func (l look) cut(s string, width int) string {
	end := "…"
	if l.ascii {
		end = "..."
	}
	return ansi.Truncate(s, max(width, 0), end)
}

// row keeps the right part at the edge, and the left part gives way.
func (l look) row(left, right string) string {
	size := ansi.StringWidth(right)
	if size+4 > l.width() {
		return l.cut(left, l.width())
	}
	left = l.cut(left, l.width()-size-2)
	return left + lipgloss.PlaceHorizontal(l.width()-ansi.StringWidth(left), lipgloss.Right, right)
}

func (l look) fits(left, right string) bool {
	return ansi.StringWidth(left)+2+ansi.StringWidth(right) <= l.width()
}

func join(parts ...string) string {
	return strings.Join(slices.DeleteFunc(parts, func(s string) bool { return s == "" }), "  ")
}

func counted(n, total int) string { return fmt.Sprintf("%d of %d", n, total) }

func (l look) header(name, counter string) string {
	return join(l.mark(Running)+" "+l.bold.Render(name), counter)
}

func (l look) pulse(t Task, now time.Time) string {
	if t.Step.Kind == Check {
		return l.header(t.Name, checkTime(t.Step, now))
	}
	return l.header(t.Name, "still running, "+elapsed(now.Sub(t.Start)))
}

// problem colors the word error and the marks below the wrong part.
func (l look) problem(text string) string {
	rows := strings.Split(text, "\n")
	rows[0] = strings.Replace(rows[0], "error:", l.bad.Render("error:"), 1)
	for i, row := range rows {
		if marks := strings.TrimLeft(row, " "); marks != "" && strings.Trim(marks, "^") == "" {
			rows[i] = row[:len(row)-len(marks)] + l.bad.Render(marks)
		}
	}
	return strings.Join(rows, "\n")
}
