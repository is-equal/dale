package main

import (
	"strings"
	"testing"
)

// expectPlan compares the whole plan, because each rule is about what appears and what does not.
func (s *stage) expectPlan(want string, args ...string) {
	s.t.Helper()
	output, order := s.perform(0, nil, append(args, "--dry-run")...)
	expectOrder(s.t, order)
	plan, _, _ := strings.Cut(output, "\n\nNothing was run.")
	if want = strings.Trim(want, "\n"); strings.Trim(plan, "\n") != want {
		s.t.Errorf("got\n%s\nwant\n%s", plan, want)
	}
}

func TestADryRunShowsKnownValuesAndKeepsTheNameOfTheOthers(t *testing.T) {
	s := newStage(t, `
registry = "registry.example"

task deploy {
  param title: text
  tag = run act version
  image = "${registry}/app:${tag}"
  notes = file "missing.txt" read
  run push image=${image} -- --title ${title}
  run act ${notes}
  for area in ["us", "eu"] {
    run act ${area}
  }
}

function push {
  param image: text
  run act push ${image} ${@args...}
}
`)
	s.expectPlan(`
  1  deploy title="a\x1b[2Jb\nc"
       tag = run act version
       image = "registry.example/app:${tag}"
       notes = file "missing.txt" read
       function push image=${image} -- --title "a\x1b[2Jb\nc"
         act push ${image} --title "a\x1b[2Jb\nc"
       act ${notes}
       for area in ["us", "eu"]
         act ${area}
`, "deploy", "--title=a\x1b[2Jb\nc")
}

func TestADryRunNeverShowsASecret(t *testing.T) {
	s := newStage(t, `
task login {
  env TOKEN: secret
  url = "https://${TOKEN}@git.example"
  env REMOTE = url
  found = run act id
  password: secret = "written-${found}"
  run act show ${url} ${password} {
    stdin TOKEN
  }
  run enter key=written-${found}
}

function enter {
  param key: secret
  run act ${key}
}
`, "TOKEN="+token)
	s.expectPlan(`
  1  login
       found = run act id
       act show https://${TOKEN}@git.example ${password}   stdin TOKEN
       function enter key=${key}
         act ${key}
`, "login")
}

func TestADryRunShowsOnlyTheSideOfAnIfThatRunsOrItsQuestion(t *testing.T) {
	s := newStage(t, `
task deploy {
  param target: staging or production
  tag = run act version
  if target is production {
    run act announce
  } else {
    run act stay
  }
  if tag is not "" and target is production {
    run act never
  }
  run push tag=${tag}
}

function push {
  param tag: text
  name = "old"
  if tag is "v1" {
    name = "new"
    return
  } else if tag is "v2" {
    run act two
  } else {
    run act other
  }
  run act ${name}
}
`)
	s.expectPlan(`
  1  deploy target=staging
       tag = run act version
       act stay
       function push tag=${tag}
         if tag is "v1"
           return
         else if tag is "v2"
           act two
         else
           act other
         act ${name}
`, "deploy", "--target=staging")
}

func TestADryRunPutsTogetherOnlyTheTasksThatCanRunAtTheSameTime(t *testing.T) {
	s := newStage(t, `
task all {
  needs first
  needs parallel {
    a
    b
  }
  run act all
}

task first {
  run act first
}

task a {
  needs own
  needs shared
  run act a
}

task b {
  needs shared
  run act b
}

task own {
  run act own
}

task shared {
  run act shared
}
`)
	s.expectPlan(`
  1  first
       act first
  At the same time
    2  own
         act own
    3  shared
         act shared
    4  a, after 2 and 3
         act a
    5  b, after 3
         act b
  6  all
       act all
`, "all")
}
