//go:build unix

package main

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/x/ansi"
)

// ctrlCKey is an answer that presses the key.
const ctrlCKey = "^C"

// converse runs dale in a terminal and answers its questions in order. The trace has the words of each act, and ? for
// each question. The act make creates the file made, and the act yes gives an output.
func (s *stage) converse(code int, answers []string, args ...string) (output string, trace []string) {
	s.t.Helper()
	made := filepath.Join(s.folder, "made")
	if err := os.RemoveAll(made); err != nil {
		s.t.Fatal(err)
	}
	c, keyboard := s.startInTerminal(args...)
	var heard strings.Builder
	asked := 0
	for {
		select {
		case r := <-s.began:
			trace = append(trace, r.words)
			if r.words == "make" {
				if err := os.WriteFile(made, nil, 0o600); err != nil {
					s.t.Fatal(err)
				}
			}
			r.end(0, map[bool]string{true: "yes\n"}[r.words == "yes"])
		case more := <-c.heard:
			heard.WriteString(more)
			if strings.Count(ansi.Strip(heard.String()), "Continue? [y/N]") == asked {
				continue
			}
			trace = append(trace, "?")
			if asked == len(answers) {
				s.t.Fatalf("dale asks too much:\n%s", heard.String())
			}
			if answers[asked] == ctrlCKey {
				press(s.t, keyboard)
			} else if _, err := keyboard.WriteString(answers[asked] + "\n"); err != nil {
				s.t.Fatal(err)
			}
			asked++
		case <-c.ended:
			return ansi.Strip(s.expect(c, code)), trace
		case <-time.After(30 * time.Second):
			s.t.Fatalf("dale did not end:\n%s", heard.String())
		}
	}
}

func TestOnlyAYesOfThePersonApprovesTheCall(t *testing.T) {
	s := newStage(t, "task t {\n  confirm \"Go?\"\n  run act\n}\n")
	for answer, approves := range map[string]bool{"y": true, "Y": true, "yes": true, "": false, "n": false, "yep": false} {
		if approves {
			_, trace := s.converse(0, []string{answer}, "t")
			expectOrder(t, trace, "?", "")
			continue
		}
		output, trace := s.converse(1, []string{answer}, "t")
		expectOrder(t, trace, "?")
		expectText(t, output, "error: nothing was run\n  Cause: the answer was not yes\n")
	}
}

func TestACtrlCBeforeOrDuringTheQuestionEndsTheCallAndRunsNothing(t *testing.T) {
	s := newStage(t, confirmFile)
	c := s.start("publish", "--confirm")
	s.next()
	if err := c.cmd.Process.Signal(os.Interrupt); err != nil {
		t.Fatal(err)
	}
	s.expect(c, interruptedCode)

	_, trace := s.converse(interruptedCode, []string{ctrlCKey}, "publish")
	expectOrder(t, trace, "version", "?")

	output, trace := newStage(t, "task t {\n  confirm \"Go?\"\n  run act\n}\n").converse(interruptedCode, []string{ctrlCKey}, "t")
	expectOrder(t, trace, "?")
	if strings.Contains(output, "the answer was not yes") {
		t.Errorf("a Ctrl-C at the question of the start counts as a no:\n%s", output)
	}
}

const tasksBAndC = "\ntask b {\n  run act make\n}\ntask c {\n  run act c\n}\n"

func TestAQuestionComesAtItsLineOrAtTheStart(t *testing.T) {
	for name, one := range map[string]struct {
		steps string
		args  string
		want  string // the trace of a person who says yes
	}{
		"alone":                              {steps: "confirm \"Go?\"\nrun act end", want: "? end"},
		"below needs":                        {steps: "needs b\nconfirm \"Go?\"\nrun act end", want: "? make end"},
		"below known lines":                  {steps: "needs b\nv = \"x\"\nenv X = v\nconfirm \"Go ${v}?\"\nrun act end", want: "? make end"},
		"in a known if":                      {steps: "param go: yes or no\nneeds b\nif go {\nconfirm \"Go?\"\n}\nrun act end", args: "--go=yes", want: "? make end"},
		"in a known if that is a no":         {steps: "param go: yes or no\nneeds b\nif go {\nconfirm \"Go?\"\n}\nrun act end", args: "--go=no", want: "make end"},
		"in an if that one part decides":     {steps: "param go: yes or no\nneeds b\nif go or file \"none\" exists {\nconfirm \"Go?\"\n}\nrun act end", args: "--go=yes", want: "? make end"},
		"two at the start":                   {steps: "needs b\nconfirm \"Go?\"\nconfirm \"Sure?\"\nrun act end", want: "? make end"},
		"below a value of a program":         {steps: "tag = run act yes\nconfirm \"Go ${tag}?\"\nneeds b\nrun act end", want: "yes ? make end"},
		"below needs and a value":            {steps: "needs b\ntag = run act yes\nconfirm \"Go ${tag}?\"\nrun act end", want: "make yes ? end"},
		"in an if about what a need made":    {steps: "needs b\nmade = file \"made\" exists\nif made {\nconfirm \"Go?\"\n}\nrun act end", want: "make ? end"},
		"below a print":                      {steps: "needs b\nprint \"careful\"\nconfirm \"Go?\"\nrun act end", want: "make ? end"},
		"below a return that did not run":    {steps: "if file \"none\" exists {\nreturn\n}\nneeds b\nconfirm \"Go?\"\nrun act end", want: "make ? end"},
		"below a return that ran":            {steps: "if not file \"none\" exists {\nreturn\n}\nneeds b\nconfirm \"Go?\"\nrun act end", want: ""},
		"below a known return":               {steps: "param stop: yes or no = yes\nif stop {\nreturn\n}\nneeds b\nconfirm \"Go?\"\nrun act end", want: ""},
		"between two needs":                  {steps: "needs b\ntag = run act yes\nconfirm \"Go ${tag}?\"\nneeds c\nrun act end", want: "make yes ? c end"},
		"between two steps of an in":         {steps: "in \".\" {\nrun act plan\nconfirm \"Go?\"\nrun act apply\n}", want: "plan ? apply"},
		"in the block of a command":          {steps: "run act plan {\nconfirm \"Go?\"\nrun act apply\n}", want: "plan ? apply"},
		"for each item":                      {steps: "for x in [\"one\", \"two\"] {\nconfirm \"Go ${x}?\"\nrun act ${x}\n}", want: "? one ? two"},
		"in a needed task":                   {steps: "needs c\nneeds ask\nrun act end", want: "? c asked end"},
		"in a needed task, below a value":    {steps: "tag = run act yes\nprint tag\nneeds ask\nrun act end", want: "yes ? asked end"},
		"in a task that two others need":     {steps: "needs late\nneeds ask\nrun act end", want: "yes ? asked end"},
		"in a needed task that needs others": {steps: "needs version\nrun act end", want: "yes ? make end"},
		"in a function":                      {steps: "needs b\nrun ship to=eu\nrun act end", want: "? make shipped end"},
		"in a function below a step":         {steps: "run act one\nrun ship to=eu\nrun act end", want: "one ? shipped end"},
		"in a function that another calls":   {steps: "needs b\nrun deploy\nrun act end", want: "? make shipped end"},
		"in a function that gives a value":   {steps: "x = run chosen\nneeds b\nrun act ${x}", want: "? make picked"},
		"below a step of a function":         {steps: "run plans\nrun act end", want: "plan ? end"},
		"two in a function":                  {steps: "needs b\nrun twice\nrun act end", want: "? make shipped end"},
		"in a function with an on error":     {steps: "needs b\nrun ship to=eu {\non error {\nrun act never\n}\n}\nrun act end", want: "? make shipped end"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s := newStage(t, "task a {\n"+one.steps+"\n}\n"+tasksBAndC+
				"task ask {\nconfirm \"Asks?\"\nrun act asked\n}\n"+
				"task late {\ntag = run act yes\nprint tag\nneeds ask\n}\n"+
				"task version {\ntag = run act yes\nconfirm \"${tag}?\"\nneeds b\n}\n"+
				"function ship {\nparam to: text\nconfirm \"To ${to}?\"\nrun act shipped\n}\n"+
				"function deploy {\nrun ship to=us\n}\n"+
				"function twice {\nconfirm \"Go?\"\nto = \"eu\"\nconfirm \"Sure?\"\nrun act shipped\nprint to\n}\n"+
				"function chosen {\nconfirm \"Pick?\"\nreturn \"picked\"\n}\n"+
				"function plans {\nrun act plan\nconfirm \"Apply?\"\n}\n")
			answers := slices.Repeat([]string{"y"}, strings.Count(one.want, "?"))
			args := append([]string{"a"}, strings.Fields(one.args)...)
			_, trace := s.converse(0, answers, args...)
			expectOrder(t, trace, strings.Fields(one.want)...)

			// The dry run says asks for a question that comes in every run, and may ask for the others.
			plan, _ := s.perform(0, nil, append(args, "--dry-run")...)
			if asks := strings.Contains(plan, "asks \"") || strings.Contains(plan, "may ask \""); asks != (len(answers) > 0) && !strings.Contains(name, "that ran") {
				t.Errorf("dale asks: %v, and the dry run says\n%s", len(answers) > 0, plan)
			}
			atStart := strings.HasPrefix(one.want, "?") && !strings.HasPrefix(name, "for")
			if inTitle := strings.Contains(plan, "   asks \"") && !strings.Contains(plan, "      asks \""); inTitle != atStart {
				t.Errorf("the question is at the start: %v, and the dry run says\n%s", atStart, plan)
			}
		})
	}
}

func TestNothingBelowAQuestionRunsWithoutAYes(t *testing.T) {
	for name, one := range map[string]struct{ steps, above string }{
		"in the body":               {"run act above\nconfirm \"Go?\"\nrun act below", "above"},
		"in an if":                  {"run act above\nif not file \"none\" exists {\nconfirm \"Go?\"\nrun act below\n}\nrun act below", "above"},
		"in a for":                  {"for x in [\"one\", \"two\"] {\nrun act above\nconfirm \"Go ${x}?\"\nrun act below\n}\nrun act below", "above"},
		"in an in":                  {"in \".\" {\nrun act above\nconfirm \"Go?\"\nrun act below\n}\nrun act below", "above"},
		"in the block of a command": {"run act above {\non error {\nrun act never\n}\nconfirm \"Go?\"\nrun act below\n}\nrun act below", "above"},
		"above needs":               {"v = run act above\nprint v\nconfirm \"Go?\"\nneeds c\nrun act below", "above"},
		"in a function":             {"run f\nrun act below", "above"},
		"in a function with an on error": {
			"run f {\non error {\nrun act below\n}\nrun act below\n}\nrun act below", "above",
		},
		"in a function that gives a value": {"x = run g {\non error {\nx = \"below\"\n}\n}\nrun act ${x}", "above"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s := newStage(t, "task a {\n"+one.steps+"\n}\n"+tasksBAndC+
				"function f {\nrun act above\nconfirm \"Go?\"\nrun act below\n}\nfunction g {\nrun f\nreturn \"below\"\n}\n")
			_, trace := s.converse(1, []string{"n"}, "a")
			expectOrder(t, trace, one.above, "?")
			_, trace = s.converse(interruptedCode, []string{ctrlCKey}, "a")
			expectOrder(t, trace, one.above, "?")
			output, order := s.perform(2, nil, "a")
			if len(order) > 0 && !slices.Equal(order, []string{one.above}) {
				t.Errorf("without a person, %q ran", order)
			}
			expectText(t, output, "a needs a person to confirm it")
		})
	}
}

func TestANoInTheMiddleStopsTheTaskAndRunsItsOnExit(t *testing.T) {
	s := newStage(t, "task a {\n  on exit {\n    run act cleanup\n  }\n  for x in [\"one\", \"two\", \"three\"] {\n    confirm \"Go ${x}?\"\n    run act ${x}\n  }\n}\n")
	output, trace := s.converse(1, []string{"y", "n"}, "a")
	expectOrder(t, trace, "?", "one", "?", "cleanup")
	expectText(t, output, "tasks.dale:6:5  error: a stopped at this question\n  Cause: the answer was not yes, and other steps already ran\n")
	expectText(t, output, "On exit: done")

	_, trace = s.converse(interruptedCode, []string{"y", ctrlCKey}, "a")
	expectOrder(t, trace, "?", "one", "?", "cleanup")

	_, trace = s.converse(1, []string{"n"}, "a")
	expectOrder(t, trace, "?", "cleanup")
}

func TestANoAtItsLineSaysIfOtherStepsRan(t *testing.T) {
	const onlyValues, others = "  Cause: the answer was not yes\n", "  Cause: the answer was not yes, and other steps already ran\n"
	for steps, want := range map[string]string{
		"tag = run act yes\nconfirm \"Go ${tag}?\"":             onlyValues,
		"tag = run tag-of\nconfirm \"Go ${tag}?\"":              others,
		"in \".\" {\ntag = run act yes\nconfirm \"${tag}?\"\n}": others,
		"needs c\ntag = run act yes\nconfirm \"Go ${tag}?\"":    others,
	} {
		s := newStage(t, "task a {\n"+steps+"\n}\n"+tasksBAndC+"function tag-of {\nrun act fetch\nreturn \"v1\"\n}\n")
		output, _ := s.converse(1, []string{"n"}, "a")
		expectText(t, output, "error: a stopped at this question\n"+want)
		if hasPlan := strings.Contains(output, "Plan\n"); hasPlan != (want == onlyValues) {
			t.Errorf("the question has the plan: %v\n%s", hasPlan, output)
		}
	}
}

// The question of a comes while the program of b runs, so a no cannot say that nothing was run.
func TestTheTaskBesideAQuestionGoesOnAfterANo(t *testing.T) {
	s := newStage(t, "task all {\n  needs parallel {\n    a\n    b\n  }\n  run act never\n}\ntask a {\n  print \"careful\"\n  confirm \"Go?\"\n  run act never\n}\ntask b {\n  run act b\n  run act after\n}\n")
	c, keyboard := s.startInTerminal("all")
	b := s.next()
	s.await(c, "Continue?")
	if _, err := keyboard.WriteString("n\n"); err != nil {
		t.Fatal(err)
	}
	b.end(0, "")
	after := s.next()
	expectOrder(t, []string{b.words, after.words}, "b", "after")
	after.end(0, "")
	output := ansi.Strip(s.expect(c, 1))
	expectText(t, output, "error: a stopped at this question")
	expectText(t, output, "b    done")
	expectText(t, output, "all  failed   because a failed")
	if len(s.began) > 0 {
		t.Errorf("%s began after the no", s.next().words)
	}
}
