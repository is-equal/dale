package main

import (
	"fmt"
	"os"
	"path/filepath"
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
       env REMOTE = "https://${TOKEN}@git.example"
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

func TestADryRunSaysThatTheTaskGoesOnAfterAFailure(t *testing.T) {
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
       act step   continues if it fails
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
           place = "new"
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

func TestADryRunShowsTheStepsOfTheBlockOfACommandOutsideOfItsFolder(t *testing.T) {
	s := newStage(t, `
task a {
  in "web" run act test {
    on error {
      run act clean
    }
    run act publish
  }
  in "web" run act pack {
    run act send
  }
  in "web" run act tidy {
    on error {
      run act report
    }
  }
  in "web" run act alone {
    timeout 1m
  }
  in "web" {
    run act inside {
      run act too
    }
  }
  tag = in "web" run act tag {
    on error {
      run act undo
      tag = "dev"
    }
  }
  env TAG = in "web" run act ${tag}
}
`)
	s.expectPlan(`
  1  a
       act test   in "web"   continues if it fails
         act publish
         on error
           act clean
       act pack   in "web"
         act send
       act tidy   in "web"   continues if it fails
         on error
           act report
       in "web"
         act alone
       in "web"
         act inside
           act too
       tag = run act tag   in "web"   continues if it fails
         on error
           act undo
           tag = "dev"
       in "web"
         env TAG = run act ${tag}
`, "a")
}

// The lines below each of these steps are a question and a program. A call without a person asks for one if the plan says
// that it asks, and never if the plan does not show the question.
func TestADryRunEndsWhereTheCallSurelyEndsAndKnowsTheSameQuestions(t *testing.T) {
	const asks, mayAsk = "  asks \"Go?\"\n  act push\n", "  may ask \"Go?\"\n  act push\n"
	for name, one := range map[string]struct{ steps, want string }{
		"a call":                                        {"run always\n", "  function always\n    fail \"no\"\n"},
		"the block of the call":                         {"run always {\nconfirm \"Never?\"\nrun act never\n}\n", "  function always\n    fail \"no\"\n"},
		"an on error that goes on":                      {"run always {\non error {\nrun act clean\n}\nrun act never\n}\n", "  function always   continues if it fails\n    fail \"no\"\n    on error\n      act clean\n" + asks},
		"an on error that only prints":                  {"run always {\non error {\nprint \"x\"\n}\n}\n", "  function always   continues if it fails\n    fail \"no\"\n" + asks},
		"an on error that fails":                        {"run always {\non error {\nfail \"sure\"\n}\n}\n", "  function always\n    fail \"no\"\n    on error\n      fail \"sure\"\n"},
		"an on error that returns":                      {"run always {\non error {\nreturn\n}\n}\n", "  function always\n    fail \"no\"\n    on error\n      return\n"},
		"an on error that can fail":                     {"run act a {\non error {\nif tag is \"v1\" {\nfail \"no\"\n}\n}\n}\n", "  act a   continues if it fails\n    on error\n      if tag is \"v1\"\n        fail \"no\"\n" + asks},
		"an on error of a program that returns":         {"run act a {\non error {\nreturn\n}\n}\n", "  act a\n    on error\n      return\n" + mayAsk},
		"both blocks of a program end":                  {"run act a {\non error {\nreturn\n}\nrun always\n}\n", "  act a\n    function always\n      fail \"no\"\n    on error\n      return\n"},
		"the block of a program ends":                   {"run act a {\nrun always\n}\n", "  act a\n    function always\n      fail \"no\"\n"},
		"one block of a program ends":                   {"run act a {\non error {\nrun act clean\n}\nrun always\n}\n", "  act a   continues if it fails\n    function always\n      fail \"no\"\n    on error\n      act clean\n" + asks},
		"an in":                                         {"in \"web\" {\nrun act build\nreturn\n}\n", "  in \"web\"\n    act build\n"},
		"a call in an in":                               {"in \"web\" {\nrun always\nrun act never\n}\n", "  in \"web\"\n    function always\n      fail \"no\"\n"},
		"an if that the run answers":                    {"if tag is \"v1\" {\nrun always\n}\n", "  if tag is \"v1\"\n    function always\n      fail \"no\"\n" + asks},
		"an if with a return":                           {"if tag is \"v1\" {\nreturn\n}\n", "  if tag is \"v1\"\n    return\n" + mayAsk},
		"each side of an if":                            {"if tag is \"v1\" {\nreturn\n} else if tag is \"v2\" {\nrun always\n} else {\nfail \"no\"\n}\n", "  if tag is \"v1\"\n    return\n  else if tag is \"v2\"\n    function always\n      fail \"no\"\n  else\n    fail \"no\"\n"},
		"each side but the last":                        {"if tag is \"v1\" {\nreturn\n} else if tag is \"v2\" {\nfail \"no\"\n}\n", "  if tag is \"v1\"\n    return\n  else if tag is \"v2\"\n    fail \"no\"\n" + mayAsk},
		"an if with an answer":                          {"if @system is windows or @system is not windows {\nrun always\n}\n", "  function always\n    fail \"no\"\n"},
		"a for with no item":                            {"for x in [] {\nconfirm \"Never ${x}?\"\n}\n", asks},
		"a for with two items":                          {"for x in [\"a\", \"b\"] {\nrun always\n}\n", "  for x in [\"a\", \"b\"]\n    function always\n      fail \"no\"\n"},
		"a for with a return":                           {"for x in [\"a\", \"b\"] {\nrun act ${x}\nreturn\n}\n", "  for x in [\"a\", \"b\"]\n    act ${x}\n    return\n"},
		"a for that asks about the item":                {"for x in [\"a\", \"b\"] {\nif x is \"b\" {\nreturn\n}\n}\n", "  for x in [\"a\", \"b\"]\n    if x is \"b\"\n      return\n"},
		"a for that asks, and no item says yes":         {"for x in [\"a\", \"b\"] {\nif x is \"c\" {\nreturn\n}\n}\n", asks},
		"a for in a for":                                {"for x in [\"a\"] {\nfor y in [\"b\"] {\nrun always\n}\n}\n", "  for x in [\"a\"]\n    for y in [\"b\"]\n      function always\n        fail \"no\"\n"},
		"a for over a list of the run":                  {"for x in text tag lines {\nrun always\n}\n", "  for x in text tag lines\n    function always\n      fail \"no\"\n" + asks},
		"an on exit":                                    {"on exit {\nrun always\nrun act never\n}\n", "  on exit\n    function always\n      fail \"no\"\n" + asks},
		"a check":                                       {"check always {\ntimeout 1s\n}\n", "  check always   up to 1s\n    fail \"no\"\n"},
		"a check with an on error":                      {"check always {\ntimeout 1s\non error {\nrun act clean\n}\n}\n", "  check always   up to 1s   continues if it fails\n    fail \"no\"\n    on error\n      act clean\n" + asks},
		"a value":                                       {"found = run deeper\nprint found\n", "  found = run deeper\n    function always\n      fail \"no\"\n"},
		"a function that handles it":                    {"run handles\n", "  function handles\n    function always   continues if it fails\n      fail \"no\"\n    act end\n" + asks},
		"a function that can return":                    {"run stops mode=loose\n", "  function stops mode=loose\n    found = run act version\n    if found is \"v1\" and mode is loose\n      return\n    fail \"no\"\n" + asks},
		"a function that cannot return with this value": {"run stops mode=strict\n", "  function stops mode=strict\n    found = run act version\n    fail \"no\"\n"},
	} {
		t.Run(name, func(t *testing.T) {
			s := newStage(t, "task a {\ntag = run act version\nprint tag\n"+one.steps+`confirm "Go?"
run act push
}

function always {
  fail "no"
}

function deeper {
  run always
  return "x"
}

function handles {
  run always {
    on error {
      print "goes on"
    }
  }
  run act end
}

function stops {
  param mode: strict or loose
  found = run act version
  if found is "v1" and mode is loose {
    return
  }
  fail "no"
}
`)
			if err := os.Mkdir(filepath.Join(s.folder, "web"), 0o700); err != nil {
				t.Fatal(err)
			}
			output, _ := s.perform(0, nil, "a", "--dry-run")
			plan, _, _ := strings.Cut(output, "\n\nNothing was run.")
			_, plan, _ = strings.Cut(plan, "tag = run act version\n")
			want := strings.TrimSuffix(strings.ReplaceAll("\n"+one.want, "\n  ", "\n       "), "\n")
			if "\n"+plan != want {
				t.Errorf("got\n%s\nwant%s", plan, want)
			}
			c := s.start("a")
			s.answer(c, map[string]func(*running){"version": gives(0, "v3\n"), "a": gives(0, ""), "b": gives(0, ""), "build": gives(0, ""), "clean": gives(0, ""), "end": gives(0, ""), "push": gives(0, "")})
			said := c.out.String() + c.errs.String()
			asks, isSure, canAsk := strings.Contains(said, "needs a person"), strings.Contains(plan, " asks \"Go?\""), strings.Contains(plan, " ask")
			if isSure && !asks || asks && !canAsk {
				t.Errorf("the call asks: %v, and the plan is\n%s\n%s", asks, plan, said)
			}
		})
	}
}

func TestADryRunSkipsATaskBelowALineThatSurelyEndsItsCaller(t *testing.T) {
	const file = `
task a {
  VALUE
  needs parallel {
    build
    lint
  }
  run act push
}

task build {
  run act build
}

task lint {
  run act lint
}

function always {
  fail "no"
}

function deeper {
  run always
  return "x"
}
`
	newStage(t, strings.Replace(file, "VALUE", "tag = run deeper\n  print tag", 1)).expectPlan(`
  1  build   skipped
  2  lint   skipped
  3  a
       tag = run deeper
         function always
           fail "no"
`, "a")
	newStage(t, strings.Replace(file, "VALUE", "tag = run act version\n  if tag is \"v1\" {\n    fail \"no\"\n  }", 1)).expectPlan(`
  At the same time
    1  build
         act build
    2  lint
         act lint
  3  a
       tag = run act version
       if tag is "v1"
         fail "no"
       needs build, lint
       act push
`, "a")
	// Another task still reaches one of them. In a parallel it runs also after the failure of a (docs/language.md 3.4).
	all := "\ntask all {\n  needs parallel {\n    a\n    other\n  }\n}\n\ntask other {\n  needs build\n  run act other\n}\n"
	newStage(t, strings.Replace(file, "VALUE", "tag = run deeper\n  print tag", 1)+all).expectPlan(`
  1  lint   skipped
  At the same time
    2  a
         tag = run deeper
           function always
             fail "no"
    3  build
         act build
    4  other, after 3
         act other
  5  all   fails because a fails
`, "all")
}

func TestADryRunNamesNoWaitForATaskThatTheRunNeverWaitsFor(t *testing.T) {
	newStage(t, "task all {\n  needs parallel {\n    lint\n    early\n  }\n}\ntask lint {\n  run act lint\n}\ntask early {\n  mode = \"off\"\n  if mode is \"off\" {\n    return\n  }\n  needs lint\n  needs hidden\n  run act early\n}\ntask hidden {\n  run act hidden\n}\n").expectPlan(`
  At the same time
    1  lint
         act lint
    2  hidden   skipped
    3  early
  4  all
`, "all")
	// x runs only after y, because the line of early that asks for it never runs.
	newStage(t, "task all {\n  needs early\n  needs y\n  needs x\n}\ntask early {\n  mode = \"off\"\n  if mode is \"off\" {\n    return\n  }\n  needs x\n}\ntask x {\n  run act x\n}\ntask y {\n  run act y\n}\n").expectPlan(`
  1  early
  2  y
       act y
  3  x
       act x
  4  all
`, "all")
}

// docs/language.md, section 3.4: a line above a needs runs before the needed tasks, so the task does not wait at its start.
func TestADryRunNamesNoWaitAtTheStartOfATaskWithAStepAboveItsNeeds(t *testing.T) {
	newStage(t, "task a {\n  needs parallel {\n    x\n    w\n  }\n}\ntask x {\n  p = run act prep\n  print p\n  needs z\n  run act x\n}\ntask w {\n  run act w\n}\ntask z {\n  run act z\n}\n").expectPlan(`
  At the same time
    1  z
         act z
    2  x
         p = run act prep
         needs z
         act x
    3  w
         act w
  4  a
`, "a")
}

// docs/language.md, section 3.4: a line that runs above a needs counts also if the plan shows no line for it. A line that
// only keeps a value that the plan knows does nothing before the needed tasks, so the task still waits at its start.
// Section 4.2, steps in --dry-run, item 9: without the wait at the start, the line needs shows where the task waits.
func TestADryRunNamesNoWaitAtTheStartOfATaskWhoseLineAboveItsNeedsRunsUnshown(t *testing.T) {
	for name, one := range map[string]struct{ above, title, steps string }{
		"a print":                          {"print \"hi\"\nkind = \"a\"\n", "2  x", "needs z\n         act a"},
		"a print in a known if":            {"kind = \"a\"\nif kind is \"a\" {\nprint \"hi\"\n}\n", "2  x", "needs z\n         act a"},
		"a known value":                    {"kind = \"a\"\n", "2  x, after 1", "act a"},
		"a known value in a known if":      {"kind = \"a\"\nif kind is \"a\" {\nkind = \"b\"\n}\n", "2  x, after 1", "act b"},
		"a question before the first task": {"kind = \"a\"\nconfirm \"Go?\"\n", "2  x, after 1   asks \"Go?\"", "act a"},
		"a question about the disk":        {"kind = \"a\"\nif file \"f\" exists {\nkind = \"b\"\n}\n", "2  x", "if file \"f\" exists\n           kind = \"b\"\n         needs z\n         act ${kind}"},
	} {
		t.Run(name, func(t *testing.T) {
			file := "task a {\n  needs parallel {\n    x\n    w\n  }\n}\ntask x {\n" + one.above + "  needs z\n  run act ${kind}\n}\ntask w {\n  run act w\n}\ntask z {\n  run act z\n}\n"
			newStage(t, file).expectPlan("\n  At the same time\n    1  z\n         act z\n    "+one.title+"\n         "+one.steps+"\n    3  w\n         act w\n  4  a\n", "a")
		})
	}
}

// docs/language.md, section 4.2, steps in --dry-run, item 9: the run starts the line of c below its needs only after b ends,
// though no line of c above it appears. So the line needs shows the wait.
func TestADryRunShowsTheWaitOfATaskWhoseLinesAboveItsNeedsDoNotAppear(t *testing.T) {
	newStage(t, "task b {\n  run act b\n}\ntask c {\n  param v: text = \"q\"\n  w = \"${v}-x\"\n  print w\n  needs b\n  run act c ${w}\n}\ntask d {\n  run act d\n}\ntask par {\n  needs parallel {\n    c\n    d\n  }\n}\n").expectPlan(`
  At the same time
    1  b
         act b
    2  c v=q
         needs b
         act c q-x
    3  d
         act d
  4  par
`, "par")
}

// docs/language.md, section 4.2, steps in --dry-run, item 10: the parallel of a starts b and c together, so the first line of
// c runs at the same time as b, though c waits for b below it. Only the needs of c starts nothing that runs already.
func TestADryRunJoinsATaskWithTheOneThatItWaitsForBelowAStepIfBothStartTogether(t *testing.T) {
	newStage(t, "task a {\n  needs parallel {\n    b\n    c\n  }\n}\ntask b {\n  run act b\n}\ntask c {\n  x = run act date\n  needs b\n  run act ${x}\n}\n").expectPlan(`
  At the same time
    1  b
         act b
    2  c
         x = run act date
         needs b
         act ${x}
  3  a
`, "a")
}

// docs/language.md, sections 3.4 item 3 and 3.2 item 4: a task that surely fails stops the task that needs it, so no line
// below that needs runs, and nobody has to answer its question. The other tasks of a parallel still run.
func TestNoLineBelowTheNeedsOfATaskThatSurelyFailsRunsOrAsks(t *testing.T) {
	for name, one := range map[string]struct{ needs, plan string }{
		"alone":                {"needs d\n", "\n  1  d\n       fail \"never ready\"\n  2  a   fails because d fails\n"},
		"through another task": {"needs g\n", "\n  1  d\n       fail \"never ready\"\n  2  g   fails because d fails\n  3  a   fails because g fails\n"},
		"below a line that runs": {
			"tag = run act tag\n  print tag\n  needs d\n",
			// The warning is warn-question of docs/language.md 3.2, because the question comes after d.
			"1 warning in the tasks of this call. To see it, run \"dale --check\"\n  1  d\n       fail \"never ready\"\n  2  a   fails because d fails\n       tag = run act tag\n       needs d\n",
		},
		"in a parallel": {
			"needs parallel {\n    d\n    e\n  }\n",
			"\n  At the same time\n    1  d\n         fail \"never ready\"\n    2  e\n         act e\n  3  a   fails because d fails\n",
		},
	} {
		t.Run(name, func(t *testing.T) {
			s := newStage(t, "task a {\n  "+one.needs+"  confirm \"Deploy?\"\n  run act a\n}\ntask d {\n  fail \"never ready\"\n}\ntask e {\n  run act e\n}\ntask g {\n  needs d\n  run act g\n}\n")
			s.expectPlan(one.plan, "a")
			output, _ := s.perform(1, nil, "a")
			expectText(t, output, "never ready")
		})
	}
}

// A return ends a task well, so the task that needs it goes on.
func TestTheLinesBelowTheNeedsOfATaskThatSurelyReturnsRun(t *testing.T) {
	newStage(t, "task a {\n  needs r\n  run act a\n}\ntask r {\n  mode = \"off\"\n  if mode is \"off\" {\n    return\n  }\n  run act r\n}\n").expectPlan(`
  1  r
  2  a
       act a
`, "a")
}

// A print of the task that asks makes the question of x come at its line, and so before z.
func TestADryRunNamesNoWaitAtTheStartOfATaskThatAsksAtItsLineAboveItsNeeds(t *testing.T) {
	newStage(t, "task a {\n  print \"hi\"\n  needs parallel {\n    x\n    w\n  }\n}\ntask x {\n  confirm \"Go?\"\n  needs z\n  run act x\n}\ntask w {\n  run act w\n}\ntask z {\n  run act z\n}\n").expectPlan(`
  At the same time
    1  z
         act z
    2  x
         asks "Go?"
         needs z
         act x
    3  w
         act w
  4  a
       needs x, w
`, "a")
}

// After too many steps the plan does not look inside always again, so it does not know that its call ends the task.
func TestAPlanThatIsTooLongToFollowStillKnowsItsQuestions(t *testing.T) {
	var file strings.Builder
	file.WriteString("task all {\n  needs long\n  needs a\n}\n\ntask long {\n  run f0\n}\n\ntask a {\n  run f0\n  run always\n  confirm \"Go?\"\n}\n\nfunction always {\n  fail \"no\"\n}\n")
	const last = 15
	for i := range last {
		fmt.Fprintf(&file, "\nfunction f%d {\n  run f%d\n  run f%d\n}\n", i, i+1, i+1)
	}
	fmt.Fprintf(&file, "\nfunction f%d {\n  run always {\n    on error {\n      run act f\n    }\n  }\n}\n", last)
	s := newStage(t, file.String())
	output, _ := s.perform(0, nil, "all", "--dry-run")
	expectText(t, output, "asks \"Go?\"")
	if lines := strings.Count(output, "\n"); lines > 25_000 {
		t.Errorf("the plan has %d lines, and the limit of 20 thousand steps is for all the tasks", lines)
	}
	output, order := s.perform(2, nil, "all")
	expectText(t, output, "needs a person")
	expectOrder(t, order)
}

func TestADryRunSaysThatAnEnvReplacesTheValueFromOutsideAndNeverShowsThatValue(t *testing.T) {
	const note, outside = "   replaces the one from outside", "KIND=from-outside"
	for name, one := range map[string]struct{ steps, env, want string }{
		"another value":                       {"env KIND = \"mine\"\n", outside, "  env KIND = \"mine\"" + note + "\n"},
		"no value outside":                    {"env KIND = \"mine\"\n", "OTHER=x", "  env KIND = \"mine\"\n"},
		"an empty value outside":              {"env KIND = \"mine\"\n", "KIND=", "  env KIND = \"mine\"\n"},
		"the same value":                      {"env KIND = \"mine\"\n", "KIND=mine", "  env KIND = \"mine\"\n"},
		"an empty new value":                  {"env KIND = \"\"\n", outside, "  env KIND = \"\"" + note + "\n"},
		"a value of the run":                  {"env KIND = run act pick\n", outside, "  env KIND = run act pick" + note + "\n"},
		"a value of a function":               {"env KIND = run gives\n", outside, "  env KIND = run gives" + note + "\n    kind = run act pick\n"},
		"twice":                               {"env KIND = \"a\"\nrun act\nenv KIND = \"b\"\n", outside, "  env KIND = \"a\"" + note + "\n  act\n  env KIND = \"b\"\n"},
		"a type":                              {"env KIND: text\nrun act ${KIND}\nenv KIND = \"a\"\n", "KIND=x", "  act x\n  env KIND = \"a\"" + note + "\n"},
		"a secret":                            {"env TOKEN: secret\nenv KIND = \"${TOKEN}\"\nrun act ${TOKEN}\n", outside + "\nTOKEN=" + token, "  env KIND = \"${TOKEN}\"" + note + "\n  act ${TOKEN}\n"},
		"a secret by its name":                {"env TOKEN: secret\nenv KIND = TOKEN\n", outside + "\nTOKEN=" + token, "  env KIND = \"${TOKEN}\"" + note + "\n"},
		"a secret of the file":                {"env KIND: secret\nmine = \"new\"\nenv KIND = mine\n", outside, ""},
		"in a function":                       {"run sets\n", outside, "  function sets\n    env KIND = \"mine\"" + note + "\n    act\n"},
		"in both sides":                       {"tag = run act\nif tag is \"a\" {\nenv KIND = \"a\"\n} else {\nenv KIND = \"b\"\n}\n", outside, "  tag = run act\n  if tag is \"a\"\n    env KIND = \"a\"" + note + "\n  else\n    env KIND = \"b\"" + note + "\n"},
		"in a for":                            {"for x in [\"a\", \"b\"] {\nenv KIND = x\nrun act\n}\n", outside, "  for x in [\"a\", \"b\"]\n    env KIND = x" + note + "\n    act\n"},
		"in an on error":                      {"run act {\non error {\nenv KIND = \"a\"\n}\n}\n", outside, "  act   continues if it fails\n    on error\n      env KIND = \"a\"" + note + "\n"},
		"a value of the run and then another": {"env KIND = run act pick\nrun act\nenv KIND = \"b\"\n", outside, "  env KIND = run act pick" + note + "\n  act\n  env KIND = \"b\"\n"},
		"in one side and then below":          {"tag = run act\nif tag is \"a\" {\nenv KIND = \"a\"\n}\nenv KIND = \"b\"\n", outside, "  tag = run act\n  if tag is \"a\"\n    env KIND = \"a\"" + note + "\n  env KIND = \"b\"" + note + "\n"},
		"in an on exit":                       {"on exit {\nenv KIND = \"a\"\nrun act\n}\n", outside, "  on exit\n    env KIND = \"a\"" + note + "\n    act\n"},
	} {
		t.Run(name, func(t *testing.T) {
			s := newStage(t, "task a {\n"+one.steps+"run act last\n}\nfunction gives {\nkind = run act pick\nreturn kind\n}\nfunction sets {\nenv KIND = \"mine\"\nrun act\n}\n", strings.Split(one.env, "\n")...)
			output, _ := s.perform(0, nil, "a", "--dry-run")
			plan, _, _ := strings.Cut(output, "\n\nNothing was run.")
			_, plan, _ = strings.Cut(plan, "1  a\n")
			if want := strings.TrimPrefix(strings.ReplaceAll("\n"+one.want+"  act last", "\n  ", "\n       "), "\n"); plan != want {
				t.Errorf("got\n%s\nwant\n%s", plan, want)
			}
			if strings.Contains(output, "from-outside") {
				t.Errorf("the plan shows the value from outside:\n%s", output)
			}
		})
	}
}

// NAME = value changes a variable that the top declares, for the programs too.
func TestADryRunShowsEachNewValueOfAVariableOfTheTop(t *testing.T) {
	const note, outside = "   replaces the one from outside", "KIND=from-outside"
	for name, one := range map[string]struct{ top, steps, env, want string }{
		"a known value":            {"env KIND: text", "KIND = \"mine\"\n", outside, "  KIND = \"mine\"" + note + "\n"},
		"the default":              {"env KIND: text = \"usual\"", "KIND = \"mine\"\n", "OTHER=x", "  KIND = \"mine\"\n"},
		"the same value":           {"env KIND: text", "KIND = \"mine\"\n", "KIND=mine", "  KIND = \"mine\"\n"},
		"a value of the run":       {"env KIND: text", "KIND = run act pick\nKIND = \"b\"\n", outside, "  KIND = run act pick" + note + "\n  KIND = \"b\"\n"},
		"two sides":                {"env KIND: text", "tag = run act\nif tag is \"a\" {\nKIND = \"a\"\n} else {\nKIND = \"b\"\n}\n", outside, "  tag = run act\n  if tag is \"a\"\n    KIND = \"a\"" + note + "\n  else\n    KIND = \"b\"" + note + "\n"},
		"an on error in a for":     {"env KIND: text", "for x in [\"a\", \"b\"] {\nrun act {\non error {\nKIND = x\n}\n}\n}\n", outside, "  for x in [\"a\", \"b\"]\n    act   continues if it fails\n      on error\n        KIND = x" + note + "\n"},
		"a block that may not run": {"env KIND: text", "run act {\non error {\nrun act clean\n}\nKIND = \"a\"\n}\nKIND = \"b\"\n", outside, "  act   continues if it fails\n    KIND = \"a\"" + note + "\n    on error\n      act clean\n  KIND = \"b\"" + note + "\n"},
		"a block that surely ran":  {"env KIND: text", "run act {\non error {\nfail \"no\"\n}\nKIND = \"a\"\n}\nKIND = \"b\"\n", outside, "  act\n    KIND = \"a\"" + note + "\n    on error\n      fail \"no\"\n  KIND = \"b\"\n"},
		"a for that can be empty":  {"env KIND: text", "tag = run act\nfor x in text tag lines {\nKIND = x\n}\nKIND = \"b\"\n", outside, "  tag = run act\n  for x in text tag lines\n    KIND = x" + note + "\n  KIND = \"b\"" + note + "\n"},
		"a for that surely runs":   {"env KIND: text", "for x in [\"a\", \"b\"] {\nKIND = x\n}\nKIND = \"b\"\n", outside, "  for x in [\"a\", \"b\"]\n    KIND = x" + note + "\n  KIND = \"b\"\n"},
		"a secret":                 {"env KIND: secret", "mine = \"new\"\nKIND = mine\n", outside, ""},
		"a name that is no env":    {"env KIND: text", "kind = \"mine\"\nrun act ${kind}\n", outside, "  act mine\n"},
	} {
		t.Run(name, func(t *testing.T) {
			s := newStage(t, one.top+"\ntask a {\n"+one.steps+"run act ${KIND}\n}\n", one.env)
			output, _ := s.perform(0, nil, "a", "--dry-run")
			plan, _, _ := strings.Cut(output, "\n\nNothing was run.")
			_, plan, _ = strings.Cut(plan, "1  a\n")
			plan = plan[:strings.LastIndex(plan, "       act")] // its value is not of this test
			if want := strings.TrimPrefix(strings.TrimSuffix(strings.ReplaceAll("\n"+one.want, "\n  ", "\n       "), "\n")+"\n", "\n"); plan != want {
				t.Errorf("got\n%s\nwant\n%s", plan, want)
			}
		})
	}
}
