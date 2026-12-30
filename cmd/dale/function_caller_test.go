package main

import (
	"strings"
	"testing"
)

func TestAFailInAFunctionSaysWhichCallReachedItAndKeepsItsText(t *testing.T) {
	s := newStage(t, `function boom {
  fail "boom\nfor real"
}

function outer {
  run boom
}

task direct {
  run boom
}

task through {
  run outer
}
`)
	output, _ := s.perform(1, nil, "direct")
	expectText(t, output, "tasks.dale:2:3  error: boom\nfor real\n  Cause: called from direct, at tasks.dale:10:3\n")

	output, _ = s.perform(1, nil, "through")
	expectText(t, output, "error: boom\nfor real\n  Cause: called from outer, at tasks.dale:6:3\n         called from through, at tasks.dale:14:3\n")
}

func TestAWrongDefaultOfAVariableOfAFunctionSaysWhichCallReachedIt(t *testing.T) {
	s := newStage(t, `env BRANCH: text = "staging"

function deploy {
  env TARGET: staging or production = BRANCH
  run act ${TARGET}
}

task a {
  BRANCH = run act branch
  run deploy
}
`)
	c := s.start("a")
	order := s.answer(c, map[string]func(*running){"branch": gives(0, "main")})
	output := s.expect(c, 2)
	expectOrder(t, order, "branch")
	expectText(t, output, "tasks.dale:4:39  error: TARGET is \"main\"")
	expectText(t, output, "  Cause: TARGET accepts staging, production\n         called from a, at tasks.dale:10:3\n")
}

// The error is at the call of deploy, so only the calls above it say more.
func TestAMissingVariableOfAFunctionNamesTheCallsAboveTheLineOfTheError(t *testing.T) {
	s := newStage(t, `function deploy {
  env TOKEN: text
  run act ${TOKEN}
}

function outer {
  run deploy
}

task a {
  if not file "none" exists {
    run outer
  }
}
`)
	output, order := s.perform(2, nil, "a")
	expectOrder(t, order)
	expectText(t, output, "tasks.dale:7:3  error: a needs the environment variable TOKEN\n")
	expectText(t, output, "  Cause: TOKEN is missing or empty, and has no default\n         called from a, at tasks.dale:12:5\n")
	if strings.Contains(output, "called from outer") {
		t.Errorf("the call at the place of the error has a line too:\n%s", output)
	}
}

func TestALineBreakInAHelpStaysVisibleOnTheLineOfTheTask(t *testing.T) {
	s := newStage(t, `task build {
  help "first\nsecond"
  run act
}
`)
	list, _ := s.perform(0, nil, "--help")
	expectText(t, list, "\n  build   first\\nsecond\n")

	one, _ := s.perform(0, nil, "build", "--help")
	expectText(t, one, "build   first\\nsecond\n")
}
