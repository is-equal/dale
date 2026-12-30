package main

import (
	"strings"
	"testing"
)

// endsNothing has lines whose END is in a side that surely does not run with --target=prod.
var endsNothing = map[string]string{
	"in the other side":         "if target is dev {\nEND\n}",
	"in the side without it":    "if target is dev {\nEND\n} else {\nprint \"on\"\n}",
	"in an if of an if":         "if target is prod {\nif target is dev {\nEND\n}\n}",
	"in an in":                  "in \".\" {\nif target is dev {\nEND\n}\n}",
	"in a for":                  "for x in [\"a\", \"b\"] {\nprint x\nif target is dev {\nEND\n}\n}",
	"in a for without items":    "for x in none {\nprint x\nEND\n}",
	"in the block of a command": "run act above {\nif target is dev {\nEND\n}\n}",
	"with a value of the lines": "if target is prod {\nplace = \"a\"\nif place is \"b\" {\nEND\n}\n}",
}

func TestTheCallStopsBeforeTheStartIfNoLineAboveAWrongOneCanEndTheTask(t *testing.T) {
	for name, above := range endsNothing {
		for _, end := range []string{"return", `fail "stops"`} {
			for step, want := range map[string]string{
				"run act {\nstdin file \"gone\"\n}": "gone does not exist",
				"run choose kind=${v}":              `"gone" is not a value of param kind`,
			} {
				if name == "in the block of a command" && strings.Contains(step, "stdin") {
					continue // the program above can make the file
				}
				t.Run(name+", "+end+", "+want, func(t *testing.T) {
					t.Parallel()
					s := newStage(t, "none: list of text = []\nv = \"gone\"\ntask a {\nparam target: dev or prod\nprint \"began\"\n"+strings.ReplaceAll(above, "END", end)+"\n"+step+"\n}\n"+choose)
					output, order := s.perform(2, nil, "a", "--target=prod")
					expectOrder(t, order)
					expectText(t, output, want)
					if strings.Contains(output, "began") {
						t.Errorf("the error comes only at its line:\n%s", output)
					}
				})
			}
		}
	}
}

// The wrong line never runs, or only the run knows whether it does, so the plan does not refuse the call.
func TestTheCallGoesOnIfALineAboveAWrongOneEndsTheTask(t *testing.T) {
	for name, above := range map[string]string{
		"surely":               "if target is dev {\nreturn\n}",
		"surely, in an in":     "in \".\" {\nif target is dev {\nreturn\n}\n}",
		"surely, in a for":     "for x in [\"a\"] {\nprint x\nif target is dev {\nreturn\n}\n}",
		"only the run knows":   "if not file \"gone\" exists {\nreturn\n}",
		"it can, in a for":     "for x in folder \".\" glob \"*.dale\" {\nprint x\nreturn\n}",
		"it can, in an if":     "if target is dev {\nif not file \"gone\" exists {\nreturn\n}\n}",
		"in the else of an if": "if target is prod {\nprint \"on\"\n} else {\nreturn\n}",
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s := newStage(t, "task a {\nparam target: dev or prod\nrun act one\n"+above+"\nrun act {\nstdin file \"gone\"\n}\n}\n")
			_, order := s.perform(0, nil, "a", "--target=dev")
			expectOrder(t, order, "one")
		})
	}
}
