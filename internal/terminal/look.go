package terminal

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"charm.land/bubbles/v2/progress"
	"charm.land/bubbles/v2/spinner"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/is-equal/dale/internal/diagnostic"
)

const (
	// maxWidth keeps the live line short, so most window changes do not wrap it.
	maxWidth = 74
	// wideCols is the least width for the long bar, and spanCols for the bars of the final list.
	wideCols = 80
	spanCols = 60
)

// look draws the state of a run as text, without its secrets. It has no side effect.
type look struct {
	secrets *secrets
	cols    int
	ascii   bool

	ok, run, bad, dim, bold lipgloss.Style
	names                   []lipgloss.Style
}

func newLook(secrets *secrets, ascii, color bool, cols int) look {
	l := look{secrets: secrets, cols: cols, ascii: ascii, names: []lipgloss.Style{{}}}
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

func paint(style lipgloss.Style, text shown) shown { return shown(style.Render(string(text))) }

func widthOf(text shown) int { return ansi.StringWidth(string(text)) }

func (l look) labelStyle(i int) lipgloss.Style { return l.names[i%len(l.names)] }

func (l look) name(t Task) shown {
	if t.Title != (diagnostic.Text{}) {
		return l.secrets.show(t.Title)
	}
	return l.secrets.show(diagnostic.Outside(t.Name))
}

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

func (l look) mark(s State) shown {
	symbols := [...]shown{Waiting: "·", Running: "▸", Done: "✓", Failed: "✗", Skipped: "·", Stopped: "✗"}
	if l.ascii {
		symbols = [...]shown{Waiting: "-", Running: ">", Done: "+", Failed: "x", Skipped: "-", Stopped: "x"}
	}
	return paint(l.style(s), symbols[s])
}

// spinner picks the frame with our clock, because the model of Bubbles moves only with messages of Bubble Tea.
func (l look) spinner(d time.Duration) shown {
	s := spinner.MiniDot
	if l.ascii {
		s = spinner.Line
	}
	// FPS is the time of one frame.
	return paint(l.run, shown(s.Frames[int(max(d, 0)/s.FPS)%len(s.Frames)]))
}

func (l look) bar(part, total float64) shown {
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
	text := shown(l.run.Render(full) + l.dim.Render(plain[len(full):]))
	if l.ascii {
		return "[" + text + "]"
	}
	return text
}

func (l look) cut(s shown, width int) shown {
	end := "…"
	if l.ascii {
		end = "..."
	}
	return shown(ansi.Truncate(string(s), max(width, 0), end))
}

// maxLine is the most characters of a line of an error, about 25 rows of a narrow terminal. A list of a command can
// have a megabyte, and the error would push everything else off the screen.
const maxLine = 2000

// short cuts each long line, and says how long it was. The secrets are already hidden, so no part of one is left.
func (l look) short(text shown) shown {
	if len(text) <= maxLine {
		return text
	}
	lines := strings.Split(string(text), "\n")
	for i, line := range lines {
		if size := utf8.RuneCountInString(line); size > maxLine {
			lines[i] = string(l.cut(shown(line), maxLine) + " (cut, it has " + shown(strconv.Itoa(size)) + " characters)")
		}
	}
	return shown(strings.Join(lines, "\n"))
}

// row keeps the right part at the edge, and the left part gives way.
func (l look) row(left, right shown) shown {
	size := widthOf(right)
	if size+4 > l.width() {
		return l.cut(left, l.width())
	}
	left = l.cut(left, l.width()-size-2)
	return left + shown(lipgloss.PlaceHorizontal(l.width()-widthOf(left), lipgloss.Right, string(right)))
}

func (l look) fits(left, right shown) bool { return widthOf(left)+2+widthOf(right) <= l.width() }

// join leaves the empty parts out.
func join(parts ...shown) shown {
	return joined(slices.DeleteFunc(parts, func(s shown) bool { return s == "" }), "  ")
}

func joined(parts []shown, separator shown) shown {
	var all strings.Builder
	for i, part := range parts {
		if i > 0 {
			all.WriteString(string(separator))
		}
		all.WriteString(string(part))
	}
	return shown(all.String())
}

func counted(n, total int) shown { return shown(fmt.Sprintf("%d of %d", n, total)) }

func (l look) header(name, counter shown) shown {
	return join(l.mark(Running)+" "+paint(l.bold, name), counter)
}

func (l look) pulse(t Task, now time.Time) shown {
	if t.Step.Kind == Check {
		return l.header(l.name(t), checkTime(t.Step, now))
	}
	return l.header(l.name(t), "still running, "+elapsed(now.Sub(t.Start)))
}

// problem colors the word error and the marks below the wrong part.
func (l look) problem(text shown) shown {
	rows := strings.Split(string(text), "\n")
	rows[0] = strings.Replace(rows[0], "error:", l.bad.Render("error:"), 1)
	for i, row := range rows {
		if marks := strings.TrimLeft(row, " "); marks != "" && strings.Trim(marks, "^") == "" {
			rows[i] = row[:len(row)-len(marks)] + l.bad.Render(marks)
		}
	}
	return shown(strings.Join(rows, "\n"))
}
