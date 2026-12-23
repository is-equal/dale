package main

import (
	"bufio"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/is-equal/dale/internal/diag"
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

const parallelFile = `
task check {
  needs parallel {
    lint
    test
  }
  needs last
  run act check
}

task lint {
  run act lint
}

task test {
  run act test
  run act test-more
}

task last {
  run act last
}
`

func TestAFailureInParallelLetsTheOtherTaskEndAndStartsNoNewOne(t *testing.T) {
	s := newStage(t, parallelFile)
	c := s.start("check")
	first, second := s.next(), s.next()
	if first.words == "test" {
		first, second = second, first
	}
	first.end(3, "")
	second.end(0, "")
	more := s.next()
	if more.words != "test-more" {
		t.Errorf("%s began, want test-more", more.words)
	}
	more.end(0, "")
	output := s.expect(c, 3)
	if len(s.began) > 0 {
		t.Errorf("%s began after the failure", s.next().words)
	}
	expectText(t, output, "skipped")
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
  needs build
  version = run act version
  confirm "Publishes ${version}"
  run act publish ${version}
}

task build {
  run act build
}
`

func TestTheValueOfAQuestionRunsOnceBeforeEveryTask(t *testing.T) {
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

func TestNoTaskRunsWithoutAPersonToConfirm(t *testing.T) {
	s := newStage(t, confirmFile)
	_, order := s.perform(2, nil, "publish")
	expectOrder(t, order, "version")
}

func TestADryRunStartsNoProgramAndNeedsNone(t *testing.T) {
	s := newStage(t, strings.Replace(confirmFile, "run act build", "run missing-program", 1))
	output, order := s.perform(0, nil, "publish", "--dry-run")
	expectOrder(t, order)
	expectText(t, output, `asks "Publishes ${version}"`)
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

func TestACheckTriesAgainUntilTheProgramWorks(t *testing.T) {
	s := newStage(t, `
task start {
  check act ready {
    interval 1s
    timeout 1m
  }
  run act open
}
`)
	c := s.start("start")
	s.next().end(1, "not yet")
	s.next().end(0, "")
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

func TestAKnownWrongValueIsRefusedBeforeTheFirstStep(t *testing.T) {
	s := newStage(t, `
task call {
  param to: text
  run act first
  run ship env=${to}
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
  run ship env=${to}
  return "shipped"
}

function ship {
  param env: dev or production
  run act ${env}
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
  param env: staging or production
  param apps: list of text = []
  run act ${STAGE} ${env} ${apps...}
}
`, "STAGE=prodution")
	for _, one := range []struct{ words, want string }{
		{"deploy --env=stagin", "did you mean: staging"},
		{"deploy --env=staging", "did you mean: production"},
		{"deploy --env=staging --apps=", "--apps has no value"},
		{"deploy --dryrun", "did you mean: --dry-run"},
		{"deploy --dry_run", "did you mean: --dry-run"},
		{"deploy staging", "did you mean: --env=staging"},
		{"--env=staging deploy", "the name of the task comes first, as in dale TASK --env"},
	} {
		output, order := s.perform(2, nil, strings.Fields(one.words)...)
		expectOrder(t, order)
		expectText(t, output, one.want)
	}
}

// The words of a person come from outside, so no call may break dale.
func FuzzTheCommandLineGivesACallOrAnErrorOfDale(f *testing.F) {
	for _, seed := range []string{"", "--help", "--check\n--plain", "test\n--a=b\n--\n-x", "test\n--confirm=x", "-\n--\n="} {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, text string) {
		_, err := readCall(strings.Split(text, "\n"))
		var d diag.Diagnostic
		if err != nil && !(errors.As(err, &d) && d.Code == 2 && d.Message != "") {
			t.Errorf("%q gives %v", text, err)
		}
	})
}
