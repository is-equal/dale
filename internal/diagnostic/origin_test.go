package diagnostic

import (
	"errors"
	"slices"
	"strings"
	"syscall"
	"testing"
)

// outsideOf gives the parts of a text that dale did not write.
func outsideOf(text Text) []string {
	var parts []string
	for origin, part := range text.Parts() {
		if origin != FromDale {
			parts = append(parts, part)
		}
	}
	return parts
}

func TestOnlyWhatFillsATextIsFromOutside(t *testing.T) {
	place := Place{File: "tasks.dale", Line: 2, Column: 3, Width: 3}
	failed := New(CommandFailed, place, "act", "1")
	wrong := New(EnvValue, Place{}, `"dev"`, "MODE", "a, b").Suggest("b")
	for name, c := range map[string]struct {
		d    Problem
		want []string
	}{
		"a number of dale":          {failed, []string{"act"}},
		"a name and the options":    {wrong, []string{`"dev"`, "b"}},
		"a cause of unknown origin": {failed.WithCause(Outside("one\ntwo")), []string{"act", "one", "two"}},
		"a cause of dale": {failed.WithCause(Say("<name> is <value>", FromFile("${PIN}"), Quote("a\nb"))).WithNext(Say("run it")).
			WithQuestion(Say("Question: <text>", Outside("go"))), []string{"act", "a\nb", "go"}},
		"a diagnostic of the file": {wrong.OfFile(), nil},
	} {
		if got := outsideOf(withLines(c.d, "a\n  run act")); !slices.Equal(got, c.want) {
			t.Errorf("%s: %q is from outside, want %q", name, got, c.want)
		}
	}
	failed.Message, failed.Next, failed.Questions = "act stopped", "run it", []string{"Go?"}
	if got, want := outsideOf(failed.Shown()), []string{"act stopped", "Go?", "run it"}; !slices.Equal(got, want) {
		t.Errorf("of the fields that a caller wrote, %q is from outside, want %q", got, want)
	}
}

func TestAnErrorHasTheSameTextWithAndWithoutItsOrigins(t *testing.T) {
	d := New(CommandFailed, Place{File: "f", Line: 1}, "act", "1").WithCause(Say("a is <value>\nin <folder>", Quote("x\ny"), Value("my folder")))
	const want = "f:1  error: act failed with exit code 1\n  Cause: a is \"x\\ny\"\n         in \"my folder\""
	if got := d.Text(); got != want {
		t.Errorf("there is\n%s\nwant\n%s", got, want)
	}
}

func TestAReasonIsOfDaleOnlyIfTheSystemHasItsText(t *testing.T) {
	for _, c := range []struct {
		err  error
		want []string
	}{{syscall.EACCES, nil}, {errors.New("open /home/me"), []string{"open /home/me"}}, {errors.Join(errors.New("me"), syscall.EACCES), []string{"me\n" + syscall.EACCES.Error()}}} {
		if got := outsideOf(Reason(c.err)); !slices.Equal(got, c.want) {
			t.Errorf("of %q, %q is from outside", c.err, got)
		}
	}
}

func TestEachHoleThatIsNeverFromOutsideIsInTheTable(t *testing.T) {
	var all strings.Builder
	for _, e := range table {
		all.WriteString(e.template())
	}
	for name := range neverOutside {
		if !strings.Contains(all.String(), "<"+name+">") {
			t.Errorf("no text has the hole <%s>", name)
		}
	}
}
