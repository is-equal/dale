package check

import (
	"slices"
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

// adviceOfTheParser has steps whose error, from the parser, has lines of code in its Next. The lines need the check too,
// because the parser does not know that a secret has no written value.
var adviceOfTheParser = []string{
	`if run act "C:\\ # x" is "a" {` + "\n  run ls\n}",
	"b: secret = run act \"" + strings.Repeat("long ", 20) + "\" {\n  stdin \"c\"\n}",
	"if run act {\n  run ls\n}",
	"if quiet run act \"" + strings.Repeat("long ", 20) + "\" is \"a\" {\n  run ls\n}",
	"param b: text\nparam c: yes or no\nprint b if c else \"d\"",
	"b = run act { on error { fail \"c\" } }",
	"b: secret = run act { stdin \"c\" }",
	"if run act { run ls }",
	"if run act is \"a\" { run ls }",
}

// TestTheLinesOfNextAreRight puts the lines of code of each Next in the place of the wrong step and of the ones below it.
func TestTheLinesOfNextAreRight(t *testing.T) {
	for _, text := range append(adviceOfTheParser, markedFiles...) {
		source, _ := marked(wholeFile(text))
		file, found := syntax.Parse("tasks.dale", source)
		isFromParser := len(withoutTooEarly(found)) > 0
		if !isFromParser {
			_, found = Check(file)
		}
		fixed := 0
		for _, d := range withoutTooEarly(found) {
			_, code, hasCode := strings.Cut(d.Next, ":\n")
			if !hasCode {
				continue
			}
			fixed++
			lines := strings.Split(source, "\n")
			step := d.Place.Line - 1
			for strings.HasPrefix(lines[step], "   ") {
				step--
			}
			copied := strings.Join(lines[:step], "\n") + "\n" + code + "\n}"
			if left := errorIn(copied, 0); left != "" {
				t.Errorf("%s\nstill has\n%s", copied, left)
			}
		}
		if isFromParser && fixed != 1 {
			t.Errorf("%s\nhas %d errors with lines of code, want 1", source, fixed)
		}
	}
}

// TestEachSuggestionIsAcceptedWhereItAppears puts the suggestion of each error in the place of the wrong piece, or of the
// whole line. The other errors of the line get their suggestions too.
func TestEachSuggestionIsAcceptedWhereItAppears(t *testing.T) {
	seen := map[string]bool{}
	for _, text := range markedFiles {
		source, _ := marked(wholeFile(text))
		_, found := Check(parse(t, "tasks.dale", source+"\n"))
		found = withoutTooEarly(found)
		for _, d := range found {
			if d.Suggestion == "" {
				continue
			}
			if notForThePlace[d.Suggestion] != "" {
				seen[d.Suggestion] = true
				continue
			}
			if left := leftWith(source, d, found); left != "" {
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

// The parser gives these suggestions, and the person puts them in the place of the marked piece. Only the check knows
// whether the file is then right.
func TestAFileWithTheSuggestionOfTheParserIsRight(t *testing.T) {
	for _, steps := range []string{
		"all = text a lines\nb = lines a\nrun ls ${all...} ${b...}", "b = a lines\nrun ls ${b...}", "b = a extract /b (c)/i\nprint b", "b = extract a /b (c)/i\nprint b",
		"b = read \"a.txt\"\nprint b", "if a contains \"b\" {\n  run ls\n}", "b = contains a \"b\"\nif b {\n  run ls\n}", "if docker exists { run ls }",
		"l = []\nl add \"a\"\nrun ls ${l...}", "if program docker exists and \"a.txt\" exists { run ls }", "if a is \"b\" and not a contains \"c\" { run ls }",
	} {
		source := wholeFile("a = \"b\"\nprint a\n" + steps)
		_, found := syntax.Parse("tasks.dale", source)
		if len(found) != 1 || found[0].Suggestion == "" {
			t.Errorf("%s\n%+v, want one suggestion", source, found)
			continue
		}
		lines, at := strings.Split(source, "\n"), found[0].Place
		line := []rune(lines[at.Line-1])
		lines[at.Line-1] = string(line[:at.Column-1]) + found[0].Suggestion + string(line[at.Column-1+at.Width:])
		if left := errorIn(strings.Join(lines, "\n"), 0); left != "" {
			t.Errorf("%s\nstill has\n%s", strings.Join(lines, "\n"), left)
		}
	}
}

// leftWith gives the error that the line of a problem still has with its suggestion, or "". The other problems of the line
// get their suggestions too, from the last one, so that a repair does not move the pieces before it.
func leftWith(source string, d diagnostic.Problem, all []diagnostic.Problem) string {
	lines := strings.Split(source, "\n")
	wrong := []rune(lines[d.Place.Line-1])
	repaired := wrong
	for _, other := range slices.Backward(all) {
		if other.Place.Line != d.Place.Line || other.Suggestion == "" || notForThePlace[other.Suggestion] != "" {
			continue
		}
		start := other.Place.Column - 1
		end := min(start+other.Place.Width, len(repaired))
		repaired = slices.Concat(repaired[:start], []rune(other.Suggestion), repaired[end:])
	}
	indent := strings.Repeat(" ", len(wrong)-len([]rune(strings.TrimLeft(string(wrong), " "))))
	left := ""
	for _, line := range []string{
		string(repaired),
		indent + d.Suggestion,
	} {
		lines[d.Place.Line-1] = line
		if left = errorIn(strings.Join(lines, "\n"), d.Place.Line); left == "" {
			return ""
		}
	}
	return left
}

// errorIn gives the first error of a line, or of the whole file if line is 0.
func errorIn(source string, line int) string {
	file, found := syntax.Parse("tasks.dale", source)
	if len(withoutTooEarly(found)) == 0 {
		_, found = Check(file)
	}
	for _, d := range withoutTooEarly(found) {
		// Some of the files never use the name of the line.
		if (line == 0 || d.Place.Line == line) && d.Severity == diagnostic.Error && d.ID != diagnostic.NeverUsed {
			return file.Excerpt().Show(d).String()
		}
	}
	return ""
}
