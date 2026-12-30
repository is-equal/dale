package main

import (
	"strings"
	"testing"
)

const defaultsFile = `
env BRANCH: text = "staging"
env WHOLE: staging or production = BRANCH

task choice {
  env TARGET: staging or production = BRANCH
  run act first
  run act ${TARGET}
}

task flag {
  env FLAG: yes or no = BRANCH
  run act first
  if FLAG {
    run act is-yes ${FLAG}
  } else {
    run act is-no ${FLAG}
  }
}

task top {
  run act first
  run act ${WHOLE}
}

task through {
  run act first
  run f
}

function f {
  env TARGET: staging or production = BRANCH
  run act ${TARGET}
}

task needed {
  needs choice
  run act needed
}

task other {
  run act ${BRANCH}
}
`

func TestTheDefaultOfAVariableFollowsItsTypeBeforeTheFirstStep(t *testing.T) {
	s := newStage(t, defaultsFile, "BRANCH=--force")
	for task, want := range map[string]string{
		"choice": "tasks.dale:6:39  error: TARGET is \"--force\"\n", "flag": "error: FLAG is \"--force\"\n", "top": "tasks.dale:3:36  error: WHOLE is \"--force\"\n",
		"needed": "error: TARGET is \"--force\"\n", "through": "tasks.dale:32:39  error: TARGET is \"--force\"\n",
	} {
		for _, more := range []string{"", "--dry-run"} {
			output, order := s.perform(2, nil, strings.Fields(task+" "+more)...)
			expectOrder(t, order)
			expectText(t, output, want)
		}
	}
	_, order := s.perform(0, nil, "other") // it uses none of these variables
	expectOrder(t, order, "--force")
}

func TestTheDefaultOfAVariableOfAFunctionStopsAtACallThatOnlyTheRunDecides(t *testing.T) {
	s := newStage(t, strings.Replace(defaultsFile, "  run f\n", "  if not file \"none\" exists {\n    run f\n  }\n", 1), "BRANCH=--force")
	output, order := s.perform(2, nil, "through")
	expectOrder(t, order, "first")
	expectText(t, output, "error: TARGET is \"--force\"\n")
}

func TestAPlanNeverRefusesADefaultThatAProgramCanChange(t *testing.T) {
	const inside = `
function f {
  env BRANCH: text = "none"
  env TARGET: staging or production = BRANCH
  run act ${TARGET}
}
`
	for name, one := range map[string]struct{ steps, answer string }{
		"env":      {"  env BRANCH = run act pick\n", "staging"},
		"declared": {"  env BRANCH: text = \"none\"\n  BRANCH = run act pick\n", "staging"},
		"if":       {"  picked = run act pick\n  if picked is \"yes\" {\n    env BRANCH = \"staging\"\n  }\n", "yes"},
	} {
		for _, shell := range []string{"", "main"} {
			t.Run(name+" "+shell, func(t *testing.T) {
				s := newStage(t, "task a {\n"+one.steps+"  run f\n}\n"+inside, "BRANCH="+shell)
				s.perform(0, nil, "a", "--dry-run")
				c := s.start("a")
				select {
				case pick := <-s.began:
					pick.end(0, one.answer+"\n")
				case <-c.ended:
					t.Fatalf("dale refused the call:\n%s", s.expect(c, 0))
				}
				last := s.next()
				expectOrder(t, []string{last.words}, "staging")
				last.end(0, "")
				s.expect(c, 0)
			})
		}
	}
}

func TestARightDefaultOfAVariableGoesOn(t *testing.T) {
	for _, one := range []struct{ task, value, want string }{
		{"choice", "production", "production"}, {"choice", "", "staging"}, {"top", "production", "production"}, {"through", "staging", "staging"},
		{"flag", "yes", "is-yes yes"}, {"flag", "no", "is-no no"}, {"flag", "true", "is-yes yes"}, {"flag", "0", "is-no no"},
	} {
		t.Run(one.task+" "+one.value, func(t *testing.T) {
			_, order := newStage(t, defaultsFile, "BRANCH="+one.value).perform(0, nil, one.task)
			expectOrder(t, order, "first", one.want)
		})
	}
}

func TestAWrongDefaultThatIsASecretStaysHidden(t *testing.T) {
	s := newStage(t, "task a {\n  env MADE: secret\n  env TARGET: staging or production = MADE\n  run act ${TARGET}\n}\n\ntask b {\n  env MADE: secret\n  env OPEN: text = MADE\n  print OPEN\n  run act ${OPEN}\n}\n", "MADE="+token)
	output, _ := s.perform(2, nil, "a") // expect fails if the token is there
	expectText(t, output, "TARGET is \"${MADE}\"")
	output, order := s.perform(0, nil, "b")
	expectOrder(t, order, token)
	expectText(t, output, "${MADE}\n")
}

func TestADefaultReadsEachNameAboveItInTheHeader(t *testing.T) {
	s := newStage(t, `
task a {
  env BRANCH: text
  param target: staging or production = BRANCH
  env COPY: text = target
  param last: text = COPY
  run act ${target} ${last}
}

task b {
  run f
}

function f {
  env BRANCH: text
  param target: staging or production = BRANCH
  env COPY: text = target
  param last: text = COPY
  run act ${target} ${last}
}

task c {
  value = run act value
  run g one=${value}
}

function g {
  param one: text = "wrong"
  env KIND: staging or production = one
  run act ${KIND}
}
`, "BRANCH=staging")
	for call, want := range map[string]string{
		"a": "staging staging", "b": "staging staging", "a --target=production": "production production", "a --last=x": "staging x",
	} {
		s.perform(0, nil, append(strings.Fields(call), "--dry-run")...)
		_, order := s.perform(0, nil, strings.Fields(call)...)
		expectOrder(t, order, want)
	}
	c := s.start("c") // the plan does not know one, so its default is no reason to stop
	s.next().end(0, "production\n")
	last := s.next()
	expectOrder(t, []string{last.words}, "production")
	last.end(0, "")
	s.expect(c, 0)
}

const defaultsOfParams = `
env CI: text

task t {
  param ci: yes or no = CI
  run act first
  if ci {
    run act yes ${ci}
  }
}

task through {
  run f
}

function f {
  param ci: yes or no = CI
  if ci {
    run act yes ${ci}
  }
}
`

func TestAParamReadsAValueOfRunAndNeedsAsTheCommandLineDoes(t *testing.T) {
	const file = `
env RAW: text

task t {
  needs other ci=${RAW}
  run f ci=${RAW} all=${RAW}
}

task other {
  param ci: yes or no
  run act task ${ci}
}

function f {
  param ci: yes or no
  param all: list of yes or no
  for one in all {
    run act function ${ci} ${one}
  }
}
`
	for raw, want := range map[string]string{"true": "yes", "1": "yes", "false": "no", "0": "no", "yes": "yes"} {
		s := newStage(t, file, "RAW="+raw)
		_, order := s.perform(0, nil, "t")
		expectOrder(t, order, "task "+want, "function "+want+" "+want)
		s.perform(0, nil, "--check")
	}
	output, order := newStage(t, file, "RAW=maybe").perform(2, nil, "t")
	expectOrder(t, order)
	expectText(t, output, "\"maybe\" is not a value of param ci\n")
	expectText(t, output, "  Cause: ci accepts yes, no, true, false, 1, 0\n")
}

func TestTheDefaultOfAParamReadsAVariableAsTheCallDoes(t *testing.T) {
	for _, ci := range []string{"true", "1", "yes"} {
		s := newStage(t, defaultsOfParams, "CI="+ci)
		_, order := s.perform(0, nil, "t")
		expectOrder(t, order, "first", "yes yes")
		_, order = s.perform(0, nil, "through")
		expectOrder(t, order, "yes yes")
		s.perform(0, nil, "--check")
	}
	output, order := newStage(t, defaultsOfParams, "CI=maybe").perform(2, nil, "t")
	expectOrder(t, order)
	expectText(t, output, "tasks.dale:5:25  error: ci is \"maybe\"\n")
}
