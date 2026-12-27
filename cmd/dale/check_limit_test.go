package main

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

const checksInside = `
task t {
  run up {
    timeout 3s
  }
}

task handles {
  run up {
    timeout 3s
    on error {
      fail "It is not up"
    }
  }
}

task deeper {
  run twice {
    timeout 3s
  }
}

task checks {
  check up {
    timeout 3s
  }
}

function up {
  check act {
    interval 1m
    timeout 5m
  }
}

function twice {
  check up {
    interval 1m
    timeout 5m
  }
}

task other {
  print "other"
}
`

func TestATimeoutAroundACheckShowsTheLastTryAndItsReason(t *testing.T) {
	const reason = "Cause: act failed with exit code 3\n"
	for task, want := range map[string][]string{
		"t":       {"error: up ran out of time after 3s\n", reason},
		"handles": {"error: It is not up\n", "Cause: up ran out of time after 3s\n"},
		"deeper":  {"error: twice ran out of time after 3s\n", reason},
		"checks":  {"error: check ran out of time after 3s\n", reason},
	} {
		for _, call := range []string{task, "with-" + task} {
			t.Run(call, func(t *testing.T) {
				t.Parallel()
				output := expectOnce(t, newStage(t, besides(checksInside, task)), call, 1)
				for _, line := range want {
					expectText(t, output, line)
				}
			})
		}
	}
}

// The time ends inside the first try here, so there is no reason yet, and its output is all that a person can see.
func TestATimeoutAroundACheckShowsTheTryThatItCuts(t *testing.T) {
	s := newStage(t, strings.Replace(checksInside, "check act {", "check act waits {", 1))
	output := expectOnce(t, s, "t", 1)
	expectText(t, output, "error: up ran out of time after 3s\n")
}

// A try that the time cuts before it writes says nothing, so the output is the one of the try that Cause names.
func TestATryThatTheTimeCutsInSilenceLeavesTheOutputOfTheOneBefore(t *testing.T) {
	const file = "task t {\n  check act {\n    interval 1ms\n    timeout 3s\n  }\n}\n\ntask uses {\n  check act {\n    interval 1ms\n    timeout 3s\n    on error {\n      print \"it said ${@output}\"\n      fail \"no\"\n    }\n  }\n}\n\ntask around {\n  run up {\n    timeout 3s\n  }\n}\n\nfunction up {\n  check act {\n    interval 1ms\n    timeout 5m\n  }\n}\n\ntask other {\n  print \"other\"\n}\n"
	for _, task := range []string{"t", "uses", "around"} {
		for _, call := range []string{task, "with-" + task} {
			t.Run(call, func(t *testing.T) {
				t.Parallel()
				s := newStage(t, besides(file, task))
				c := s.start(call)
				s.next().end(3, "an old try\n")
				s.next().end(7, keptLine+"\n")
				s.next() // it runs until the time ends
				output := s.expect(c, 1)
				if strings.Count(output, keptLine) != 1 || strings.Contains(output, "an old try") {
					t.Errorf("the output of the last try that ended is not there once:\n%s", output)
				}
				expectText(t, output, "Cause: act failed with exit code 7\n")
			})
		}
	}
}

func TestTheReasonOfATimeoutIsOfTheSameTryAsTheOutput(t *testing.T) {
	s := newStage(t, "task t {\n  check up {\n    interval 1ms\n    timeout 3s\n  }\n}\n\nfunction up {\n  run act first\n  check act second {\n    interval 1m\n    timeout 5m\n  }\n}\n")
	c := s.start("t")
	s.next().end(4, "an old reason\n")
	s.next().end(0, "")
	s.next().end(3, keptLine+"\n")
	output := s.expect(c, 1)
	expectText(t, output, keptLine)
	expectText(t, output, "Cause: act failed with exit code 3\n")
	if strings.Contains(output, "old reason") {
		t.Errorf("an older try appears:\n%s", output)
	}
}

func TestAnOnExitThatFailsInEachTryOfACheckIsSaidOnce(t *testing.T) {
	s := newStage(t, "task t {\n  check up {\n    interval 1ms\n    timeout 3s\n  }\n}\n\nfunction up {\n  on exit {\n    if not file \"ready\" exists {\n      fail \"the port stays open\"\n    }\n  }\n  run act\n}\n")
	expectTimes := func(c *startedDale, code, want int) {
		t.Helper()
		output := s.expect(c, code)
		if got := strings.Count(output, "the port stays open"); got != want {
			t.Errorf("the error of the on exit appears %d times, want %d:\n%s", got, want, output)
		}
	}
	c := s.start("t")
	s.next().end(3, "")
	s.next().end(3, "")
	s.next() // it runs until the time ends
	expectTimes(c, 1, 1)

	c = s.start("t")
	s.next().end(3, "")
	works := s.next()
	if err := os.WriteFile(filepath.Join(s.folder, "ready"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	works.end(0, "")
	expectTimes(c, 0, 0)
}

func TestACtrlCShowsNoTryOfACheck(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Go cannot send Ctrl-C to one program on Windows")
	}
	s := newStage(t, strings.ReplaceAll(checksInside, "timeout 3s", "timeout 1m"))
	for _, call := range []string{"t", "checks"} {
		c := s.start(call)
		s.next().end(3, keptLine+"\n")
		time.Sleep(200 * time.Millisecond) // nothing tells the test that dale waits for the next try
		if err := c.cmd.Process.Signal(os.Interrupt); err != nil {
			t.Fatal(err)
		}
		if output := s.expect(c, interruptedCode); strings.Contains(output, keptLine) || strings.Contains(output, "exit code 3") {
			t.Errorf("%s shows a try:\n%s", call, output)
		}
	}
}
