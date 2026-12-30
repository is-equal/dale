package main

import (
	"strings"
	"testing"
)

const neededByShip = "task migrate {\n  run act migrate\n}\ntask lint {\n  run act lint\n}\nfunction show {\n  run act show\n}\n"

func TestTheCheckWarnsThatANeededTaskRunsBeforeAQuestionThatWaitsForItsLine(t *testing.T) {
	for name, one := range map[string]struct{ steps, want string }{
		"a print":                         {"needs migrate\nprint \"v2\"\nconfirm \"Go?\"", "tasks.dale:4:1  warning: migrate runs before this question"},
		"a value of a program":            {"needs migrate\nv = run act version\nconfirm \"Go?\"\nrun act ${v}", "tasks.dale:4:1  warning: migrate runs"},
		"the print is above needs":        {"print \"v2\"\nneeds migrate\nconfirm \"Go?\"", "tasks.dale:4:1  warning: migrate runs"},
		"a value from above needs":        {"v = run act version\nneeds migrate\nconfirm \"Go ${v}?\"", "tasks.dale:4:1  warning: migrate runs"},
		"two needs":                       {"needs migrate\nneeds lint\nprint \"v2\"\nconfirm \"Go?\"", "tasks.dale:5:1  warning: migrate and lint run before this question"},
		"needs parallel":                  {"needs parallel {\nmigrate\nlint\n}\nprint \"v2\"\nconfirm \"Go?\"", "tasks.dale:7:1  warning: migrate and lint run"},
		"in an if of the call":            {"param to: a or b\nneeds migrate\nif to is a {\nprint \"v2\"\nconfirm \"Go?\"\n}", "tasks.dale:6:1  warning: migrate runs"},
		"in an else of the call":          {"param to: a or b\nneeds migrate\nprint \"v2\"\nif to is a {\nprint \"a\"\n} else {\nconfirm \"Go?\"\n}", "tasks.dale:8:1  warning: migrate runs"},
		"in an in":                        {"needs migrate\nin \".\" {\nconfirm \"Go?\"\n}", "tasks.dale:4:1  warning: migrate runs"},
		"in a for":                        {"needs migrate\nfor app in [\"web\", \"api\"] {\nconfirm \"Go?\"\nrun act ${app}\n}", "tasks.dale:4:1  warning: migrate runs"},
		"a print above an if of the call": {"param to: a or b\nneeds migrate\nprint \"v2\"\nif to is a {\nconfirm \"Go?\"\n}", "tasks.dale:6:1  warning: migrate runs"},
		"an if of the run that goes on":   {"needs migrate\nif file \"made\" exists {\nprint \"a\"\n}\nconfirm \"Go?\"", "tasks.dale:6:1  warning: migrate runs"},
		"a step only on the other side":   {"param to: a or b\nneeds migrate\nif to is a {\nrun act a\n} else {\nprint \"b\"\nconfirm \"Go?\"\n}", "tasks.dale:8:1  warning: migrate runs"},
		"two questions, only the first":   {"needs migrate\nprint \"v2\"\nconfirm \"Go?\"\nconfirm \"Really?\"", "tasks.dale:4:1  warning: migrate runs"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			output, _ := newStage(t, "task ship {\n"+one.steps+"\n}\n"+neededByShip).perform(0, nil, "--check")
			expectText(t, output, one.want)
			expectText(t, output, "\n  Next: to ask first, write confirm above needs")
			expectText(t, output, "File      ok, 3 tasks, 1 warning\nMachine   ok\n")
		})
	}
}

func TestTheCheckHasNoWarningForAQuestionThatComesInTime(t *testing.T) {
	for name, steps := range map[string]string{
		"the person sees a step first":           "needs migrate\nrun act show\nconfirm \"Go?\"",
		"the person sees a function first":       "needs migrate\nprint \"v2\"\nrun show\nconfirm \"Go?\"",
		"a step in the same in":                  "needs migrate\nin \".\" {\nrun act plan\nconfirm \"Go?\"\nrun act apply\n}",
		"a step on the side of the question":     "param to: a or b\nneeds migrate\nif to is a {\nprint \"a\"\n} else {\nrun act b\nconfirm \"Go?\"\n}",
		"a step in an if above":                  "param to: a or b\nneeds migrate\nprint \"v2\"\nif to is a {\nrun act a\n}\nconfirm \"Go?\"",
		"in the block of a step":                 "needs migrate\nrun act show {\nconfirm \"Go?\"\n}",
		"a quiet step can stop the task":         "needs migrate\nquiet run act test\nconfirm \"Go?\"",
		"a check can stop the task":              "needs migrate\ncheck act {\ntimeout 1s\n}\nconfirm \"Go?\"",
		"the words of the call decide":           "needs migrate\nif @args is [] {\nprint \"all\"\n}\nconfirm \"Go?\"\nrun act ${@args...}",
		"a variable of the top decides":          "env CI: yes or no = yes\ntask ship {\nneeds migrate\nif CI {\nprint \"a\"\n}\nconfirm \"Go?\"\n}",
		"a value from such a variable decides":   "env CI: yes or no = yes\nmode = \"a\" if CI else \"b\"\ntask ship {\nneeds migrate\nif mode is \"a\" {\nprint \"a\"\n}\nconfirm \"Go?\"\n}",
		"only needs above":                       "needs migrate\nconfirm \"Go?\"",
		"a known value":                          "needs migrate\nv = \"2\"\nconfirm \"Go ${v}?\"",
		"confirm above needs":                    "print \"v2\"\nconfirm \"Go?\"\nneeds migrate",
		"no needs":                               "print \"v2\"\nconfirm \"Go?\"",
		"the call decides if it waits":           "param to: a or b\nneeds migrate\nif to is a {\nprint \"v2\"\n}\nconfirm \"Go?\"",
		"the call decides if it comes":           "param to: a or b\nneeds migrate\nif to is a {\nconfirm \"Go?\"\n}",
		"a value of the call":                    "param to: text\nneeds migrate\nv = \"x-${to}\"\nconfirm \"Go ${v}?\"",
		"the person already answered":            "needs migrate\nconfirm \"Go?\"\nrun act show\nconfirm \"Really?\"",
		"the person answered above needs":        "confirm \"Go?\"\nneeds migrate\nrun act show\nconfirm \"Really?\"",
		"it asks about a value from below needs": "needs migrate\nsize = run act size\nconfirm \"Go with ${size}?\"",
		"through another value":                  "needs migrate\nsize = run act size\nlabel = \"${size} MB\"\nconfirm \"Go with ${label}?\"",
		"it asks about the item of a for":        "needs migrate\nfor app in [\"web\", \"api\"] {\nconfirm \"Go with ${app}?\"\n}",
		"it asks about an output":                "needs migrate\nrun act size {\nconfirm \"Go with ${@output}?\"\n}",
		"a result decides if it comes":           "needs migrate\nif file \"made\" exists {\nconfirm \"Go?\"\n}",
		"an on error can end the task before":    "needs migrate\ntag = run act tag {\non error {\nreturn\n}\n}\nconfirm \"Go?\"\nrun act ${tag}",
		"a result can end the task before":       "needs migrate\nif not file \"made\" exists {\nfail \"nothing\"\n}\nconfirm \"Go?\"",
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			file := "task ship {\n" + steps + "\n}"
			if strings.HasPrefix(steps, "env ") {
				file = steps
			}
			output, _ := newStage(t, file+"\n"+neededByShip).perform(0, nil, "--check")
			if strings.Contains(output, "before this question") {
				t.Errorf("dale warns:\n%s", output)
			}
		})
	}
}

// A call counts the same warnings that --check shows.
func TestACallSaysThatItsQuestionHasAWarning(t *testing.T) {
	s := newStage(t, "task ship {\nneeds migrate\nprint \"v2\"\nconfirm \"Go?\"\n}\n"+neededByShip)
	s.joined = true
	output, _ := s.perform(0, nil, "ship", "--confirm")
	expectText(t, output, "1 warning in the tasks of this call")
	if output, _ = s.perform(0, nil, "migrate"); strings.Contains(output, "warning") {
		t.Errorf("migrate has no warning:\n%s", output)
	}
}
