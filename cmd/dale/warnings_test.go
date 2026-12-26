package main

import (
	"regexp"
	"strings"
	"testing"
)

const warnedFile = `
env API_TOKEN: text = "none"

task ship {
  needs build
  confirm "Updates the live site"
  run act ship
}

task build {
  run pack
}

task fetch {
  run act fetch ${API_TOKEN}
}

task report {
  run fetch-all
}

task clean {
  run act clean
}

function pack {
  run act pack @root
}

function fetch-all {
  run act report ${API_TOKEN}
}
`

func TestACallSaysOnceHowManyWarningsItsTasksHaveBeforeItAsksOrRuns(t *testing.T) {
	const line = "1 warning in the tasks of this call. To see it, run \"dale --check\"\n"
	s := newStage(t, warnedFile)
	s.joined = true
	for _, one := range []struct {
		args   []string
		before string
	}{
		{[]string{"build"}, "build   done"},
		{[]string{"fetch"}, "fetch   done"},
		{[]string{"report"}, "report   done"},
		{[]string{"ship", "--confirm"}, "Updates the live site"},
		{[]string{"ship", "--dry-run"}, "1  build"},
	} {
		output, _ := s.perform(0, nil, one.args...)
		at, next := strings.Index(output, line), strings.Index(output, one.before)
		if at < 0 || next < at || strings.Count(output, "To see it") != 1 {
			t.Errorf("%v does not say it once before %q:\n%s", one.args, one.before, output)
		}
	}
}

func TestTheLinesForANameOfASecretWorkWhenAPersonCopiesThem(t *testing.T) {
	advice := regexp.MustCompile(`Write (.+) = …, and then (env .+)`)
	for name, other := range map[string]string{"db_password": "tag", "API_TOKEN": "tag", "DB_KEY": "db_key", "token": "my_token"} {
		before := "task t {\n  " + other + " = \"a\"\n"
		after := "  run act ${" + other + "} ${" + name + "}\n}\n"
		output, _ := newStage(t, before+"  env "+name+" = run act vault\n"+after).perform(0, nil, "--check")
		found := advice.FindStringSubmatch(output)
		if found == nil {
			t.Fatalf("%s has no advice:\n%s", name, output)
		}
		fixed := before + "  " + found[1] + " = run act vault\n  " + found[2] + "\n" + after
		output, _ = newStage(t, fixed).perform(0, nil, "--check")
		if strings.Contains(output, "warning") {
			t.Errorf("%s:\n%s", fixed, output)
		}
	}
}

func TestANameThatIsLeftOverIsAWarningAndStopsNothing(t *testing.T) {
	file := `
registry = "registry.example"

task build {
  param tag: text = "latest"
  for i in ["1", "2"] {
    print "again"
  }
}
`
	output, _ := newStage(t, file).perform(0, nil, "--check")
	for _, want := range []string{
		"File      ok, 1 task, 3 warnings", "tasks.dale:2:1  warning: registry is never used", "tasks.dale:5:9  warning: tag is never used",
		"tasks.dale:6:7  warning: i is never used\n  Cause: a step inside the for takes each item, as in print \"${i}\"",
	} {
		expectText(t, output, want)
	}
	s := newStage(t, file)
	s.joined = true
	output, _ = s.perform(0, nil, "build", "--tag=v1")
	expectText(t, output, "2 warnings in the tasks of this call")
	if strings.Count(output, "again\n") != 2 {
		t.Errorf("the steps did not run:\n%s", output)
	}
}

func TestAProgramWithTheNameOfATaskSaysSoWhenItFails(t *testing.T) {
	file := `
task act {
  run act
}

task release {
  run act
}

task quoted {
  run "act"
}
`
	for call, says := range map[string]bool{"release": true, "quoted": false, "act": false} {
		s := newStage(t, file)
		c := s.start(call)
		s.next().end(1, "")
		output := s.expect(c, 1)
		expectText(t, output, "act failed with exit code 1")
		if got := strings.Contains(output, "  Cause: act is also a task, and run starts a program"); got != says {
			t.Errorf("%s says it: %v, want %v\n%s", call, got, says, output)
		}
	}
}

func TestAWarningOutsideOfTheCallIsNotCounted(t *testing.T) {
	output, _ := newStage(t, warnedFile).perform(0, nil, "clean")
	if strings.Contains(output, "warning") {
		t.Errorf("clean has no warning:\n%s", output)
	}
}
