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
	c := s.start(call)
	s.next().end(3, keptLine+"\n")
	output := s.expect(c, code)
	if got := strings.Count(output, keptLine); got != 1 {
		t.Errorf("the output of the program appears %d times, want 1:\n%s", got, output)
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
				t.Run(call+" "+where, func(t *testing.T) { expectOnce(t, newStage(t, besides(keepsAndFails, tasks...), env...), call, code) })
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
	s := newStage(t, besides(file, "a"))
	for _, call := range []string{"a", "with-a"} {
		expectOnce(t, s, call, 1)
	}
}

func TestTheKeptOutputOfASecretNeverAppears(t *testing.T) {
	for name, file := range map[string]string{
		"name of a run":           "task a {\n  t: secret = run act\n  run act ${t}\n}\n",
		"function that gives it":  "task a {\n  t: secret = run f\n  run act ${t}\n}\n\nfunction f {\n  run act {\n    return @output\n  }\n}\n",
		"name in the block":       "task a {\n  run act {\n    t: secret = @output\n    run act ${t}\n  }\n}\n",
		"name that looks like it": "task a {\n  run act {\n    api_key = @output\n    run act ${api_key}\n  }\n}\n",
		"piece of it":             "task a {\n  run act {\n    t: secret = \"x${@output}\"\n    run act ${t}\n  }\n}\n",
		"variable":                "task a {\n  run act {\n    env API_TOKEN = @output\n    run act\n  }\n}\n",
		"list":                    "task a {\n  ts: list of secret = []\n  run act {\n    list ts add @output\n  }\n  run act ${ts...}\n}\n",
		"param of a function":     "task a {\n  run act {\n    run f t=${@output}\n  }\n}\n\nfunction f {\n  param t: secret\n  run act ${t}\n}\n",
	} {
		file = besides(file+"\ntask other {\n  print \"other\"\n}\n", "a")
		for _, quiet := range []bool{false, true} {
			title := name
			if quiet {
				if !strings.Contains(file, "{\n  run act {") {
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
