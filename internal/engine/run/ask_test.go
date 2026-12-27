package run_test

import (
	"context"
	"strings"
	"sync"
	"testing"

	"github.com/is-equal/dale/internal/diagnostic"
	"github.com/is-equal/dale/internal/engine/run"
	"github.com/is-equal/dale/internal/terminal"
)

// person answers one question at a time, as the real screen does. After the last answer, each one is a yes.
type person struct {
	terminal.Screen
	mu      sync.Mutex
	answers []string
	heard   []string
}

func (*person) CanAsk() bool { return true }

func (p *person) Ask(_ context.Context, question diagnostic.Text) (string, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.heard = append(p.heard, question.String())
	if len(p.answers) == 0 {
		return "y", nil
	}
	answer := p.answers[0]
	p.answers = p.answers[1:]
	return answer, nil
}

func converse(t *testing.T, source string, answers ...string) (code int, text string, questions []string) {
	t.Helper()
	p := &person{answers: answers}
	code, text = runWith(t, source, func(o *run.Options) { p.Screen, o.Screen, o.Programs = o.Screen, p, refusing{} })
	return code, text, p.heard
}

const twoShips = `
task goal {
  needs parallel {
    ship to=staging
    ship to=production
  }
}
task ship {
  param to: text
  tag = run go
  confirm "Go${tag}?"
  run go ${to}
}
`

func TestAQuestionAtItsLineNamesItsTaskIfTheCallHasSeveral(t *testing.T) {
	_, _, questions := converse(t, twoShips)
	all := strings.Join(questions, "\n")
	for _, want := range []string{"\nship to=staging: Go?\n", "\nship to=production: Go?\n"} {
		if len(questions) != 2 || strings.Count("\n"+all, want) != 1 {
			t.Errorf("%q is not in one of two questions:\n%s", want, all)
		}
	}

	unsure := strings.Replace(twoShips, "  confirm \"Go${tag}?\"\n", "  if tag is \"\" {\n    confirm \"Go?\"\n  }\n", 1)
	code, text := runWith(t, unsure, func(o *run.Options) { o.Programs = refusing{} })
	expectEnd(t, code, text, 2, "Question of ship to=staging: Go?\n")
	expectEnd(t, code, text, 2, "Question of ship to=production: Go?\n")

	_, _, questions = converse(t, "task goal {\n  print \"x\"\n  confirm \"Go?\"\n}\n")
	if len(questions) != 1 || strings.Contains(questions[0], "goal: Go?") {
		t.Errorf("the question of the only task has its name: %q", questions)
	}
}

func TestANoAtItsLineNeverSaysThatNothingRan(t *testing.T) {
	code, text, _ := converse(t, twoShips, "n")
	expectEnd(t, code, text, 1, "stopped at this question\n")
	// The rest is "the other tasks continue" or "other steps already ran", because the other task can be faster.
	expectEnd(t, code, text, 1, "Cause: the answer was not yes, and ")
	if strings.Contains(text, "nothing was run") {
		t.Errorf("a program ran after it:\n%s", text)
	}

	// The on exit runs after the no.
	code, text, _ = converse(t, "task goal {\n  on exit {\n    run go\n  }\n  confirm \"Go?\"\n}\n", "n")
	expectEnd(t, code, text, 1, "error: goal stopped at this question\n")
	expectEnd(t, code, text, 1, "Cause: the answer was not yes\n")

	// The program that gives the value can do anything.
	code, text, _ = converse(t, "task goal {\n  needs ask\n  run go\n}\ntask ask {\n  tag = run go\n  confirm \"Go${tag}?\"\n}\n", "n")
	expectEnd(t, code, text, 1, "error: ask stopped at this question\n")
	expectEnd(t, code, text, 1, "Cause: the answer was not yes\n")
}
