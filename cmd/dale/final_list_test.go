package main

import (
	"strings"
	"testing"
)

func TestTheSameTaskWithTwoSecretsHasTwoResults(t *testing.T) {
	s := newStage(t, `
first = "first-site"
other = "other-site"

task release {
  needs parallel {
    deploy site=${first}
    deploy site=${other}
  }
}

task deploy {
  param site: secret
  run act ${site}
}
`)
	output, _ := s.perform(1, []string{"first-site"}, "release")
	expectText(t, output, "deploy site=${site} (1)   failed")
	expectText(t, output, "deploy site=${site} (2)   done")
	if strings.Contains(output, "waiting") || strings.Count(output, "act failed with exit code 1") != 1 {
		t.Errorf("a task waits, or a failure comes twice:\n%s", output)
	}
}

// handlingFile runs each task beside another one, because only then the failures come at the end.
const handlingFile = `
task all {
  needs parallel {
    TASK
    other
  }
}

task other {
  run act other
}

function fallback {
  run act broken {
    on error {
      return
    }
  }
}

task returns {
  run fallback
}

function clean {
  run act cleaning {
    on error {
      print "not clean"
    }
  }
}

task cleans {
  run act broken {
    on error {
      run clean
      fail "no release"
    }
  }
}

function notify {
  param branch: text
  if branch is "main" {
    run act notify
  }
}

task asks {
  param branch: text = "dev"
  run act broken {
    on error {
      run notify branch=${branch}
    }
  }
}
`

// endAll ends the programs of handlingFile in the order in which they start.
func (s *stage) endAll(count int) {
	s.t.Helper()
	for range count {
		switch r := s.next(); r.words {
		case "broken":
			r.end(1, "why it broke\n")
		case "cleaning":
			r.end(1, "")
		default:
			r.end(0, "")
		}
	}
}

func TestAFailureThatAReturnHandlesDoesNotComeAtTheEnd(t *testing.T) {
	s := newStage(t, strings.ReplaceAll(handlingFile, "TASK", "returns"))
	c := s.start("all")
	s.endAll(2)
	if output := s.expect(c, 0); strings.Contains(output, "from returns") {
		t.Errorf("a handled failure comes at the end:\n%s", output)
	}
}

func TestAFunctionOfAnOnErrorDoesNotCloseTheFailure(t *testing.T) {
	s := newStage(t, strings.ReplaceAll(handlingFile, "TASK", "cleans"))
	c := s.start("all")
	s.endAll(3)
	output := s.expect(c, 1)
	expectText(t, output, "Output of act, from cleans\n  why it broke\n")
}

func TestAnIfInAFunctionOfAnOnErrorIsNoSkippedStep(t *testing.T) {
	output, _ := newStage(t, strings.ReplaceAll(handlingFile, "TASK", "asks")).perform(0, []string{"broken"}, "all")
	if strings.Contains(output, "skipped") {
		t.Errorf("the output says that a step was skipped:\n%s", output)
	}
}
