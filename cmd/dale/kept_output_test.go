package main

import (
	"os"
	"runtime"
	"strings"
	"testing"
	"time"
)

// keptLine is what the program of these tests writes. No line of a file has it.
const keptLine = "why it broke"

const keepsAndFails = `
task name {
  x = run act
  print x
}

task block {
  run act {
    print @output
  }
}

task no-use {
  run act {
    on error {
      print "goes on"
    }
    print @output
  }
}

task asks {
  run act {
    on error {
      if @output is "already there" {
        return
      }
      fail "no build"
    }
  }
}

task prints {
  run act {
    on error {
      print @output
      fail "no build"
    }
  }
}

task prints-in-if {
  run act {
    on error {
      if @output is not "" {
        fail "It said: ${@output}"
      }
    }
  }
}

task quiet-block {
  quiet run act {
    print @output
  }
}

task quiet-prints {
  quiet run act {
    on error {
      print @output
    }
  }
}

task quiet-call {
  quiet run keeps
}

function keeps {
  x = run act
  print x
}

task tries {
  check keeps {
    interval 1m
    timeout 2s
  }
}

task tries-prints {
  check act {
    interval 1m
    timeout 2s
    on error {
      print @output
      fail "no build"
    }
  }
}

task other {
  print "other"
}
`

// besides gives each task a call where it runs in parallel with another one.
func besides(file string, tasks ...string) string {
	for _, task := range tasks {
		file += "\ntask with-" + task + " {\n  needs parallel {\n    " + task + "\n    other\n  }\n}\n"
	}
	return file
}

// expectOnce runs a call whose only program writes the line and fails, and wants to see the line one time.
func expectOnce(t *testing.T, s *stage, call string, code int) string {
	t.Helper()
	return expectTimes(t, s, call, code, 1)
}

func expectTimes(t *testing.T, s *stage, call string, code, times int) string {
	t.Helper()
	c := s.start(call)
	s.next().end(3, keptLine+"\n")
	output := s.expect(c, code)
	if got := strings.Count(output, keptLine); got != times {
		t.Errorf("the output of the program appears %d times, want %d:\n%s", got, times, output)
	}
	return output
}

func TestTheKeptOutputOfAProgramThatFailsAppearsOnce(t *testing.T) {
	codes := map[string]int{
		"name": 3, "block": 3, "no-use": 0, "asks": 1, "prints": 1, "prints-in-if": 1,
		"quiet-block": 3, "quiet-prints": 0, "quiet-call": 3, "tries": 1, "tries-prints": 1,
	}
	var tasks []string
	for task := range codes {
		tasks = append(tasks, task)
	}
	for where, env := range map[string][]string{"on a computer": nil, "in GitHub Actions": {"CI=true", "GITHUB_ACTIONS=true"}} {
		for task, code := range codes {
			for _, call := range []string{task, "with-" + task} {
				times := 1
				if call == "with-asks" {
					times = 2 // before its on error, and beside the error at the end
				}
				t.Run(call+" "+where, func(t *testing.T) {
					t.Parallel()
					expectTimes(t, newStage(t, besides(keepsAndFails, tasks...), env...), call, code, times)
				})
			}
		}
	}
}

func TestTheKeptOutputOfAProgramThatWorksDoesNotAppear(t *testing.T) {
	s := newStage(t, besides("task a {\n  x = run act\n  run act ${x} {\n    y = @output\n    run act ${y}\n  }\n}\n\ntask other {\n  print \"other\"\n}\n", "a"))
	for _, call := range []string{"a", "with-a"} {
		c := s.start(call)
		for range 3 {
			s.next().end(0, keptLine+"\n")
		}
		// The last program is no kept one, so its line is the only one.
		if output := s.expect(c, 0); strings.Count(output, keptLine) != 1 {
			t.Errorf("%s shows an output that a name has:\n%s", call, output)
		}
	}
}

func TestAKeptOutputThatRanOutOfTimeAppearsAlsoIfTheOnErrorUsesIt(t *testing.T) {
	const file = "task a {\n  run act waits {\n    timeout 2s\n    on error {\n      print @output\n      fail \"too slow\"\n    }\n  }\n}\n\ntask other {\n  print \"other\"\n}\n"
	for _, step := range []string{"run act", "quiet run act", "check act"} {
		t.Run(step, func(t *testing.T) {
			t.Parallel()
			s := newStage(t, besides(strings.Replace(file, "run act", step, 1), "a"))
			expectOnce(t, s, "a", 1)
			expectTimes(t, s, "with-a", 1, 2) // again beside the error, at the end
		})
	}
}

// The lines of a parallel task that fail wait for the end, but the ones that the file handles belong to that moment.
func TestAHandledFailureOfAParallelTaskAppearsBeforeItsOnErrorAndNotAtTheEnd(t *testing.T) {
	const says = " {\n    on error {\n      print \"handled\"\n    }\n  }\n"
	const asks = " {\n    on error {\n      if @output is \"\" {\n        print \"empty\"\n      } else {\n        print \"handled\"\n      }\n    }\n    print @output\n  }\n"
	for name, steps := range map[string]string{
		"quiet":                 "  quiet run act" + says,
		"a question about it":   "  run act" + asks,
		"quiet and a question":  "  quiet run act" + asks,
		"a plain run":           "  run act" + says,
		"a function":            "  quiet run f" + says,
		"in an on exit":         "  on exit {\n  quiet run act" + says + "  }\n  print \"body\"\n",
		"plain, in an on exit":  "  on exit {\n  run act" + says + "  }\n  print \"body\"\n",
		"in another on error":   "  run nosuchprogram {\n    on error {\n  quiet run act" + says + "    }\n  }\n",
		"in an on error of one": "  run g {\n    on error {\n      print \"g failed\"\n    }\n  }\n",
	} {
		t.Run(name, func(t *testing.T) {
			s := newStage(t, besides("task a {\n"+steps+"}\n\nfunction f {\n  run act\n}\n\nfunction g {\n  on exit {\n  quiet run act"+says+"  }\n  fail \"no\"\n}\n\ntask other {\n  print \"other\"\n}\n", "a"))
			s.joined = true
			output := expectOnce(t, s, "with-a", 0)
			if strings.Index(output, keptLine) > strings.Index(output, "handled\n") {
				t.Errorf("the output comes after its on error:\n%s", output)
			}
		})
	}
}

// The lines of the other tasks are between the output and the end, so the error there needs the reason beside it.
func TestAnOnErrorOfAParallelTaskThatFailsRepeatsTheOutputBesideItsErrorAtTheEnd(t *testing.T) {
	for name, steps := range map[string]string{
		"quiet":       "  quiet run act {\n    on error {\n      print \"cleaning\"\n      fail \"no lint\"\n    }\n  }\n",
		"a plain run": "  run act {\n    on error {\n      print \"cleaning\"\n      fail \"no lint\"\n    }\n  }\n",
		"a function":  "  quiet run f {\n    on error {\n      print \"cleaning\"\n      fail \"no lint\"\n    }\n  }\n",
	} {
		t.Run(name, func(t *testing.T) {
			s := newStage(t, besides("task a {\n"+steps+"}\n\nfunction f {\n  run act\n}\n\ntask other {\n  print \"other\"\n}\n", "a"))
			s.joined = true
			output := expectTimes(t, s, "with-a", 1, 2)
			above, end, _ := strings.Cut(output, "cleaning\n")
			expectText(t, above, keptLine+"\n")
			expectText(t, end, "Output of act, from a\n  "+keptLine+"\n")
			expectText(t, end, "error: no lint\n")
		})
	}
}

// The error of an on exit is whole where it happens. Only an output is far from the error of its task at the end.
func TestTheErrorOfAnOnExitInAHandledCallOfAParallelTaskAppearsOnceAndBeforeTheOnError(t *testing.T) {
	s := newStage(t, besides("task a {\n  run f {\n    on error {\n      print \"cleaning\"\n      fail \"no lint\"\n    }\n  }\n}\n\nfunction f {\n  on exit {\n    fail \"the port stays open\"\n  }\n  run act\n}\n\ntask other {\n  print \"other\"\n}\n", "a"))
	s.joined = true
	for said, end := range map[string]string{"": "From a\ntasks.dale:5:7  error: no lint\n", keptLine + "\n": "Output of act, from a\n  " + keptLine + "\n\ntasks.dale:5:7  error: no lint\n"} {
		c := s.start("with-a")
		s.next().end(3, said)
		output := s.expect(c, 1)
		above, below, _ := strings.Cut(output, "cleaning\n")
		expectText(t, above, "From a\ntasks.dale:12:5  error: the port stays open\n")
		expectText(t, below, end)
		if strings.Contains(below, "the port stays open") {
			t.Errorf("the error of the on exit appears again:\n%s", output)
		}
	}
}

// The first failure is still open while its on exit runs, so what the on exit handles does not take it away.
func TestAFailureThatAnOnExitHandlesLeavesTheOneOfItsParallelTaskAtTheEnd(t *testing.T) {
	for _, first := range []string{"run act", "quiet run act"} {
		s := newStage(t, besides("task a {\n  on exit {\n    quiet run act clean {\n      on error {\n        print \"handled\"\n      }\n    }\n  }\n  "+first+"\n}\n\ntask other {\n  print \"other\"\n}\n", "a"))
		s.joined = true
		c := s.start("with-a")
		s.next().end(3, "the first reason\n")
		s.next().end(4, keptLine+"\n")
		output := s.expect(c, 3)
		_, end, _ := strings.Cut(output, "handled\n")
		expectText(t, end, "Output of act, from a\n")
		expectText(t, end, "the first reason\n")
		expectText(t, end, "error: act failed with exit code 3\n")
		if strings.Contains(end, keptLine) || strings.Count(output, keptLine) != 1 {
			t.Errorf("%s: the handled failure is at the end, or not there once:\n%s", first, output)
		}
	}
}

func TestTheKeptOutputOfASecretNeverAppears(t *testing.T) {
	for name, file := range map[string]string{
		"name of a run":          "task a {\n  t: secret = run act\n  run act ${t}\n}\n",
		"function that gives it": "task a {\n  t: secret = run f\n  run act ${t}\n}\n\nfunction f {\n  run act {\n    return @output\n  }\n}\n",
		"name in the block":      "task a {\n  run act {\n    t: secret = @output\n    run act ${t}\n  }\n}\n",
		"piece of it":            "task a {\n  run act {\n    t: secret = \"x${@output}\"\n    run act ${t}\n  }\n}\n",
		"variable":               "task a {\n  env API: secret = \"\"\n  run act {\n    API = @output\n    run act ${API}\n  }\n}\n",
		"list":                   "task a {\n  ts: list of secret = []\n  run act {\n    list ts add @output\n  }\n  run act ${ts...}\n}\n",
		"param of a function":    "task a {\n  run act {\n    run f t=${@output}\n  }\n}\n\nfunction f {\n  param t: secret\n  run act ${t}\n}\n",
	} {
		file = besides(file+"\ntask other {\n  print \"other\"\n}\n", "a")
		for _, quiet := range []bool{false, true} {
			title := name
			if quiet {
				if !strings.Contains(file, "  run act {") {
					continue
				}
				title, file = "quiet, "+name, strings.Replace(file, "  run act {", "  quiet run act {", 1)
			}
			t.Run(title, func(t *testing.T) {
				s := newStage(t, file)
				for _, call := range []string{"a", "with-a"} {
					c := s.start(call)
					s.next().end(3, token+"\n")
					s.expect(c, 3) // it fails if the token is there
				}
			})
		}
	}
}

func TestTheKeptOutputThatAppearsHidesTheSecretsInIt(t *testing.T) {
	s := newStage(t, besides("task a {\n  env TOKEN: secret\n  run act ${TOKEN} {\n    print @output\n  }\n}\n\ntask other {\n  print \"other\"\n}\n", "a"), "TOKEN="+token)
	for _, call := range []string{"a", "with-a"} {
		c := s.start(call)
		s.next().end(3, "it is "+token+"\n")
		expectText(t, s.expect(c, 3), "it is ***\n")
	}
}

func TestAKeptOutputThatIsTooBigDoesNotFillTheScreen(t *testing.T) {
	s := newStage(t, besides(keepsAndFails, "block", "quiet-block"))
	for _, call := range []string{"name", "block", "with-block", "quiet-block", "with-quiet-block"} {
		c := s.start(call)
		s.next().end(3, strings.Repeat(keptLine+"\n", 16<<20/len(keptLine)))
		output := s.expect(c, 2)
		expectText(t, output, "the output of act is too big")
		if strings.Contains(output, keptLine) {
			t.Errorf("%s shows %d bytes", call, len(output))
		}
	}
}

func TestCtrlCShowsNoKeptOutput(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Go cannot send Ctrl-C to one program on Windows")
	}
	file := "task a {\n  run act waits {\n    print @output\n  }\n}\n\ntask other {\n  run act other\n}\n"
	s := newStage(t, besides(file, "a"))
	for _, call := range []string{"a", "with-a"} {
		c := s.start(call)
		r := s.next()
		if r.words == "other" {
			r = s.next()
		}
		r.end(3, keptLine+"\n")
		time.Sleep(200 * time.Millisecond) // nothing tells the test that dale has the line
		if err := c.cmd.Process.Signal(os.Interrupt); err != nil {
			t.Fatal(err)
		}
		time.Sleep(100 * time.Millisecond) // the program ends only after dale got the signal
		r.conn.Close()
		if output := s.expect(c, interruptedCode); strings.Contains(output, keptLine) {
			t.Errorf("%s shows the output:\n%s", call, output)
		}
	}
}
