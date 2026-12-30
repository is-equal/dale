package diagnostic

import (
	"strings"
	"testing"
)

var stepPlace = Place{File: "tasks.dale", Line: 2, Column: 3, Width: 2}

const stepSource = "task a {\n  rn f token=\"hunter2x\"\n}\n"

// wrongStep is the error of a step whose line names a secret, with the words of the file in its message and suggestion.
func wrongStep() Problem {
	return Make(NotAStep, stepPlace, FromFile("rn"), Outside(`run f token="hunter2x"`)).
		WithNext(Concat(Say("write "), FromFile("token")))
}

func shownWithoutLine(d Problem) string {
	hide := func(d Problem) Problem { return d.WithoutLine() }
	return Source{Text: stepSource, Hide: hide}.Show(d).String()
}

func TestAProblemWithoutItsLineKeepsOnlyTheWordsOfDaleInItsMessage(t *testing.T) {
	shown := shownWithoutLine(wrongStep())
	if first := strings.Split(shown, "\n")[0]; first != "tasks.dale:2:3  error: *** is not a step" {
		t.Errorf("the headline is %q", first)
	}
}

func TestAProblemWithoutItsLineShowsNoExcerptNoSuggestionAndNoNextStep(t *testing.T) {
	shown := shownWithoutLine(wrongStep())
	for _, part := range []string{"hunter2x", "token", "^", "did you mean", "Next:"} {
		if strings.Contains(shown, part) {
			t.Errorf("the problem shows %q:\n%s", part, shown)
		}
	}
	want := "  Cause: a program needs run before its name\n  Note: the line is not shown, because it names a secret"
	if !strings.HasSuffix(shown, want) {
		t.Errorf("want the cause of dale and the note, got:\n%s", shown)
	}
}

func TestAProblemWithoutItsLineDropsACauseWithAPieceOfTheFile(t *testing.T) {
	d := wrongStep().WithCause(Concat(Say("the value of "), FromFile("token"), Say(" is wrong")))
	if shown := shownWithoutLine(d); strings.Contains(shown, "Cause:") {
		t.Errorf("the cause stays:\n%s", shown)
	}
}

// The kind of a name that already exists is a word of dale, so it stays, and the name becomes ***.
func TestAProblemWithoutItsLineKeepsTheKindOfANameThatAlreadyExists(t *testing.T) {
	d := New(NameTaken, stepPlace, "variable", "TOKEN", "tasks.dale:4", "variable")
	if first := strings.Split(shownWithoutLine(d), "\n")[0]; first != "tasks.dale:2:3  error: the variable *** already exists" {
		t.Errorf("the headline is %q", first)
	}
}

// OfFile turns every origin into the file, and the hiding of the source can run again after it, as for the problems of
// the check. The words of dale stay.
func TestAProblemWithoutItsLineKeepsItsWordsAfterOfFile(t *testing.T) {
	shown := shownWithoutLine(wrongStep().WithoutLine().OfFile())
	if strings.Contains(shown, "hunter2x") || !strings.Contains(shown, "*** is not a step") || !strings.Contains(shown, "Note:") {
		t.Errorf("the problem shows its line:\n%s", shown)
	}
}
