package check

import (
	"strings"
	"testing"

	"github.com/is-equal/dale/internal/diagnostic"
	"github.com/is-equal/dale/internal/language/syntax"
)

// notForThePlace has the suggestions that a person cannot put where the error is, with the reason.
var notForThePlace = map[string]string{
	"content = @pipe":                       "it goes before the block that repeats, as the cause says",
	`list @args join "\n"`:                  "it goes in the line before, with a name. Its words come in version 0.2",
	"give one of them a name before the if": "it says what to do",
	"move the line into task a":             "it says what to do",
}

// TestEachSuggestionIsAcceptedWhereItAppears puts the suggestion of each error in the place of the wrong piece, or of the
// whole line.
func TestEachSuggestionIsAcceptedWhereItAppears(t *testing.T) {
	seen := map[string]bool{}
	for _, text := range markedFiles {
		source, _ := marked(wholeFile(text))
		_, found := Check(parse(t, "tasks.dale", source+"\n"))
		for _, d := range withoutTooEarly(found) {
			if d.Suggestion == "" {
				continue
			}
			if notForThePlace[d.Suggestion] != "" {
				seen[d.Suggestion] = true
				continue
			}
			if left := leftWith(source, d); left != "" {
				t.Errorf("%s\nwith %q still has\n%s", source, d.Suggestion, left)
			}
		}
	}
	for suggestion := range notForThePlace {
		if !seen[suggestion] {
			t.Errorf("no error suggests %q now, so take it out of notForThePlace", suggestion)
		}
	}
}

// leftWith gives the error that the line of a problem still has with its suggestion, or "".
func leftWith(source string, d diagnostic.Problem) string {
	lines := strings.Split(source, "\n")
	wrong := []rune(lines[d.Place.Line-1])
	start := d.Place.Column - 1
	indent := strings.Repeat(" ", len(wrong)-len([]rune(strings.TrimLeft(string(wrong), " "))))
	left := ""
	for _, line := range []string{
		string(wrong[:start]) + d.Suggestion + string(wrong[min(start+d.Place.Width, len(wrong)):]),
		indent + d.Suggestion,
	} {
		lines[d.Place.Line-1] = line
		if left = errorIn(strings.Join(lines, "\n"), d.Place.Line); left == "" {
			return ""
		}
	}
	return left
}

func errorIn(source string, line int) string {
	file, found := syntax.Parse("tasks.dale", source)
	if len(withoutTooEarly(found)) == 0 {
		_, found = Check(file)
	}
	for _, d := range withoutTooEarly(found) {
		// Some of the files never use the name of the line.
		if d.Place.Line == line && d.Severity == diagnostic.Error && d.ID != diagnostic.NeverUsed {
			return d.Text(source)
		}
	}
	return ""
}
