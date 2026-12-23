package diag

import (
	"fmt"
	"strconv"
	"strings"
	"unicode"

	"github.com/clipperhouse/displaywidth"
)

const (
	// The columns that a line of the file can take. A longer one is cut around the place.
	maxColumns = 100
	// The columns that stay before the place when the start of the line is cut.
	columnsBefore = 30
	cut           = "…"
)

// Text gives the lines of the diagnostic, with no color and no line break at the end. source is the text of
// the file of the place, and shows the line with ^^^ under the piece. An empty source leaves these lines out,
// as for the failure of a command.
func (d Diagnostic) Text(source string) string {
	lines := []string{d.headline()}
	if excerpt := excerptOf(source, d.Place); excerpt != nil {
		lines = append(lines, "")
		lines = append(lines, excerpt...)
	}
	lines = append(lines, labeled("Cause: ", d.Cause)...)
	for _, question := range d.Questions {
		lines = append(lines, "  "+question)
	}
	lines = append(lines, labeled("Next: ", d.Next)...)
	lines = append(lines, labeled("did you mean: ", d.Suggestion)...)
	return strings.Join(lines, "\n")
}

func (d Diagnostic) headline() string {
	kind := "error"
	if d.Severity == Warning {
		kind = "warning"
	}
	if d.Place == (Place{}) {
		return kind + ": " + d.Message
	}
	if d.Place.Column == 0 {
		return fmt.Sprintf("%s:%d  %s: %s", d.Place.File, d.Place.Line, kind, d.Message)
	}
	return fmt.Sprintf("%s:%d:%d  %s: %s", d.Place.File, d.Place.Line, d.Place.Column, kind, d.Message)
}

func labeled(label, text string) []string {
	if text == "" {
		return nil
	}
	lines := strings.Split(text, "\n")
	indent := strings.Repeat(" ", len(label))
	for i, line := range lines {
		if i == 0 {
			lines[i] = "  " + label + line
			continue
		}
		lines[i] = "  " + indent + line
	}
	return lines
}

func excerptOf(source string, at Place) []string {
	if source == "" || at.Line < 1 || at.Column < 1 {
		return nil
	}
	rest := source
	for range at.Line - 1 {
		_, after, found := strings.Cut(rest, "\n")
		if !found {
			return nil
		}
		rest = after
	}
	text, _, _ := strings.Cut(rest, "\n")
	line := []rune(printable(strings.TrimSuffix(text, "\r")))
	start := min(at.Column-1, len(line))
	end := min(start+max(at.Width, 1), len(line))
	before, piece, after := string(line[:start]), string(line[start:end]), string(line[end:])

	if displaywidth.String(before+piece+after) > maxColumns {
		if displaywidth.String(before+piece) > maxColumns {
			before = cut + last(before, columnsBefore)
		}
		piece = first(piece, maxColumns-displaywidth.String(before))
		after = first(after, maxColumns-displaywidth.String(before+piece))
	}
	marks := strings.Repeat(" ", displaywidth.String(before)) + strings.Repeat("^", max(1, displaywidth.String(piece)))
	return []string{"  " + strings.TrimRight(before+piece+after, " "), "  " + marks}
}

// printable puts a space in the place of each tab and control character, because a terminal gives a tab a
// width that depends on its column, and a control character could change the screen.
func printable(line string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return ' '
		}
		return r
	}, line)
}

func first(text string, columns int) string {
	if displaywidth.String(text) <= columns {
		return text
	}
	kept := ""
	for _, r := range text {
		if displaywidth.String(kept+string(r)+cut) > columns {
			break
		}
		kept += string(r)
	}
	return kept + cut
}

func last(text string, columns int) string {
	runes := []rune(text)
	start := len(runes)
	for start > 0 && displaywidth.String(string(runes[start-1:])) <= columns {
		start--
	}
	return string(runes[start:])
}

// Quoted puts a value in quotes, with its control codes visible. The joiner stays as it is, because
// without it an emoji of a family comes apart.
func Quoted(text string) string {
	const joiner = "\u200d"
	parts := strings.Split(text, joiner)
	for i, part := range parts {
		quoted := strconv.Quote(part)
		parts[i] = quoted[1 : len(quoted)-1]
	}
	return `"` + strings.Join(parts, joiner) + `"`
}
