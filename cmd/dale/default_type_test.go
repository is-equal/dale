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
		"through": "error: TARGET is \"--force\"\n", "needed": "error: TARGET is \"--force\"\n",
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
