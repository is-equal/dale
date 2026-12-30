package terminal

import (
	"io"
	"strings"
	"testing"
	"time"

	"github.com/is-equal/dale/internal/diagnostic"
)

const late = "abc123"

// lateValue is a value from outside between words of dale.
func lateValue() diagnostic.Text { return diagnostic.Say("it is <value>", outside(late)) }

// write makes the program of a task write its lines.
func write(s Screen, task string, kind StepKind, text string) *Output {
	o := s.Program(Program{Task: task, Name: diagnostic.FromFile("login"), Kind: kind})
	o.Write(Stdout, []byte(text))
	return o
}

// A task can mark the output of another task as a secret while dale still keeps this output.
func TestATextThatDaleKeepsHidesASecretThatItLearnsBeforeItWritesTheText(t *testing.T) {
	const line = "it is " + late + "\n"
	for name, c := range map[string]struct {
		before func(r *plainRun) (after func())
		want   string
	}{
		"a hidden output": {func(r *plainRun) func() {
			o := write(r, "a", Hidden, line)
			return func() { o.Close(true) }
		}, "it is ***"},
		"a hidden output on the disk": {func(r *plainRun) func() {
			o := write(r, "b", Hidden, strings.Repeat(line, maxKept/len(line)+10))
			if o.kept.file == nil {
				t.Fatal("the output is not in a file")
			}
			return func() { o.Close(true) }
		}, "it is ***"},
		"the end of a parallel task that failed": {func(r *plainRun) func() {
			write(r, "a", Hidden, line).Close(true)
			return func() {}
		}, "  it is ***"},
		"the error of a parallel task": {func(r *plainRun) func() {
			r.TaskError("a", lateValue())
			return func() {}
		}, "it is ***"},
		"a failure that the file handles": {func(r *plainRun) func() {
			write(r, "a", Hidden, line).Close(true)
			return func() { r.Handling("a", 0); r.Handled("a", 0, 1) }
		}, "it is ***"},
		"a failure whose on error fails": {func(r *plainRun) func() {
			write(r, "a", Hidden, line).Close(true)
			r.Handling("a", 0)
			return func() {}
		}, "Output of login, from a\n  it is ***"},
	} {
		t.Run(name, func(t *testing.T) {
			r := startPlain("a", "b")
			r.dev.out = r.err
			r.Update(parallel(running("a", Hidden)))
			after := c.before(r)
			r.Hide(late)
			r.err.Reset()
			after()
			r.Close()
			expectInOrder(t, r.err.String(), c.want)
			expectNone(t, r.err.String(), late)
		})
	}
}

func TestTheRepeatedEndOfAVisibleOutputHidesASecretThatDaleLearnsLate(t *testing.T) {
	r := startPlain("a", "b")
	r.Update(parallel(running("a", Named)))
	o := write(r, "a", Named, "10%\r99% "+late+"\n")
	r.Hide(late)
	o.Close(true)
	r.Close()
	if !strings.Contains(r.err.String(), "\n  10%\r99% ***\n") {
		t.Errorf("there is %q", r.err)
	}
	expectNone(t, r.err.String(), late)
}

// The person thinks, the other tasks go on, and one of them marks a value that already waits for the screen.
func TestTheLinesThatWaitForAnAnswerHideASecretThatDaleLearnsMeanwhile(t *testing.T) {
	for name, say := range map[string]func(r *plainRun){
		"a line of a program":     func(r *plainRun) { write(r, "b", Named, "it is "+late+"\n") },
		"print":                   func(r *plainRun) { r.PrintText(Stdout, "b", lateValue()) },
		"a note":                  func(r *plainRun) { r.Note(diagnostic.Say("first\n<text>", lateValue())) },
		"an error":                func(r *plainRun) { r.Error(lateValue()) },
		"a search without a file": func(r *plainRun) { r.NoFiles("b", lateValue()) },
		"a header of an item": func(r *plainRun) {
			task := parallel(running("b", Printing))
			task.Item = Item{Text: lateValue(), Number: 1, Total: 2}
			r.Update(task)
		},
		"a check that worked": func(r *plainRun) {
			task := parallel(running("b", Named))
			task.Step.FailedTries, task.Step.LastTry = 1, Failure{Command: lateValue(), Reason: diagnostic.Say("exit code 7")}
			r.Update(task)
		},
	} {
		t.Run(name, func(t *testing.T) {
			r := startPlain("a", "b")
			r.dev.out = r.err
			keyboard, person := io.Pipe()
			r.dev.asks, r.dev.in = true, keyboard
			answered := make(chan error, 1)
			go func() {
				_, err := r.Ask(t.Context(), outside("Continue? "))
				answered <- err
			}()
			_, _ = person.Write([]byte("y")) // it ends when Ask reads it
			say(r)
			// The short secret is also in the words of dale, which stay.
			r.Hide(late, "i")
			_, _ = person.Write([]byte("\n"))
			if err := <-answered; err != nil {
				t.Fatal(err)
			}
			want := "it is ***"
			if name == "a line of a program" {
				want = "***t ***s ***"
			}
			expectInOrder(t, r.err.String(), "Continue?", want)
			expectNone(t, r.err.String(), late)
		})
	}
}

func TestTheLiveScreenHidesASecretThatDaleLearnsBeforeTheNextTurn(t *testing.T) {
	r := startLive(t, 80, "a")
	r.Update(running("a", Named))
	write(r, "a", Named, "it is "+late+"\nit is still "+late)
	r.Hide(late)
	expectInOrder(t, r.after(time.Second), "a | it is ***", "a | it is still ***")
	expectNone(t, r.term.bytes(), late)
}

func TestAMaskedLineStaysTheSameWhenDaleLearnsAnotherSecret(t *testing.T) {
	r := startPlain("a", "b")
	r.Hide("s3cret-tok3n")
	o := write(r, "a", Hidden, "\x1b[31ms3cret-tok3n\x1b[m of 3 \x1b]8;;https://a.b/s3cret-tok3n\x1b\\link\x1b]8;;\x1b\\\n")
	kept := strings.Trim(string(o.kept.text), "\x00")
	r.Hide("another", "*")
	o.Close(true)
	if got := r.out.String(); got != kept || strings.Count(got, maskText) != 2 {
		t.Errorf("there is %q, and before the second secret %q", got, kept)
	}
}

// Each text of a screen comes twice: in one run dale knows the secret from the start, and in the other it learns it while
// a question holds all of them.
func FuzzASecretThatDaleLearnsWhileTheLinesWaitIsHiddenToo(f *testing.F) {
	f.Add("token abcabcd end", "abcd")
	f.Add("ab\x1b[Kcd\x1b[1mab\x1b[mcd", "abcd")
	f.Add("a\x1b[31m1\x1b[m \x9b1m1 \\x1b[1m", "1")
	f.Add("a\"b \\\" \\u202e", "\"")
	f.Add("it is e", "e")
	f.Fuzz(func(t *testing.T, text, secret string) {
		if secret = strings.TrimSpace(secret); secret == "" || strings.ContainsAny(secret, "*{[\n") || strings.ContainsFunc(secret, isSign) {
			return
		}
		text = strings.ReplaceAll(text, "\n", " ")
		withSecret := func(isLate bool) string {
			r := startPlain("a", "b")
			r.dev.out = r.err
			if !isLate {
				r.Hide(secret)
			}
			r.mu.Lock()
			r.asking = true
			r.mu.Unlock()
			write(r, "", Serving, text+"\n")
			r.PrintText(Stdout, "", outside(text))
			r.Note(outside(text))
			r.Hide(secret)
			r.mu.Lock()
			r.asking = false
			r.flush()
			r.mu.Unlock()
			return r.err.String()
		}
		// A code that stays, such as a color, can have the letters of the secret.
		if early, seen := withSecret(false), withSecret(true); strings.Count(seen, secret) > strings.Count(early, secret) {
			t.Fatalf("%q with the late secret %q gives %q, and with an early one %q", text, secret, seen, early)
		}
	})
}
