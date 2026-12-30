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
	hiddenValue   = "***"
)

// Text gives the lines of the diagnostic, with no color and no line break at the end, and without the line of the file.
func (d Problem) Text() string { return d.Shown().String() }

// Shown is Text for the screen, which has to know what came from outside. Only Source.Show adds the line of the file,
// because only a Source knows the secrets that the line can hold.
func (d Problem) Shown() Text { return d.text(nil) }

// Source is a file whose lines a problem can show. Hide gives the problem that dale shows in place of one about the file,
// such as the error of a written secret in its statement, so that no excerpt shows the value.
type Source struct {
	Text string
	Hide func(Problem) Problem
}

// Show is Shown with the line of the file under the piece, after the hiding of the file. A source without Hide shows no
// line, because nothing then knows its secrets.
func (s Source) Show(d Problem) Text {
	return Texts([]Problem{d}, map[string]Source{d.Place.File: s})[0]
}

// Texts is Show for all the problems of a check, which can be thousands, so each file is split in lines once.
func Texts(problems []Problem, sources map[string]Source) []Text {
	files := map[string][]string{}
	shown := make([]Problem, len(problems))
	for i, d := range problems {
		shown[i] = d
		source, found := sources[d.Place.File]
		if !found || source.Hide == nil || source.Text == "" {
			continue
		}
		shown[i] = source.Hide(d)
		if _, split := files[d.Place.File]; !split {
			files[d.Place.File] = strings.Split(source.Text, "\n")
		}
	}
	texts := make([]Text, len(shown))
	for i, d := range shown {
		texts[i] = d.text(files[d.Place.File])
	}
	return texts
}

func (d Problem) text(file []string) Text {
	lines := []Text{d.headline()}
	if d.lineHidden {
		file = nil
	}
	if excerpt := excerptOf(file, d.Place); excerpt != nil {
		lines = append(lines, FromFile("\n"+strings.Join(excerpt, "\n")))
	}
	lines = append(lines, labeled("  Cause: ", d.CauseText())...)
	for _, question := range d.questionTexts() {
		lines = append(lines, Say("  <question>", question))
	}
	if d.lineHidden {
		return Join(append(lines, labeled("  Note: ", from(FromDale, string(lineNotShown)))...), "\n")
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
	if text == "" || strings.Contains(text, " ") || hasUnclear(text) {
		return Quoted(text)
	}
	return text
}

func hasUnclear(text string) bool {
	return !utf8.ValidString(text) || strings.ContainsFunc(text, isUnclear)
}

func isUnclear(r rune) bool { return r != joiner && !strconv.IsPrint(r) }

// visible writes only the unclear letters as escapes, as Quoted does.
func visible(text string) string {
	var out strings.Builder
	for text = cutCodes(text); text != ""; {
		r, size := utf8.DecodeRuneInString(text)
		if letter := text[:size]; isUnclear(r) || r == utf8.RuneError && size == 1 {
			quoted := strconv.Quote(letter)
			out.WriteString(quoted[1 : len(quoted)-1])
		} else {
			out.WriteString(letter)
		}
		text = text[size:]
	}
	return out.String()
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
