package main

import (
	"bufio"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/is-equal/dale/internal/diagnostic"
)

func TestATaskThatTwoTasksNeedRunsOnceBeforeThem(t *testing.T) {
	s := newStage(t, `
task publish {
  needs test
  needs build
  run act publish
}

task test {
  needs install
  run act test
}

task build {
  needs install
  run act build
}

task install {
  run act install
}
`)
	_, order := s.perform(0, nil, "publish")
	expectOrder(t, order, "install", "test", "build", "publish")
}

func TestAParallelBlockRunsToItsEndAndThenShowsEveryFailureInTheOrderOfTheFile(t *testing.T) {
	s := newStage(t, `
task check {
  needs parallel {
    slow
    lint
    web
  }
  needs last
  run act check
}

task slow {
  run act slow
}

task lint {
  on exit {
    run act cleanup
  }
  run act lint
}

task web {
  needs build
  run act web
}

task build {
  run act build
}

task last {
  run act last
}
`)
	s.joined = true
	c := s.start("check")
	began := map[string]*running{}
	for range 3 {
		r := s.next()
		began[r.words] = r
	}
	began["lint"].end(4, "a bad line\n")
	cleanup := s.next()
	expectOrder(t, []string{cleanup.words}, "cleanup")
	cleanup.end(0, "")
	began["build"].end(0, "")
	web := s.next()
	expectOrder(t, []string{web.words}, "web")
	web.end(0, "web works\n")
	began["slow"].end(3, "")

	output := s.expect(c, 3)
	if len(s.began) > 0 {
		t.Errorf("%s began after the block failed", s.next().words)
	}
	rest := output
	for _, part := range []string{
		"| web works", "From slow", "act failed with exit code 3",
		"Output of act, from lint\n  a bad line\n", "act failed with exit code 4", "On exit: done", "slow    failed", "check   skipped",
	} {
		_, after, found := strings.Cut(rest, part)
		if !found {
			t.Fatalf("no %q at its place in:\n%s", part, output)
		}
		rest = after
	}
}

func TestAFailureStopsOnlyTheTasksThatNeedTheOneThatFailed(t *testing.T) {
	s := newStage(t, `
task all {
  needs parallel {
    a
    b
  }
}

task a {
  needs shared
  needs after
  run act a
}

task b {
  needs parallel {
    shared
    c
  }
  run act b
}

task shared {
  run act shared
}

task after {
  run act after
}

task c {
  run act c
}
`)
	_, order := s.perform(1, []string{"shared"}, "all")
	slices.Sort(order)
	expectOrder(t, order, "c", "shared")
}

func TestOnExitRunsFromTheLastToTheFirstAfterAFailure(t *testing.T) {
	s := newStage(t, `
task test {
  on exit {
    run act first
  }
  on exit {
    run act second
  }
  run act fails
  on exit {
    run act never
  }
  run act never
}
`)
	_, order := s.perform(1, []string{"fails", "second"}, "test")
	expectOrder(t, order, "fails", "second", "first")
}

func TestACleanupThatFailsGivesItsCodeOnlyWhenTheTaskWorked(t *testing.T) {
	s := newStage(t, `
task test {
  on exit {
    run act cleanup
  }
  run act work
}
`)
	for _, one := range []struct{ work, cleanup, want int }{{0, 7, 7}, {4, 7, 4}} {
		c := s.start("test")
		s.next().end(one.work, "")
		s.next().end(one.cleanup, "")
		s.expect(c, one.want)
	}
}

func TestTheTaskGoesOnAfterAnOnError(t *testing.T) {
	s := newStage(t, `
task test {
  run act fails {
    on error {
      run act repair
    }
  }
  run act rest
}
`)
	_, order := s.perform(0, []string{"fails"}, "test")
	expectOrder(t, order, "fails", "repair", "rest")
}

func TestACallWithoutATaskAndWithoutATerminalShowsTheListAndFails(t *testing.T) {
	const list, failure = "Tasks\n  lint\n  test\n", "error: the call has no task, so nothing ran"
	const tasks = "task lint {\n  run act\n}\n\ntask test {\n  run act\n}\n"
	s := newStage(t, tasks)
	output, _ := s.perform(2, nil)
	expectText(t, output, list)
	expectText(t, output, failure)
	expectText(t, output, `"dale lint"`)

	output, _ = s.perform(0, nil, "--help")
	expectText(t, output, list)
	expectText(t, output, "dale TASK --dry-run")
	expectText(t, output, "dale --check")

	empty, _ := newStage(t, "").perform(2, nil)
	expectText(t, empty, failure)
}

const helpedTasks = `
env PASSWORD: secret = ""
region = "eu"

task deploy {
  help "Sends the app"
  param target: staging or production
  param dry_wait: yes or no = no
  param tags: list of text = ["a", region]
  param note: text = "to ${region}"
  param login: text = PASSWORD
  param keys: list of secret = []
  needs test
  run act ${target} ${dry_wait} ${tags...} ${note} ${login} ${keys...} ${@args...}
}

task test {
  help "Runs the tests"
  run act
}

function ship {
  run act
}
`

func TestHelpAfterATaskShowsOnlyThatTaskAndRunsNothing(t *testing.T) {
	s := newStage(t, helpedTasks, "PASSWORD=hunter3")
	help, order := s.perform(0, nil, "deploy", "--help")
	expectOrder(t, order)
	for _, want := range []string{
		"deploy   Sends the app\n",
		"--target     staging, production (required)\n",
		"--dry-wait   yes, no (default: no)\n",
		"--tags       a text, can repeat (default: [\"a\", region])\n",
		"--note       a text (default: \"to ${region}\")\n",
		"--keys       a secret, can repeat (has a default)\n",
		"Needs\n  test   Runs the tests\n",
		"dale deploy --target=value [-- args]\n",
	} {
		expectText(t, help, want)
	}
	if strings.Contains(help, "hunter") {
		t.Errorf("the help shows a secret:\n%s", help)
	}
	for _, words := range []string{"--help deploy", "deploy --target=wrong --confirm --help", "deploy --help -- test"} {
		output, order := s.perform(0, nil, strings.Fields(words)...)
		expectOrder(t, order)
		if output != help {
			t.Errorf("dale %s shows another help:\n%s", words, output)
		}
	}

	_, order = s.perform(0, nil, "deploy", "--target=staging", "--keys=k", "--", "--help")
	if len(order) != 2 || !strings.HasSuffix(order[1], "--help") {
		t.Errorf("the program did not get --help: %q", order)
	}
}

// A person reads the help of a file of a stranger before the first run.
func TestAHelpShowsNoCodeAndNoTurnedTextOfTheFile(t *testing.T) {
	s := newStage(t, "task a {\n  help \"runs \u202etset\u202c \x1b[31mred\x1b[2K\rok\"\n  print \"x\"\n}\n")
	for _, args := range [][]string{{"--help"}, {"a", "--help"}} {
		out, _ := s.outputs(0, args...)
		expectText(t, out, "a   runs tset redok\n")
		if strings.ContainsAny(out, "\u202e\u202c\x1b\r") {
			t.Errorf("dale %v shows %q", args, out)
		}
	}
}

func TestHelpOfAWrongTaskIsTheErrorOfTheCall(t *testing.T) {
	s := newStage(t, helpedTasks)
	for _, one := range []struct{ words, want string }{
		{"tset --help", "did you mean: test"},
		{"--help tset", "did you mean: test"},
		{"ship --help", "ship is a function"},
		{"test deploy --help", "deploy is a task, and a call runs one task"},
		{"--help --plain", "--help goes alone or with a task"},
	} {
		output, order := s.perform(2, nil, strings.Fields(one.words)...)
		expectOrder(t, order)
		expectText(t, output, one.want)
	}

	output, _ := newStage(t, "task test {\n  rum act\n}\n").perform(2, nil, "test", "--help")
	expectText(t, output, "tasks.dale:2:3  error:")
}

func TestHelpWithoutAFileSaysHowToStart(t *testing.T) {
	s := newStage(t, "")
	file := filepath.Join(s.folder, "tasks.dale")
	if err := os.Remove(file); err != nil {
		t.Fatal(err)
	}
	help, _ := s.perform(0, nil, "--help")
	expectText(t, help, "--dry-run")
	expectText(t, help, "There is no tasks.dale")
	alone, _ := s.perform(2, nil)
	expectText(t, alone, help)
	expectText(t, alone, "error: there is no tasks.dale here")
	for _, word := range []string{"test", "--check"} {
		output, _ := s.perform(2, nil, word)
		expectText(t, output, `Next: to see how to start, run "dale --help"`)
	}

	_, after, _ := strings.Cut(help, "\n  task hello {\n")
	body, _, _ := strings.Cut(after, "\n  }\n")
	if err := os.WriteFile(file, []byte("task hello {\n"+body+"\n}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	output, _ := s.perform(0, nil, "hello")
	expectText(t, output, "Hello\n")
}

func TestCtrlCStopsTheProgramRunsOnExitAndGives130(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Go cannot send Ctrl-C to one program on Windows")
	}
	s := newStage(t, `
task all {
  needs serve
  run act never
}

task serve {
  on exit {
    run act cleanup
  }
  quiet run act serve {
    on error {
      run act never
    }
  }
}
`)
	c := s.start("all")
	s.next()
	if err := c.cmd.Process.Signal(os.Interrupt); err != nil {
		t.Fatal(err)
	}
	cleanup := s.next()
	if cleanup.words != "cleanup" {
		t.Errorf("%s began, want cleanup", cleanup.words)
	}
	cleanup.end(0, "")
	s.expect(c, interruptedCode)
	if len(s.began) > 0 {
		t.Errorf("%s began after Ctrl-C", s.next().words)
	}
}

const interruptedCode = 130

const confirmFile = `
task publish {
  tag = run act version
  confirm "Publishes ${tag}"
  needs build
  run act publish ${tag}
}

task build {
  run act build
}
`

func TestTheValueOfAQuestionAboveNeedsRunsOnceBeforeTheOtherTasks(t *testing.T) {
	s := newStage(t, confirmFile)
	c := s.start("publish", "--confirm")
	for _, want := range []struct{ words, output string }{{"version", "v2\n"}, {"build", ""}, {"publish v2", ""}} {
		r := s.next()
		if r.words != want.words {
			t.Errorf("%s began, want %s", r.words, want.words)
		}
		r.end(0, want.output)
	}
	expectText(t, s.expect(c, 0), `confirmed by --confirm: publish, "Publishes v2"`)
}

func TestAControlCharacterOfAQuestionIsEscapedOnce(t *testing.T) {
	s := newStage(t, "task t {\n  param v: text\n  confirm \"Deletes ${v}\"\n  run act\n}\n")
	for value, want := range map[string]string{"PROD\rstaging": `PROD\rstaging`, `PROD\rstaging`: `PROD\\rstaging`} {
		output, _ := s.perform(0, nil, "t", "--v="+value, "--confirm")
		expectText(t, output, `confirmed by --confirm: t, "Deletes `+want+`"`)
	}
	output, _ := s.perform(2, nil, "t", "--v=PROD\rstaging")
	expectText(t, output, `Question: Deletes PROD\rstaging`)
}

func TestALineBeforeAQuestionThatFailsGivesItsCode(t *testing.T) {
	s := newStage(t, confirmFile)
	c := s.start("publish", "--confirm")
	s.next().end(7, "")
	output := s.expect(c, 7)
	expectText(t, output, "act failed with exit code 7")
	if len(s.began) > 0 || strings.Contains(output, "confirmed") {
		t.Errorf("the call went on:\n%s", output)
	}
}

func TestAMissingFolderOfAnInStopsTheTaskAlsoWithAnOnError(t *testing.T) {
	s := newStage(t, "task t {\n  in \"web\" run act {\n    on error {\n      print \"went on\"\n    }\n  }\n}\n")
	output, order := s.perform(2, nil, "t")
	expectOrder(t, order)
	expectText(t, output, "the folder web does not exist")
	if strings.Contains(output, "went on") {
		t.Errorf("the on error handles it:\n%s", output)
	}
}

func TestAListGoesToTheInputWithOneItemInEachLine(t *testing.T) {
	s := newStage(t, "task t {\n  names = [\"a b\", \"c\"]\n  run act read {\n    stdin names\n  }\n}\n")
	_, order := s.perform(0, nil, "t")
	expectOrder(t, order, "read a b\nc")
}

func TestAWrongValueOfTheVariableOfTheResourcesIsAnError(t *testing.T) {
	s := newStage(t, "task t {\n  run act\n}\n", "DALE_RESOURCES=on")
	output, order := s.perform(2, nil, "t")
	expectOrder(t, order)
	expectText(t, output, "DALE_RESOURCES")
}

func TestNoTaskRunsWithoutAPersonToConfirm(t *testing.T) {
	s := newStage(t, confirmFile)
	output, order := s.perform(2, nil, "publish")
	expectOrder(t, order)
	expectText(t, output, "Question: Publishes ${tag}")
}

func TestADryRunStartsNoProgramAndNeedsNone(t *testing.T) {
	s := newStage(t, strings.Replace(confirmFile, "run act build", "run missing-program", 1))
	output, order := s.perform(0, nil, "publish", "--dry-run")
	expectOrder(t, order)
	expectText(t, output, `asks "Publishes ${tag}"`)
}

func TestAMissingProgramStopsTheCallBeforeTheFirstTask(t *testing.T) {
	s := newStage(t, strings.Replace(confirmFile, "run act publish", "run missing-program", 1))
	output, order := s.perform(2, nil, "publish", "--confirm")
	expectOrder(t, order)
	expectText(t, output, "missing-program is not installed")
}

func TestATimeoutEndsTheProgramAndTheTaskWithOne(t *testing.T) {
	s := newStage(t, `
task test {
  run act hangs {
    timeout 1s
  }
  run act never
}
`)
	c := s.start("test")
	hanging := s.next()
	expectText(t, s.expect(c, 1), "act hangs ran out of time after 1s")
	if _, err := bufio.NewReader(hanging.conn).ReadByte(); err == nil {
		t.Error("the program still runs")
	}
}

func TestACheckTriesAgainEachSecondUntilTheProgramWorks(t *testing.T) {
	s := newStage(t, `
task start {
  check act ready {
    timeout 1m
  }
  run act open
}
`)
	c := s.start("start")
	first := s.next()
	failed := time.Now()
	first.end(1, "not yet")
	second := s.next()
	if pause := time.Since(failed); pause < time.Second {
		t.Errorf("the second try came after %s", pause)
	}
	second.end(0, "")
	opened := s.next()
	if opened.words != "open" {
		t.Errorf("%s began, want open", opened.words)
	}
	opened.end(0, "")
	output := s.expect(c, 0)
	expectText(t, output, "Ready after")
	if strings.Contains(output, "not yet") {
		t.Errorf("the output of a try appears:\n%s", output)
	}
}

func TestASecretReachesTheProgramAndNeverTheOutput(t *testing.T) {
	s := newStage(t, `
task login {
  env TOKEN: secret
  url = "https://${TOKEN}@git.example"
  quiet run act show ${url} {
    stdin TOKEN
    on error {
      print "it failed with ${url}"
    }
  }
  run act push ${url}
}
`, "TOKEN="+token)
	c := s.start("login")
	show := s.next()
	if want := "show https://" + token + "@git.example " + token; show.words != want {
		t.Errorf("the program got %q, want %q", show.words, want)
	}
	show.end(1, "the token is "+token+"\n")
	s.next().end(1, "")
	output := s.expect(c, 1)
	if strings.Contains(output, token) {
		t.Errorf("the secret is in the output:\n%s", output)
	}
	expectText(t, output, "the token is ***")
}

func TestAnUnusedVariableOfTheTopCanBeMissing(t *testing.T) {
	s := newStage(t, `
env DATABASE_URL: text

task lint {
  run act lint
}

task migrate {
  run act migrate ${DATABASE_URL}
}

task seed {
  run act seed ${DATABASE_URL}
}
`)
	s.perform(0, nil, "lint")
	output, order := s.perform(2, nil, "migrate")
	expectOrder(t, order)
	expectText(t, output, "migrate needs the environment variable DATABASE_URL")
}

func TestAParamWithTwoWordsIsAnOptionWithAHyphen(t *testing.T) {
	s := newStage(t, `
task serve {
  param web_port: text
  run act ${web_port}
}
`)
	output, order := s.perform(0, nil, "serve", "--web-port=80")
	expectOrder(t, order, "80")
	expectText(t, output, "serve web_port=80   done")
	for _, one := range []struct{ word, want string }{
		{"--web_port=80", "did you mean: --web-port"},
		{"web_port=80", "did you mean: --web-port=80"},
		{"--web-port", "--web-port has no value"},
	} {
		output, order := s.perform(2, nil, "serve", one.word)
		expectOrder(t, order)
		expectText(t, output, one.want)
	}
}

func TestTheErrorOfACommandShowsItsLineAndTheValuesOfItsBlock(t *testing.T) {
	s := newStage(t, `
task build {
  for app in ["site"] {
    in "web/${app}" {
      run act {
        timeout 1m
      }
    }
  }
}
`)
	if err := os.MkdirAll(filepath.Join(s.folder, "web", "site"), 0o700); err != nil {
		t.Fatal(err)
	}
	c := s.start("build")
	s.next().end(1, "")
	expectText(t, s.expect(c, 1), `error: act failed with exit code 1

        run act
        ^^^^^^^
  Cause: app is "site"
         folder: web/site`)
}

func TestAFileWithoutThePermissionToRunSaysHowToFixIt(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows has no permission to run")
	}
	s := newStage(t, `
task always {
  run ./deploy.sh
}

task maybe {
  if file "deploy.sh" exists {
    run ./deploy.sh
  }
}
`)
	if err := os.WriteFile(filepath.Join(s.folder, "deploy.sh"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	for word, code := range map[string]int{"always": 2, "maybe": 127, "--check": 2} {
		output, _ := s.perform(code, nil, word)
		expectText(t, output, "./deploy.sh has no permission to run")
		expectText(t, output, "did you mean: chmod +x ./deploy.sh")
	}
}

func TestTheCommandThatGivesPermissionWorksWhereThePersonIs(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows has no permission to run")
	}
	s := newStage(t, `
task always {
  in "my tools" run ./g.sh
}

task maybe {
  if file "my tools/g.sh" exists {
    in "my tools" run ./g.sh
  }
}
`)
	root, file := s.folder, filepath.Join(s.folder, "my tools", "g.sh")
	if err := os.MkdirAll(filepath.Join(root, "web"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Dir(file), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	for folder, want := range map[string]string{"": "'./my tools/g.sh'", "web": "'../my tools/g.sh'", "my tools": "./g.sh"} {
		s.folder = filepath.Join(root, folder)
		for word, code := range map[string]int{"always": 2, "maybe": 127, "--check": 2} {
			output, _ := s.perform(code, nil, word)
			expectText(t, output, "did you mean: chmod +x "+want+"\n")
		}
		if _, err := os.Stat(filepath.Join(s.folder, strings.Trim(want, "'"))); err != nil {
			t.Error(err)
		}
	}
}

func TestAKnownWrongValueIsRefusedBeforeTheFirstStep(t *testing.T) {
	s := newStage(t, `
task call {
  param to: text
  run act first
  run ship target=${to}
}

task line {
  param to: text
  run act first
  fast: yes or no = to
  run act ${fast}
}

task guarded {
  param to: text
  answer = run guard to=${to}
  run act ${answer}
}

function guard {
  param to: text
  if to is "none" {
    run act guard
    return "nothing"
  }
  run ship target=${to}
  return "shipped"
}

function ship {
  param target: dev or production
  run act ${target}
}
`)
	for _, words := range [][]string{{"call", "--to=prodution"}, {"line", "--to=prodution"}, {"call", "--to=prodution", "--dry-run"}} {
		output, order := s.perform(2, nil, words...)
		expectOrder(t, order)
		expectText(t, output, `"prodution"`)
	}
	_, order := s.perform(0, nil, "guarded", "--to=none")
	expectOrder(t, order, "guard", "nothing")
}

func TestAWrongCallSaysTheRightOne(t *testing.T) {
	s := newStage(t, `
env STAGE: dev or production = dev

task deploy {
  param target: staging or production
  param apps: list of text = []
  run act ${STAGE} ${target} ${apps...}
}
`, "STAGE=prodution")
	for _, one := range []struct{ words, want string }{
		{"deploy --target=stagin", "did you mean: staging"},
		{"deploy --target=staging", "did you mean: production"},
		{"deploy --target=staging --apps=", "--apps has no value"},
		{"deploy --dryrun", "did you mean: --dry-run"},
		{"deploy --dry_run", "did you mean: --dry-run"},
		{"deploy staging", "did you mean: --target=staging"},
		{"--target=staging deploy", "the name of the task comes first, as in dale TASK --target"},
		{"--dryrun deploy", "as in dale TASK --dry-run"},
		{"--chek deploy", "did you mean: --check"},
		{"--env-file=a deploy", "--env-file comes in version 0.2"},
	} {
		output, order := s.perform(2, nil, strings.Fields(one.words)...)
		expectOrder(t, order)
		expectText(t, output, one.want)
	}
}

func TestAWrongTaskLeadsToTheRightCall(t *testing.T) {
	s := newStage(t, "task test {\n  run act\n}\n\ntask lint {\n  run act\n}\n")
	for _, one := range []struct{ words, want string }{
		{"tset", "did you mean: test"},
		{"banana", `Next: to see the tasks, run "dale --help"`},
		{"check", "did you mean: dale --check"},
		{"test lint", "Cause: lint is a task, and a call runs one task\n  Next: to run several tasks, write a task with a needs for each one"},
	} {
		output, order := s.perform(2, nil, strings.Fields(one.words)...)
		expectOrder(t, order)
		expectText(t, output, one.want)
	}
}

func TestTheErrorOfAVariableSaysAllThatItAccepts(t *testing.T) {
	s := newStage(t, "task t {\n  env A: yes or no\n  run act ${A}\n}\n", "A=maybe")
	output, _ := s.perform(2, nil, "t")
	expectText(t, output, "A accepts yes, no, true, false, 1, 0")
}

func TestAQuietProgramThatFailsShowsAllOfItsOutput(t *testing.T) {
	s := newStage(t, "task t {\n  quiet run act\n}\n")
	c := s.start("t")
	s.next().end(1, "FIRST\n"+strings.Repeat("a line of a long output\n", 100_000)+"LAST\n")
	output := s.expect(c, 1)
	expectText(t, output, "FIRST\n")
	if n := strings.Count(output, "a line of a long output\n"); n != 100_000 {
		t.Errorf("%d lines appear, want 100000", n)
	}
	expectText(t, output, "LAST\n")
}

func TestParallelTasksWithoutHistoryStartInTheOrderOfTheFile(t *testing.T) {
	var file strings.Builder
	file.WriteString("task all {\n  needs parallel {\n")
	count := 100 + 2*stageCores
	for i := range count {
		fmt.Fprintf(&file, "    t%d\n", i)
	}
	file.WriteString("  }\n}\n")
	for i := range count {
		fmt.Fprintf(&file, "\ntask t%d {\n  run act %d\n}\n", i, i)
	}
	s := newStage(t, file.String())
	_, order := s.perform(0, nil, "all")
	// At most one task for each core runs, so only those can change places.
	for place, words := range order {
		if i, _ := strconv.Atoi(words); i > place+stageCores {
			t.Fatalf("t%d started as number %d: %v", i, place, order)
		}
	}
}

func TestTheSummaryBlamesMemoryOnlyWhenATaskWaitedForIt(t *testing.T) {
	tasks := []string{"a", "b", "c", "d", "e", "f"}
	file := "task all {\n  needs parallel {\n    " + strings.Join(tasks, "\n    ") + "\n  }\n}\n"
	for _, name := range tasks {
		file += fmt.Sprintf("\ntask %s {\n  run act %s\n}\n", name, name)
	}
	s := newStage(t, file, "DALE_RESOURCES=")
	c := s.start("all")
	var began []*running
	for range tasks {
		began = append(began, s.next()) // the last one begins when the others are settled
	}
	for _, r := range began {
		r.end(0, "")
	}
	output := s.expect(c, 0)
	expectText(t, output, "waiting: first run of f")
	expectText(t, output, "waited ")
	if strings.Contains(output, "for memory") {
		t.Errorf("no task waited for memory:\n%s", output)
	}
}

func TestACheckInsideAFunctionShowsNoTryOfAnOuterCheckThatWorks(t *testing.T) {
	s := newStage(t, `
task t {
  check ready {
    interval 1ms
    timeout 30s
  }
}

function ready {
  check act {
    interval 1ms
    timeout 200ms
  }
}
`)
	c := s.start("t")
	began := time.Now()
	for time.Since(began) < time.Second {
		s.next().end(1, "a try\n")
	}
	s.next().end(0, "")
	for done := false; !done; {
		select {
		case r := <-s.began:
			r.end(0, "")
		case <-c.ended:
			done = true
		}
	}
	if output := s.expect(c, 0); strings.Contains(output, "a try") {
		t.Errorf("the output of a try appears:\n%s", output)
	}
}

func TestAnOutputThatIsTooBigForANameIsAnError(t *testing.T) {
	s := newStage(t, "task t {\n  x = run act\n  print x\n}\n")
	c := s.start("t")
	s.next().end(0, strings.Repeat("0123456789abcdef", 1<<20)+"!")
	output := s.expect(c, 2)
	expectText(t, output, "the output of act is too big")
	expectText(t, output, "stdout file")
}

func TestAFileThatIsTooBigForATextLeadsToStdinFile(t *testing.T) {
	s := newStage(t, "task t {\n  x = file \"big\" read\n  print x\n}\n")
	if err := os.WriteFile(filepath.Join(s.folder, "big"), make([]byte, 16<<20+1), 0o600); err != nil {
		t.Fatal(err)
	}
	output, _ := s.perform(2, nil, "t")
	expectText(t, output, "big is too big\n")
	expectText(t, output, "up to 16 MB, and stdin file gives any size")
}

func TestAFileOfStdinIsNotNecessaryIfAnEarlierStepCanEndTheTask(t *testing.T) {
	const read = "  if file \"skip\" exists {\n    END\n  }\n  run act {\n    stdin file \"input.txt\"\n  }\n}\n"
	for end, one := range map[string]struct {
		code int
		want string
	}{
		"return":         {0, "after"},
		`fail "not now"`: {1, "not now"},
	} {
		s := newStage(t, "task t {\n  run f\n  print \"after\"\n}\n\nfunction f {\n"+strings.ReplaceAll(read, "END", end))
		if err := os.WriteFile(filepath.Join(s.folder, "skip"), nil, 0o600); err != nil {
			t.Fatal(err)
		}
		output := s.expect(s.start("t"), one.code)
		expectText(t, output, one.want)
	}
}

func TestAFileOfStdinIsNotNecessaryIfAFunctionBeforeItCanEndTheTask(t *testing.T) {
	const missing = "input.txt does not exist"
	for step, one := range map[string]struct {
		code int
		want string
	}{
		"run fails":                {1, "not now"},
		"run calls":                {1, "not now"},
		"x = run gives\n  print x": {1, "not now"},
		"for i in [\"1\"] {\n    run fails\n  print i\n  }":                {1, "not now"},
		"check fails {\n    timeout 1ms\n  }":                              {1, "not now"},
		"run fails {\n    on error {\n      print \"went on\"\n    }\n  }": {2, missing},
		"run returns": {2, missing},
	} {
		s := newStage(t, "task t {\n  print \"began\"\n  "+step+"\n  run act {\n    stdin file \"input.txt\"\n  }\n}\n"+`
function calls {
  run fails
}

function fails {
  if file "tasks.dale" exists {
    fail "not now"
  }
}

function gives {
  run fails
  return "done"
}

function returns {
  if file "tasks.dale" exists {
    return
  }
  print "never"
}
`)
		output := s.expect(s.start("t"), one.code)
		expectText(t, output, one.want)
		if hasBegun := strings.Contains(output, "began"); hasBegun != (one.code == 1) {
			t.Errorf("%s: the task began: %t\n%s", step, hasBegun, output)
		}
	}
}

func TestAFileOfStdinCanComeFromAnEarlierStep(t *testing.T) {
	const file = "task t {\n  run act make\n  run act read {\n    stdin file \"made.txt\"\n  }\n}\n"
	s := newStage(t, file)
	c := s.start("t")
	maker := s.next()
	if err := os.WriteFile(filepath.Join(s.folder, "made.txt"), []byte("made"), 0o600); err != nil {
		t.Fatal(err)
	}
	maker.end(0, "")
	reader := s.next()
	expectOrder(t, []string{reader.words}, "read made")
	reader.end(0, "")
	s.expect(c, 0)

	s = newStage(t, strings.Replace(file, "  run act make\n", "", 1))
	output, order := s.perform(2, nil, "t")
	expectOrder(t, order)
	expectText(t, output, "made.txt")
}

func TestAnErrorBeginsItsOwnLine(t *testing.T) {
	s := newStage(t, "task t {\n  run act\n}\n")
	s.joined = true
	c := s.start("t")
	s.next().end(1, "no line end")
	expectText(t, s.expect(c, 1), "no line end\ntasks.dale:2:3  error: act failed")
}

// The words of a person come from outside, so no call may break dale.
func FuzzTheCommandLineGivesACallOrAnErrorOfDale(f *testing.F) {
	for _, seed := range []string{"", "--help", "--check\n--plain", "test\n--a=b\n--\n-x", "test\n--confirm=x", "-\n--\n="} {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, text string) {
		_, err := readCall(strings.Split(text, "\n"))
		var d diagnostic.Problem
		if err != nil && !(errors.As(err, &d) && d.Code == 2 && d.Message != "") {
			t.Errorf("%q gives %v", text, err)
		}
	})
}
