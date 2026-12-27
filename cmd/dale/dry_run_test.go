package main

import (
	"runtime"
	"strings"
	"testing"
	"unicode/utf8"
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

func TestADryRunShowsEachQuestionWhereItComes(t *testing.T) {
	s := newStage(t, `
task deploy {
  param target: staging or production
  if target is staging {
    return
  }
  confirm "Deploy to ${target}?"
  tag = run act version
  confirm "Deploy ${tag}?"
  needs parallel {
    lint area=web
    build
  }
  if file "notes" exists {
    confirm "Publish the notes?"
    return
  }
  confirm "Send it?"
  run act send
}

task lint {
  param area: text
  run act lint ${area}
}

task build {
  run act build
}
`)
	s.expectPlan(`
  At the same time
    1  lint area=web
         act lint web
    2  build
         act build
  3  deploy target=production   asks "Deploy to production?"
       tag = run act version
       asks "Deploy ${tag}?"
       needs lint area=web, build
       if file "notes" exists
         may ask "Publish the notes?"
         return
       may ask "Send it?"
       act send
`, "deploy", "--target=production")
	s.expectPlan(`
  At the same time
    1  lint area=web   skipped
    2  build   skipped
  3  deploy target=staging
`, "deploy", "--target=staging")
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

func TestADryRunNamesEachMissingSecretAndOnlyTheRealRunDemandsIt(t *testing.T) {
	s := newStage(t, `
env TOKEN: secret
url = "https://${TOKEN}@git.example"

task release {
  env KEY: secret
  needs login
  if KEY is "abc" {
    run act test-key
  }
  run act ${url} ${KEY}
}

task login {
  run act ${TOKEN}
}
`, "KEY=")
	s.expectPlan(`
  1  login
       act ${TOKEN}
  2  release
       if KEY is ***
         act test-key
       act ${url} ${KEY}

The real run needs secrets that are missing or empty: TOKEN, KEY
`, "release")
	s.expectPlan(`
  1  login
       act ${TOKEN}

The real run needs a secret that is missing or empty: TOKEN
`, "login")
	output, order := s.perform(2, nil, "release")
	expectText(t, output, "needs the environment variable TOKEN")
	expectOrder(t, order)
}

func TestADryRunStillDemandsAMissingVariableThatIsNoSecret(t *testing.T) {
	s := newStage(t, "task a {\n  env TOKEN: secret\n  env AREA: text\n  run act ${TOKEN} ${AREA}\n}\n")
	output, _ := s.perform(2, nil, "a", "--dry-run")
	expectText(t, output, "a needs the environment variable AREA")
}

func TestADryRunTellsTheCallsOfATaskApartWithoutTheirSecrets(t *testing.T) {
	s := newStage(t, `
task all {
  env FIRST: secret
  env SECOND: secret
  needs one key=${FIRST}
  needs two key=${FIRST}
  needs two key=${SECOND}
  needs push key=${FIRST}
}

task one {
  param key: secret
  needs push key=${key}
}

task two {
  param key: secret
  needs push key=${key}
}

task push {
  param key: secret
  param name: text = "FIRST"
  if key is "abc" {
    run act test-key
  }
  run act ${key} ${name}
}
`)
	const push = ` name=FIRST
       if key is ***
         act test-key
       act ${key} FIRST
`
	s.expectPlan(`
  1  push key=${key}`+push+`  2  one key=${key}
  3  two key=${key}
  4  push key=${key}`+push+`  5  two key=${key}
  6  all

The real run needs secrets that are missing or empty: FIRST, SECOND
`, "all")
}

func TestADryRunHidesWhatTheFileComparesWithASecret(t *testing.T) {
	s := newStage(t, `
task login {
  pw: secret = run act password
  if pw is "abc" {
    run act first
  } else if pw is not "" and (pw is "é" or not text pw contains "abc") {
    run act second
  } else if text pw extract /abc(.)/ is "d" {
    run act third
  }
  area = "us" if pw is "abc" else "eu"
  run act ${area}
}
`)
	s.expectPlan(`
  1  login
       pw = run act password
       if pw is ***
         act first
       else if pw is not "" and (pw is *** or not text pw contains ***)
         act second
       else if text pw extract *** is ***
         act third
       area = "us" if pw is *** else "eu"
       act ${area}
`, "login")
}

func TestADryRunHidesEachItemOfAListThatTheFileComparesWithASecret(t *testing.T) {
	s := newStage(t, `
task rotate {
  env KEY: secret
  keys = [KEY]
  if keys is ["old-key", "", "older"] {
    run act rotate
  }
}
`)
	output, _ := s.perform(0, nil, "rotate", "--dry-run")
	expectText(t, output, `if keys is [***, "", ***]`)
	if strings.Contains(output, "old") {
		t.Errorf("the output has what can be the secret:\n%s", output)
	}
}

func TestADryRunSaysThatTheTaskGoesOnAfterAFailureThatShowsNoStep(t *testing.T) {
	s := newStage(t, `
task a {
  run act print {
    on error {
      note = "kept old version"
      print note
    }
  }
  run act step {
    on error {
      run act clean
    }
  }
  run stop
}

function stop {
  run act stop {
    on error {
      print "stops"
      return
    }
  }
  run act after
}
`)
	s.expectPlan(`
  1  a
       act print   continues if it fails
       act step
         on error
           act clean
       function stop
         act stop
           on error
             return
         act after
`, "a")
}

func TestThePlanShowsTheInvisibleSignsOfAValue(t *testing.T) {
	s := newStage(t, `
task a {
  param target: text
  run act ${target}
}
`)
	for value, want := range map[string]string{
		"prod\x9b31m-eu": `"prod\x9b31m-eu"`, "prod\u202e-eu": `"prod\u202e-eu"`, "prod\u200b": `"prod\u200b"`,
		"ação-日本": "ação-日本", "👨\u200d👩": "👨\u200d👩",
	} {
		// An argument of Windows is UTF-16, so it cannot carry a lone byte.
		if runtime.GOOS == "windows" && !utf8.ValidString(value) {
			continue
		}
		s.expectPlan("\n  1  a target="+want+"\n       act "+want+"\n", "a", "--target="+value)
	}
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
  place = "old"
  if tag is "v1" {
    name = "new"
    return
  } else if tag is "v2" {
    place = "new"
    run act two
  } else {
    run act other
  }
  run act ${name} ${place}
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
         act old ${place}
`, "deploy", "--target=staging")
}

func TestADryRunShowsNoValueThatALaterStepOfAForChanges(t *testing.T) {
	s := newStage(t, `
task a {
  names = ["x"]
  mode = "first"
  for item in ["1", "2"] {
    run act ${names...} ${mode}
    list names add item
    mode = item
  }
  run act ${names...} ${mode}
}
`)
	s.expectPlan(`
  1  a
       for item in ["1", "2"]
         act ${names...} ${mode}
         list names add item
         mode = item
       act ${names...} ${mode}
`, "a")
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
