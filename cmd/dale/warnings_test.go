package main

import (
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

func TestAWarningOutsideOfTheCallIsNotCounted(t *testing.T) {
	output, _ := newStage(t, warnedFile).perform(0, nil, "clean")
	if strings.Contains(output, "warning") {
		t.Errorf("clean has no warning:\n%s", output)
	}
}
