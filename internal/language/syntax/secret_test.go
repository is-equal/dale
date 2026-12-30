package syntax

import (
	"fmt"
	"strings"
	"testing"

	"github.com/is-equal/dale/internal/diagnostic"
)

// valueOf gives the value of the line x = VALUE in a task.
func valueOf(t *testing.T, value string) Expr {
	t.Helper()
	file, problems := Parse("tasks.dale", "task a {\n  c = yes\n  x = "+value+"\n  run act ${x}\n}\n")
	if len(problems) > 0 {
		t.Fatalf("%s: %s", value, problems[0].Message)
	}
	return file.Tasks[0].Body.Steps[1].(*Assign).Value
}

func TestAValueIsWrittenOnlyIfTheFileHasAPartOfItThatIsNotEmpty(t *testing.T) {
	for value, want := range map[string]bool{
		`"abc"`: true, `["a", "b"]`: true, `["${c}", "b"]`: true, `"a" if c else ""`: true,
		`"Bearer ${c}"`: false, `["${c}"]`: false, `[]`: false, `""`: false, `[""]`: false, `c`: false, `yes`: false,
	} {
		if got := IsWritten(valueOf(t, value)); got != want {
			t.Errorf("%s: written is %v, want %v", value, got, want)
		}
	}
}

// The plan and the run find their errors after the check, and their excerpt hides a written secret of the statement too.
func TestAnExcerptOfAnyErrorHidesTheWrittenSecretOfItsStatement(t *testing.T) {
	file, _ := Parse("tasks.dale", "task g {\n  env TOKEN: secret\n  run act\n}\ntask h {\n  run g TOKEN=\"hunter2x\"\n}\n")
	later := diagnostic.New(diagnostic.TaskAsProgram, diagnostic.Place{File: "tasks.dale", Line: 6, Column: 7, Width: 1}, "g")
	if shown := file.Excerpt().Show(later).String(); strings.Contains(shown, "hunter2x") || !strings.Contains(shown, notShown) {
		t.Errorf("the excerpt shows the secret:\n%s", shown)
	}
	other := diagnostic.New(diagnostic.TaskAsProgram, diagnostic.Place{File: "tasks.dale", Line: 3, Column: 7, Width: 3}, "act")
	if shown := file.Excerpt().Show(other).String(); !strings.Contains(shown, "run act") {
		t.Errorf("the excerpt of another statement is not whole:\n%s", shown)
	}
	if shown := (diagnostic.Source{Text: file.Source}).Show(later).String(); strings.Contains(shown, "hunter2x") {
		t.Errorf("a source without its hiding shows the line:\n%s", shown)
	}
}

func TestAWordIsWrittenOnlyIfItHasNoValueInside(t *testing.T) {
	for word, want := range map[string]bool{`abc`: true, `"abc"`: true, `pre${c}`: false, `"${c}"`: false, `""`: false} {
		file, _ := Parse("tasks.dale", "task a {\n  c = yes\n  run act "+word+"\n}\n")
		if got := file.Tasks[0].Body.Steps[1].(*Run).Words[1].IsWritten(); got != want {
			t.Errorf("%s: written is %v, want %v", word, got, want)
		}
	}
}

// joinedCall has two secrets of one statement over three lines that a backslash joins, and a mistake in its last line.
var joinedCall = strings.Join([]string{
	"function f {", "  param s: secret", "  param t: secret", "  run act ${s} ${t}", "}",
	"task a {", `  run f s="A1" ` + backslash, `    t="B2" ` + backslash, "    more on error {", `    print "x"`, "  }",
	"}", "task b {", "  run act 'x'", "}", "",
}, "\n")

const backslash = string(rune(92))

const notShown = "Note: the line is not shown, because it names a secret"

// shownAll gives the text of each problem as the screen shows it, with the line of the file.
func shownAll(file *File, problems []diagnostic.Problem) string {
	texts := diagnostic.Texts(problems, map[string]diagnostic.Source{file.Path: file.Excerpt()})
	var all []string
	for _, text := range texts {
		all = append(all, text.String())
	}
	return strings.Join(all, "\n")
}

// The statement gives one error, which shows no part of its lines. The mistake gives none, because its excerpt or its
// suggestion could show them.
func TestEachSecretOfAStatementOverSeveralLinesHasItsErrorAndTheStatementNoOther(t *testing.T) {
	file, problems := Parse("tasks.dale", joinedCall)
	got := file.WithSecrets(problems)
	if len(got) != 2 || got[0].ID != diagnostic.BadDefault || got[1].ID != diagnostic.SingleQuote {
		t.Fatalf("want the secret and the error of the other task, got %v", got)
	}
	if shown := shownAll(file, got); strings.Contains(shown, "A1") || strings.Contains(shown, "B2") {
		t.Errorf("a secret is shown:\n%s", shown)
	}
}

// longSecret has a text of three quotes with a bad escape in it.
var longSecret = strings.Join([]string{
	"task a {", `  x: secret = """`, "    K3Y " + backslash + "q", "    V4L", `    """`, "  run act ${x}", "}", "",
}, "\n")

func TestATextOfThreeQuotesHidesEachOfItsLines(t *testing.T) {
	file, problems := Parse("tasks.dale", longSecret)
	got := file.WithSecrets(problems)
	if len(got) != 1 || got[0].ID != diagnostic.BadEscape {
		t.Fatalf("want only the error of the escape, got %v", got)
	}
	if shown := shownAll(file, got); strings.Contains(shown, "K3Y") || strings.Contains(shown, "V4L") || !strings.Contains(shown, notShown) {
		t.Errorf("a line of the text is shown:\n%s", shown)
	}
}

// The parser does not know where a text without its closing quote ends, so its error shows no part of the line.
func TestAnErrorOfAValueWithoutItsClosingQuoteShowsNoPartOfTheLine(t *testing.T) {
	source := strings.Join([]string{"function f {", "  param s: secret", "  run act ${s}", "}", "task a {", "  run f s=" + quote + "K3Y V4L", "}", ""}, "\n")
	file, problems := Parse("tasks.dale", source)
	got := file.WithSecrets(problems)
	if len(got) != 1 {
		t.Fatalf("want one error, got %v", got)
	}
	if shown := shownAll(file, got); strings.Contains(shown, "K3Y") || strings.Contains(shown, "V4L") || !strings.Contains(shown, notShown) {
		t.Errorf("the error shows the line:\n%s", shown)
	}
}

// Item 9 of section 2.5: the error of a written secret has its own message and cause, and no line.
func TestTheErrorOfAWrittenSecretShowsNoLine(t *testing.T) {
	file, problems := Parse("tasks.dale", "task a {\n  token: secret = \"abc\"\n  run act ${token}\n}\n")
	shown := shownAll(file, file.WithSecrets(problems))
	want := "tasks.dale:2:19  error: a secret has no written value\n  Cause: it would keep the secret in the file\n  " + notShown
	if shown != want {
		t.Errorf("got:\n%s\nwant:\n%s", shown, want)
	}
}

// Item 10 of section 2.5: in a statement that the parser could not read and that names a secret, the error keeps only the
// words of dale.
func TestAnErrorInAStatementThatTouchesASecretShowsNoPartOfTheLine(t *testing.T) {
	source := "function f {\n  param token: secret\n  run act ${token}\n}\ntask a {\n  rn f token=\"hunter2x\"\n}\n"
	file, problems := Parse("tasks.dale", source)
	shown := shownAll(file, file.WithSecrets(problems))
	if strings.Contains(shown, "hunter2x") || strings.Contains(shown, "rn f") || !strings.Contains(shown, "error: *** is not a step") ||
		!strings.Contains(shown, notShown) {
		t.Errorf("the error shows the line:\n%s", shown)
	}
}

// Item 10 of section 2.5: a word that dale wrote stays, also in a statement that names a secret, and each word that the
// error copies from the file becomes ***, also a word that is a keyword in another place.
func TestAnErrorInAStatementThatTouchesASecretKeepsTheWordsOfDale(t *testing.T) {
	const list = "task a {\n  xs: list of secret = []\n  %s\n  run act ${xs...}\n}\n"
	for name, one := range map[string]struct{ source, want string }{
		"on error after a statement": {"task a {\n  x: secret = \"K3YVAL\" on error { print \"x\" }\n  run act ${x}\n}\n",
			"error: on is not expected here"},
		"default as a word": {"function f {\n  param token: secret default \"K3YVAL\"\n  run act ${token}\n}\ntask a {\n  run f\n}\n",
			"error: default is not expected here"},
		"a wrong action of a list":     {fmt.Sprintf(list, "list xs append \"K3YVAL\""), "error: *** is not an action of list"},
		"an action without its family": {fmt.Sprintf(list, "xs add \"K3YVAL\""), "error: *** needs list before ***"},
		"a block that never closes":    {"task a {\n  x: secret = run act {\n    timeout 5s\n", "error: the block of line 2 has no }"},
		"param as the first word of the file": {"param token: secret = \"K3YVAL\"\ntask a {\n  run act\n}\n",
			"error: *** is not expected here"},
	} {
		t.Run(name, func(t *testing.T) {
			file, problems := Parse("tasks.dale", one.source)
			shown := shownAll(file, file.WithSecrets(problems))
			if strings.Contains(shown, "K3YVAL") || !strings.Contains(shown, one.want) || !strings.Contains(shown, notShown) {
				t.Errorf("want %q, got:\n%s", one.want, shown)
			}
		})
	}
}

func TestAnErrorInAStatementThatTouchesNoSecretKeepsItsLine(t *testing.T) {
	file, problems := Parse("tasks.dale", "task a {\n  rn act --name=x\n}\n")
	before, after := shownAll(file, problems), shownAll(file, file.WithSecrets(problems))
	if after != before || !strings.Contains(after, "rn act --name=x") || strings.Contains(after, "Note:") {
		t.Errorf("the error changed:\n%s\nwas:\n%s", after, before)
	}
}

const quote = string(rune(34))

// A name is a secret only from its declaration on, so a text that it held before is no secret.
func TestANameIsASecretOnlyBelowItsDeclaration(t *testing.T) {
	file, _ := Parse("tasks.dale", strings.Join([]string{"x = " + quote + "a" + quote, "x: secret = " + quote + "K3YVAL" + quote, "task a {", "  run act ${x}", "}", ""}, "\n"))
	if len(file.Secrets) != 1 || file.Secrets[0].At.Line != 2 {
		t.Errorf("want only the secret of line 2, got %v", file.Secrets)
	}
}

// A value that the parser read whole holds only what it says: the path of a file or the words of a program are no secret.
func TestAValueThatTheParserReadWholeIsNoWrittenSecret(t *testing.T) {
	// The words of a program are no value, also with an error.
	for _, value := range []string{"file " + quote + "token.txt" + quote + " read", "run act " + quote + "x" + quote, "run act 'y'"} {
		file, _ := Parse("tasks.dale", strings.Join([]string{"task a {", "  t: secret = " + value, "  run act ${t}", "}", ""}, "\n"))
		if len(file.Secrets) > 0 {
			t.Errorf("%s: want no secret, got %v", value, file.Secrets)
		}
	}
}
