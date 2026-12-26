package main

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func TestATimeoutReachesTheProgramsOfAFunctionAndItsOnExitStillRuns(t *testing.T) {
	s := newStage(t, `
task t {
  run outer {
    timeout 1s
  }
  run act never
}

function outer {
  run inner
}

function inner {
  on exit {
    run act cleanup
  }
  run act hangs
  run act never
}
`)
	c := s.start("t")
	hangs, cleanup := s.next(), s.next()
	expectOrder(t, []string{hangs.words, cleanup.words}, "hangs", "cleanup")
	cleanup.end(0, "")
	expectText(t, s.expect(c, 1), "outer ran out of time after 1s")
}

func TestACallCanIgnoreWhatAFunctionGivesBack(t *testing.T) {
	s := newStage(t, `
task t {
  run make-image
  run make-image {
    print "it worked"
  }
  run act push
}

function make-image {
  run act build
  return "sha256:1"
}
`)
	output, order := s.perform(0, nil, "t")
	expectOrder(t, order, "build", "build", "push")
	expectText(t, output, "it worked")
}

func TestACtrlCDoesNotStopAFunctionOfAnOnExit(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Go cannot send Ctrl-C to one program on Windows")
	}
	s := newStage(t, `
task t {
  on exit {
    run clean
  }
  run act
}

function clean {
  run act first
  run act second
}
`)
	c := s.start("t")
	s.next().end(0, "")
	first := s.next()
	if err := c.cmd.Process.Signal(os.Interrupt); err != nil {
		t.Fatal(err)
	}
	time.Sleep(100 * time.Millisecond) // the program answers only after dale got the signal
	first.end(0, "")
	second := s.next()
	expectOrder(t, []string{first.words, second.words}, "first", "second")
	second.end(0, "")
	s.expect(c, interruptedCode)
}

func TestAFunctionInsideOneThatGivesASecretShowsNoOutput(t *testing.T) {
	s := newStage(t, `
task t {
  key: secret = run outer
  run act ${key}
}

function outer {
  got = run inner
  return got
}

function inner {
  got = run act mint
  return got
}
`)
	c := s.start("t")
	s.next().end(1, token+"\n") // a failure shows the output of a program
	expectText(t, s.expect(c, 1), "act failed with exit code 1")
}

func TestAQuietHidesTheOutputOfAFunctionInsideTheFunction(t *testing.T) {
	s := newStage(t, `
task t {
  quiet run outer
}

function outer {
  run inner
}

function inner {
  run act
  print "a line of dale"
}
`)
	c := s.start("t")
	s.next().end(0, "a line of the program\n")
	if output := s.expect(c, 0); strings.Contains(output, "a line of") {
		t.Errorf("quiet shows the output:\n%s", output)
	}
}

func TestAFunctionRunsInTheRootAndNotInTheFolderOfItsCaller(t *testing.T) {
	s := newStage(t, "task t {\n  in \"web\" {\n    run f\n  }\n}\n\nfunction f {\n  run ./act from the root\n}\n")
	if err := os.Mkdir(filepath.Join(s.folder, "web"), 0o700); err != nil {
		t.Fatal(err)
	}
	install(t, s.folder, "act")
	_, order := s.perform(0, nil, "t")
	expectOrder(t, order, "from the root")
}
