package diagnostic

import (
	"fmt"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/charmbracelet/x/ansi"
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
func (d Problem) Text(source string) string {
	if source == "" {
		return d.TextIn(nil)
	}
	return d.TextIn(strings.Split(source, "\n"))
}

// TextIn is Text for a file that is already in lines, because a file can have thousands of errors.
func (d Problem) TextIn(file []string) string {
	lines := []string{d.headline()}
	if excerpt := excerptOf(file, d.Place); excerpt != nil {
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

func (d Problem) headline() string {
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

// LastLine gives the last line of a command that starts in a line and goes on after each \ at the end of one.
func LastLine(lines []string, line int) int {
	for line < len(lines) && strings.HasSuffix(strings.TrimRight(lines[line-1], " \t\r"), `\`) {
		line++
	}
	return line
}

func excerptOf(lines []string, at Place) []string {
	if at.Line < 1 || at.Line > len(lines) || at.Column < 1 {
		return nil
	}
	line := []rune(printable(strings.TrimSuffix(lines[at.Line-1], "\r")))
	start := min(at.Column-1, len(line))
	end := min(start+max(at.Width, 1), len(line))
	before, piece, rest := string(line[:start]), string(line[start:end]), string(line[start:])

	if ansi.StringWidth(before+piece) > maxColumns {
		before = ansi.TruncateLeft(before, ansi.StringWidth(before)-columnsBefore, cut)
	}
	rest = ansi.Truncate(rest, maxColumns-ansi.StringWidth(before), cut)
	marked := max(1, min(ansi.StringWidth(piece), ansi.StringWidth(rest)))
	marks := strings.Repeat(" ", ansi.StringWidth(before)) + strings.Repeat("^", marked)
	excerpt := []string{"  " + strings.TrimRight(before+rest, " "), "  " + marks}
	for _, next := range lines[at.Line:LastLine(lines, at.Line)] {
		if next = strings.TrimRight(printable(next), " "); next != "" {
			excerpt = append(excerpt, "  "+ansi.Truncate(next, maxColumns, cut))
		}
	}
	return excerpt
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

// joiner stays as it is in a value, because without it an emoji of a family comes apart.
const joiner = '\u200d'

// Quoted puts a value in quotes, with its control codes visible.
func Quoted(text string) string {
	parts := strings.Split(cutCodes(text), string(joiner))
	for i, part := range parts {
		quoted := strconv.Quote(part)
		parts[i] = quoted[1 : len(quoted)-1]
	}
	return `"` + strings.Join(parts, string(joiner)) + `"`
}

// Clear gives a value as it is, or in quotes if a reader could not see where it ends or all that it has.
func Clear(text string) string {
	unclear := func(r rune) bool { return r == ' ' || r != joiner && !strconv.IsPrint(r) }
	if text == "" || !utf8.ValidString(text) || strings.ContainsFunc(text, unclear) {
		return Quoted(text)
	}
	return text
}

// cutCodes leaves only the start of a code that holds a text, such as a title, because one without an
// end can hold a part of a secret.
func cutCodes(text string) string {
	if !strings.Contains(text, "\x1b") {
		return text
	}
	var out strings.Builder
	var state byte
	for len(text) > 0 {
		seq, _, n, next := ansi.DecodeSequence(text, state, nil)
		text, state = text[n:], next
		if len(seq) > 2 && seq[0] == '\x1b' && strings.IndexByte("]PX^_", seq[1]) >= 0 {
			seq = seq[:2] + cut
		}
		out.WriteString(seq)
	}
	return out.String()
}
