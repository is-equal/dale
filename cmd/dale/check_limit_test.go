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

// untilTheTimeEnds answers each act of a call with a timeout of 3s, where nil runs until dale ends it. On a busy computer
// the acts can begin too late, and then the call says nothing about the rule, so it runs again with more time.
func untilTheTimeEnds(t *testing.T, file, call string, answers ...func(*running)) string {
	t.Helper()
	for _, limit := range []time.Duration{3 * time.Second, 9 * time.Second, 27 * time.Second} {
		s := newStage(t, strings.ReplaceAll(file, "timeout 3s", "timeout "+limit.String()))
		began := time.Now()
		c := s.start(call)
		answered := 0
		for answered < len(answers) {
			select {
			case r := <-s.began:
				if answers[answered] != nil {
					answers[answered](r)
				}
				answered++
				continue
			case <-c.ended:
			}
			break
		}
		isEarly := time.Since(began) < limit/2 // so that dale has the other half to see the last answer
		output := s.expect(c, 1)
		if answered == len(answers) && isEarly {
			return output
		}
	}
	t.Fatal("the programs never began in time")
	return ""
}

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
				times := 1
				if call == "with-handles" {
					times = 2 // before its on error, and beside the error at the end
				}
				output := expectTimes(t, newStage(t, besides(checksInside, task)), call, 1, times)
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
				output := untilTheTimeEnds(t, besides(file, task), call, gives(3, "an old try\n"), gives(7, keptLine+"\n"), nil)
				if strings.Count(output, keptLine) != 1 || strings.Contains(output, "an old try") {
					t.Errorf("the output of the last try that ended is not there once:\n%s", output)
				}
				expectText(t, output, "Cause: act failed with exit code 7\n")
			})
		}
	}
}

func TestTheReasonOfATimeoutIsOfTheSameTryAsTheOutput(t *testing.T) {
	const file = "task t {\n  check up {\n    interval 1ms\n    timeout 3s\n  }\n}\n\nfunction up {\n  run act first\n  check act second {\n    interval 1m\n    timeout 5m\n  }\n}\n"
	output := untilTheTimeEnds(t, file, "t", gives(4, "an old reason\n"), gives(0, ""), gives(3, keptLine+"\n"))
	expectText(t, output, keptLine)
	expectText(t, output, "Cause: act failed with exit code 3\n")
	if strings.Contains(output, "old reason") {
		t.Errorf("an older try appears:\n%s", output)
	}
}

func TestAnOnExitThatFailsInEachTryOfACheckIsSaidOnce(t *testing.T) {
	const file = "task t {\n  check up {\n    interval 1ms\n    timeout 3s\n  }\n}\n\nfunction up {\n  on exit {\n    if not file \"ready\" exists {\n      fail \"the port stays open\"\n    }\n  }\n  run act\n}\n"
	expectErrors := func(output string, want int) {
		t.Helper()
		if got := strings.Count(output, "the port stays open"); got != want {
			t.Errorf("the error of the on exit appears %d times, want %d:\n%s", got, want, output)
		}
	}
	expectErrors(untilTheTimeEnds(t, file, "t", gives(3, ""), gives(3, ""), nil), 1)

	s := newStage(t, strings.Replace(file, "timeout 3s", "timeout 1m", 1))
	c := s.start("t")
	s.next().end(3, "")
	works := s.next()
	if err := os.WriteFile(filepath.Join(s.folder, "ready"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	works.end(0, "")
	expectErrors(s.expect(c, 0), 0)
}

// A failure that the function handled is of the try that worked, so its on exit still says what it left.
func TestATryThatWorksSaysTheErrorOfAnOnExitInItBeforeTheNextStep(t *testing.T) {
	s := newStage(t, besides("task t {\n  check up {\n    interval 1ms\n    timeout 1m\n  }\n  print \"next step\"\n}\n\nfunction up {\n  run g {\n    on error {\n      print \"handled\"\n    }\n  }\n  run act last\n}\n\nfunction g {\n  on exit {\n    fail \"the port stays open\"\n  }\n  run act first\n}\n\ntask other {\n  print \"other\"\n}\n", "t"))
	s.joined = true
	for _, call := range []string{"t", "with-t"} {
		c := s.start(call)
		for _, code := range []int{3, 4, 3, 0} { // first and last of two tries
			s.next().end(code, "")
		}
		output := s.expect(c, 0)
		above, _, _ := strings.Cut(output, "next step\n")
		if strings.Count(output, "the port stays open") != 1 || !strings.Contains(above, "the port stays open") {
			t.Errorf("%s: the error of the on exit is not there once, before the next step:\n%s", call, output)
		}
	}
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
