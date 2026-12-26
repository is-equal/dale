package syntax

import (
	"strings"
	"testing"

	"github.com/is-equal/dale/internal/diagnostic"
)

// notForThePlace has the suggestions that a person cannot put where the error is, with the reason.
var notForThePlace = map[string]string{
	"give the action a name in the line before": "it says what to do",
	"${@args...}": "in a text it goes without the quotes around it, as the cause says",
}

// TestEachSuggestionIsAcceptedWhereItAppears puts each suggestion in the place of the wrong piece, or of the whole line.
func TestEachSuggestionIsAcceptedWhereItAppears(t *testing.T) {
	seen := map[string]bool{}
	for _, test := range wrongPieces {
		if test.suggestion == "" {
			continue
		}
		if notForThePlace[test.suggestion] != "" {
			seen[test.suggestion] = true
			continue
		}
		source, at := marked(t, test.source)
		piece, line := repaired(source, at, test.suggestion)
		if isWrong(piece, at.Line) && isWrong(line, at.Line) {
			_, left := Parse("tasks.dale", piece)
			t.Errorf("%s\nwith %q has another error\n%s", source, test.suggestion, texts(left, piece))
		}
	}
	for suggestion := range notForThePlace {
		if !seen[suggestion] {
			t.Errorf("no error suggests %q now, so take it out of notForThePlace", suggestion)
		}
	}
}

// repaired gives the source with the suggestion in the place of the piece, and in the place of its whole line.
func repaired(source string, at diagnostic.Place, suggestion string) (piece, line string) {
	lines := strings.Split(source, "\n")
	wrong := []rune(lines[at.Line-1])
	start := at.Column - 1
	lines[at.Line-1] = string(wrong[:start]) + suggestion + string(wrong[min(start+at.Width, len(wrong)):])
	piece = strings.Join(lines, "\n")
	indent := string(wrong[:len(wrong)-len([]rune(strings.TrimLeft(string(wrong), " ")))])
	lines[at.Line-1] = indent + suggestion
	return piece, strings.Join(lines, "\n")
}

func isWrong(source string, line int) bool {
	_, found := Parse("tasks.dale", source)
	for _, d := range withoutLaterForms(found, diagnostic.NotExpected) {
		if d.Place.Line == line {
			return true
		}
	}
	return false
}
