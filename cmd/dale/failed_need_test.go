package main

import (
	"regexp"
	"strings"
	"testing"
)

// expectRow finds the row of a task in the final list, whose columns line up with spaces.
func expectRow(t *testing.T, output string, columns ...string) {
	t.Helper()
	parts := make([]string, len(columns))
	for i, column := range columns {
		parts[i] = regexp.QuoteMeta(column)
	}
	if !regexp.MustCompile(`(?m)^` + strings.Join(parts, ` {3,}`) + `$`).MatchString(output) {
		t.Errorf("the output has no row %q:\n%s", columns, output)
	}
}

// docs/language.md, section 3.4 item 3: a task whose need failed failed too, with the need that failed. The code stays the
// one of the need.
func TestATaskWhoseNeedFailedFailedTooAndSaysWhichNeed(t *testing.T) {
	s := newStage(t, `
task publish {
  needs build
  run act publish
}

task build {
  tag = run act tag
  needs test
  run act build ${tag}
}

task test {
  run act test
}
`)
	output, order := s.perform(1, []string{"test"}, "publish", "--plain")
	expectOrder(t, order, "tag", "test")
	expectRow(t, output, "build", "failed", "because test failed")
	expectRow(t, output, "publish", "failed", "because build failed")
	if strings.Contains(output, "skipped") {
		t.Errorf("a task whose need failed is skipped:\n%s", output)
	}
}

// docs/language.md, section 3.4 item 3: in a needs parallel, the task that asked names the first need that failed in the
// order of the file, and a need that only did not run makes no failure.
func TestATaskWhoseNeedsInParallelFailedNamesTheFirstOneInTheFile(t *testing.T) {
	s := newStage(t, `
task check {
  needs parallel {
    lint
    test
    types
  }
  run act report
}

task lint {
  run act lint
}

task test {
  run act test
}

task types {
  run act types
}

task deploy {
  needs check
  needs other
}

task other {
  run act other
}
`)
	output, _ := s.perform(1, []string{"test", "types"}, "deploy", "--plain")
	expectRow(t, output, "check", "failed", "because test failed")
	expectRow(t, output, "deploy", "failed", "because check failed")
	expectRow(t, output, "other", "skipped")
}

// docs/language.md, section 4.2, steps in --dry-run, item 9: the plan says that a task fails if a needs of it surely runs and
// a task of it surely fails, because the run gives it the state failed.
func TestADryRunSaysThatATaskFailsBelowANeedThatSurelyFails(t *testing.T) {
	s := newStage(t, `
task a {
  needs parallel {
    top
    later
  }
}

task top {
  needs d
  run act top
}

task later {
  v = run act v
  needs d
  run act ${v}
}

task d {
  fail "never ready"
}
`)
	s.expectPlan(`
  At the same time
    1  d
         fail "never ready"
    2  top, after 1   fails because d fails
    3  later   fails because d fails
         v = run act v
         needs d
  4  a   fails because top fails
`, "a")
}
