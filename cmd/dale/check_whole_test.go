package main

import (
	"strings"
	"testing"
)

func TestAValueThatIsSurelyWrongDoesNotHideTheOtherProblems(t *testing.T) {
	s := newStage(t, "task a {\n  api_key = run act mint\n  run act ${api_key}\n}\ntask b {\n  x = text @system extract /foo/\n  print x\n}\ntask c {\n  run nope-prog\n}\n")
	s.joined = true
	output, _ := s.perform(2, nil, "--check")
	at := 0
	for _, want := range []string{
		"File      1 problem, 1 warning\nMachine   1 problem\n",
		"error: nope-prog is not installed\n    Cause: c uses it\n",
		"tasks.dale:2:3  warning: api_key has the type text",
		"tasks.dale:6:7  error: nothing to extract from @system\n",
	} {
		next := strings.Index(output[at:], want)
		if next < 0 {
			t.Fatalf("want %q after the ones above it:\n%s", want, output)
		}
		at += next
	}
}

func TestTheProblemsThatOnlyThePlanFindsHaveTheOrderOfTheFile(t *testing.T) {
	output, _ := newStage(t, "task a {\n  print \"a\"\n  run b\n}\ntask b {\n  x = text @system extract /foo/\n  print x\n}\n").perform(2, nil, "--check")
	first, second := strings.Index(output, "tasks.dale:3:7  error: b is a task"), strings.Index(output, "tasks.dale:6:7  error: nothing to extract")
	if first < 0 || second < first || !strings.Contains(output, "File      2 problems\n") {
		t.Errorf("want both in the order of the file:\n%s", output)
	}
}

// --check says needs only if the call of the task stops before its first step without the variable.
func TestTheCheckSaysThatATaskNeedsAVariableOnlyIfItsLineSurelyRuns(t *testing.T) {
	for name, one := range map[string]struct {
		steps string
		sure  bool
	}{
		"a call":                           {"run f", true},
		"a call for a name":                {"x = run h\nprint x", true},
		"a call of a call":                 {"run g", true},
		"a call in an in":                  {"in \".\" {\nrun f\n}", true},
		"a call in an on exit":             {"on exit {\nrun f\n}\nrun act end", true},
		"a call in the block of a command": {"run act {\nrun f\n}", true},
		"a call with an on error":          {"run f {\non error {\nrun act\n}\n}", true},
		"a call below an if with a fail":   {"if file \"x\" exists {\nfail \"no\"\n}\nrun f", true},
		"a call below a returning one":     {"run early\nrun f", true},
		"a call in an if and a sure one":   {"if file \"x\" exists {\nrun f\n}\nrun f", true},
		"a call in an if":                  {"if file \"x\" exists {\nrun f\n}", false},
		"a call in an on error":            {"run act {\non error {\nrun f\n}\n}", false},
		"a call below a return":            {"if file \"x\" exists {\nreturn\n}\nrun f", false},
		"a call in a for":                  {"for x in folder \".\" glob \"*.none\" {\nprint x\nrun f\n}", false},
		"a call in a function below an if": {"run early", false},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s := newStage(t, "task a {\n"+one.steps+"\n}\nfunction f {\nenv QZ: text\nrun act ${QZ}\n}\nfunction g {\nrun f\n}\nfunction h {\nrun f\nreturn \"x\"\n}\n"+
				"function early {\nif file \"x\" exists {\nreturn\n}\nif file \"y\" exists {\nrun f\n}\n}\n")
			output, _ := s.perform(0, nil, "--check")
			want := "Cause: a may need it, and it has no default\n"
			if one.sure {
				want = "Cause: a needs it, and it has no default\n"
				output, order := s.perform(2, nil, "a") // the call says the same
				expectOrder(t, order)
				expectText(t, output, "error: a needs the environment variable QZ\n")
			}
			expectText(t, output, want)
		})
	}
	output, _ := newStage(t, "task a {\nrun f\n}\ntask b {\nif file \"x\" exists {\nrun f\n}\n}\nfunction f {\nenv QZ: text\nrun act ${QZ}\n}\n").perform(0, nil, "--check")
	expectText(t, output, "Cause: a needs it, b may need it, and it has no default\n")
}
