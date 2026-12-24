package main

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// lines runs a task with the two outputs in one place, and gives what comes before the result.
func (s *stage) lines(task string) []string {
	s.t.Helper()
	s.joined = true
	output, _ := s.perform(0, nil, task)
	text, _, _ := strings.Cut(output, "\n\n")
	return strings.Split(strings.TrimSpace(text), "\n")
}

func expectLines(t *testing.T, got []string, want ...string) {
	t.Helper()
	if !slices.Equal(got, want) {
		t.Errorf("the output is %q, want %q", got, want)
	}
}

func TestATaskThatStartsNoProgramHasItsPlaceInTheCounter(t *testing.T) {
	s := newStage(t, `
task publish {
  needs setup
  needs group
  run act publish
}

task setup {
  if not program act exists {
    run ./install.sh
  }
}

task group {
  needs lint
}

task lint {
  run act lint
}
`)
	expectLines(t, s.lines("publish"), "▸ lint  2 of 4", "▸ publish  4 of 4")
}

func TestTheLastOfTheParallelTasksHasTheTotalInTheCounter(t *testing.T) {
	s := newStage(t, `
task check {
  needs parallel {
    silent
    lint
    test
  }
  run act check
}

task silent {
  state = "ready"
  if state is "broken" {
    run act repair
  }
}

task lint {
  run act lint
}

task test {
  run act test
}
`)
	got := s.lines("check")
	if last := got[len(got)-1]; last != "▸ check  4 of 4" {
		t.Errorf("the last line is %q:\n%q", last, got)
	}
}

func TestTheLineOfAnItemComesBeforeItsFirstOutput(t *testing.T) {
	s := newStage(t, `
task with-program {
  for app in ["site", "admin"] {
    print "before ${app}"
    run act ${app}
    print "after ${app}"
  }
  print "end"
}

task only-print {
  for app in ["site", "admin"] {
    print "hello ${app}"
  }
}

task some-silent {
  for app in ["site", "docs", "admin"] {
    if app is not "docs" {
      print "hello ${app}"
    }
  }
}
`)
	for task, want := range map[string][]string{
		"with-program": {
			"▸ site  1 of 2", "before site", "after site", "▸ admin  2 of 2", "before admin", "after admin", "end",
		},
		"only-print":  {"▸ site  1 of 2", "hello site", "▸ admin  2 of 2", "hello admin"},
		"some-silent": {"▸ site  1 of 3", "hello site", "▸ admin  3 of 3", "hello admin"},
	} {
		t.Run(task, func(t *testing.T) {
			s.t = t
			expectLines(t, s.lines(task), want...)
		})
	}
}

func TestTheLineOfATaskComesBeforeItsFirstOutput(t *testing.T) {
	s := newStage(t, `
task publish {
  needs setup
  print "before"
  run act publish
}

task setup {
  for path in folder "migrations" glob "*.sql" {
    run act ${path}
  }
  print "ready"
}
`)
	if err := os.Mkdir(filepath.Join(s.folder, "migrations"), 0o700); err != nil {
		t.Fatal(err)
	}
	expectLines(t, s.lines("publish"),
		"▸ setup  1 of 2", "▸ migrations/*.sql: no files", "ready", "▸ publish  2 of 2", "before")
}

func TestTheLinesOfAParallelTaskHaveItsNameAlsoTheOnesOfItsItems(t *testing.T) {
	s := newStage(t, `
task all {
  needs parallel {
    web
    api
  }
}

task web {
  for app in ["site", "admin"] {
    print "before ${app}"
    run act ${app}
  }
}

task api {
  for path in folder "migrations" glob "*.sql" {
    print path
  }
  for app in ["site", "admin"] {
    print "before ${app}"
    run act ${app}
  }
}
`)
	if err := os.Mkdir(filepath.Join(s.folder, "migrations"), 0o700); err != nil {
		t.Fatal(err)
	}
	items := []string{"▸ site  1 of 2", "before site", "▸ admin  2 of 2", "before admin"}
	want := map[string][]string{"web": items, "api": append([]string{"▸ migrations/*.sql: no files"}, items...)}

	got := map[string][]string{}
	for _, line := range s.lines("all") {
		if name, text, found := strings.Cut(line, " | "); found {
			got[name] = append(got[name], text)
		} else if !strings.HasPrefix(line, "▸ web  ") && !strings.HasPrefix(line, "▸ api  ") {
			t.Errorf("a line has no name: %q", line)
		}
	}
	for name, lines := range want {
		expectLines(t, got[name], lines...)
	}

	s.env = append(s.env, "GITHUB_ACTIONS=true")
	log := strings.Join(s.lines("all"), "\n") + "\n"
	for name, lines := range want {
		group := "::group::Output of " + name + "\n" + strings.Join(lines, "\n") + "\n::endgroup::\n"
		if !strings.Contains(log, group) {
			t.Errorf("the log has no group\n%s\nin\n%s", group, log)
		}
	}
}
