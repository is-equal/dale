package diagnostic

import (
	"fmt"
	"slices"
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
	hiddenValue   = "***"
)

// Text gives the lines of the diagnostic, with no color and no line break at the end. source is the text of
// the file of the place, and shows the line with ^^^ under the piece. An empty source leaves these lines out,
// as for the failure of a command.
func (d Problem) Text(source string) string { return d.Shown(source).String() }

// Shown is Text for the screen, which has to know what came from outside.
func (d Problem) Shown(source string) Text {
	var file []string
	if source != "" {
		file = strings.Split(source, "\n")
	}
	return d.text(file, writtenSecrets([]Problem{d}))
}

// Texts is Shown for all the problems of a check of the file. files has the lines of each file, because a file can have
// thousands of errors.
func Texts(problems []Problem, files map[string][]string) []Text {
	secrets := writtenSecrets(problems)
	texts := make([]Text, len(problems))
	for i, d := range problems {
		texts[i] = d.OfFile().text(files[d.Place.File], secrets)
	}
	return texts
}

type row struct {
	file string
	line int
}

// writtenSecrets gives the place of each secret that a file has, because another error can show the same line.
func writtenSecrets(problems []Problem) map[row]Place {
	secrets := map[row]Place{}
	for _, d := range problems {
		if d.ID == BadDefault {
			secrets[row{d.Place.File, d.Place.Line}] = d.Place
		}
	}
	return secrets
}

func (d Problem) text(file []string, secrets map[row]Place) Text {
	lines := []Text{d.headline()}
	if excerpt := excerptOf(file, d.Place, secrets); excerpt != nil {
		lines = append(lines, FromFile("\n"+strings.Join(excerpt, "\n")))
	}
	lines = append(lines, labeled("  Cause: ", d.CauseText())...)
	for _, question := range d.questionTexts() {
		lines = append(lines, Say("  <question>", question))
	}
	lines = append(lines, labeled("  Next: ", originOf(d.Next, d.origins.next))...)
	lines = append(lines, labeled("  did you mean: ", originOf(d.Suggestion, d.origins.suggestion))...)
	return Join(lines, "\n")
}

func (d Problem) headline() Text {
	start := "error: "
	if d.Severity == Warning {
		start = "warning: "
	}
	if d.Place.Column != 0 {
		start = fmt.Sprintf("%s:%d:%d  %s", d.Place.File, d.Place.Line, d.Place.Column, start)
	} else if d.Place != (Place{}) {
		start = fmt.Sprintf("%s:%d  %s", d.Place.File, d.Place.Line, start)
	}
	return Concat(FromFile(start), d.MessageText())
}

func labeled(label words, text Text) []Text {
	if text == (Text{}) {
		return nil
	}
	return []Text{Concat(from(FromDale, string(label)), text.Indented(len(label)))}
}

// LastLine gives the last line of a command that starts in a line and goes on after each \ at the end of one.
func LastLine(lines []string, line int) int {
	for line < len(lines) && goesOn(lines, line) {
		line++
	}
	return line
}

func goesOn(lines []string, line int) bool {
	return strings.HasSuffix(strings.TrimRight(lines[line-1], " \t\r"), `\`)
}

// isAfterSecret tells whether a secret of the file begins in a line above that goes on in this one.
func isAfterSecret(lines []string, at Place, secrets map[row]Place) bool {
	if len(secrets) == 0 {
		return false
	}
	for line := at.Line - 1; line > 0 && goesOn(lines, line); line-- {
		if _, found := secrets[row{at.File, line}]; found {
			return true
		}
	}
	return false
}

// lastShown is LastLine, but stops before a secret below the place and after the first line of one at the place, because
// a secret can go on in any of the next lines.
func lastShown(lines []string, at Place, secrets map[row]Place) int {
	last := LastLine(lines, at.Line)
	for line := at.Line; line <= last; line++ {
		if _, found := secrets[row{at.File, line}]; found {
			return max(line-1, at.Line)
		}
	}
	return last
}

func excerptOf(lines []string, at Place, secrets map[row]Place) []string {
	if at.Line < 1 || at.Line > len(lines) || at.Column < 1 || isAfterSecret(lines, at, secrets) {
		return nil
	}
	line := []rune(printable(strings.TrimSuffix(lines[at.Line-1], "\r")))
	if secret, found := secrets[row{at.File, at.Line}]; found {
		line, at = withoutSecret(line, at, secret)
	}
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
	for _, next := range lines[at.Line:lastShown(lines, at, secrets)] {
		if next = strings.TrimRight(printable(next), " "); next != "" {
			excerpt = append(excerpt, "  "+ansi.Truncate(next, maxColumns, cut))
		}
	}
	return excerpt
}

// withoutSecret hides the value, and moves a place that is in it or after it.
func withoutSecret(line []rune, at, secret Place) ([]rune, Place) {
	start := min(secret.Column-1, len(line))
	end := min(start+secret.Width, len(line))
	if at.Column > end {
		at.Column += len(hiddenValue) - (end - start)
	} else if at.Column > start {
		at.Column, at.Width = secret.Column, len(hiddenValue)
	}
	return slices.Concat(line[:start], []rune(hiddenValue), line[end:]), at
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
