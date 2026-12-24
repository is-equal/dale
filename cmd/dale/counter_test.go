package main

import (
	"slices"
	"strings"
	"testing"
)

// lines runs a task with the two outputs in one place, and gives what comes before the result.
func (s *stage) lines(code int, failing []string, task string) []string {
	s.t.Helper()
	s.joined = true
	output, _ := s.perform(code, failing, task)
	text, _, _ := strings.Cut(output, "\n\n")
	return strings.Split(strings.TrimSpace(text), "\n")
}

func expectLines(t *testing.T, got []string, want ...string) {
	t.Helper()
	if !slices.Equal(got, want) {
		t.Errorf("the output is %q, want %q", got, want)
	}
}

func TestATaskThatStartsNoProgramHasItsPlaceInTheCounter(t *testing.T) {
	s := newStage(t, `
task publish {
  needs setup
  needs group
  run act publish
}

task setup {
  if not program act exists {
    run ./install.sh
  }
}

task group {
  needs lint
}

task lint {
  run act lint
}
`)
	expectLines(t, s.lines(0, nil, "publish"), "▸ lint  2 of 4", "▸ publish  4 of 4")
}

func TestTheLastOfTheParallelTasksHasTheTotalInTheCounter(t *testing.T) {
	s := newStage(t, `
task check {
  needs parallel {
    silent
    lint
    test
  }
  run act check
}

task silent {
  state = "ready"
  if state is "broken" {
    run act repair
  }
}

task lint {
  run act lint
}

task test {
  run act test
}
`)
	got := s.lines(0, nil, "check")
	if last := got[len(got)-1]; last != "▸ check  4 of 4" {
		t.Errorf("the last line is %q:\n%q", last, got)
	}
}
