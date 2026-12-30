//go:build unix

package main

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// As a shell: 126 for a file that is found and cannot run, 127 for one that is not found, and 2 before the start. The
// plan cannot know that the first line of a script asks for a missing program, so that one is 126 also in the first step.
// Windows has no first line of a script and no right to run, so there the plan refuses all three.
func TestAFileThatCannotRunGives126InTheMiddleOfATask(t *testing.T) {
	for program, early := range map[string]int{"./x.sh": 2, "./src": 2, "./nope.sh": 126} {
		t.Run(program, func(t *testing.T) {
			s := newStage(t, "task late {\n  v = run act get\n  if v is \"\" {\n    run "+program+"\n  }\n}\ntask early {\n  run "+program+"\n}\n")
			err := errors.Join(
				os.WriteFile(filepath.Join(s.folder, "x.sh"), []byte("#!/bin/sh\n"), 0o600),
				os.WriteFile(filepath.Join(s.folder, "nope.sh"), []byte("#!/bin/nope\n"), 0o700),
				os.Mkdir(filepath.Join(s.folder, "src"), 0o700),
			)
			if err != nil {
				t.Fatal(err)
			}
			_, order := s.perform(126, nil, "late")
			expectOrder(t, order, "get")
			_, order = s.perform(early, nil, "early")
			expectOrder(t, order)
		})
	}
}

func TestAScriptWhoseFirstLineAsksForAMissingProgramSaysWhichOne(t *testing.T) {
	s := newStage(t, "task t {\n  run ./x.sh\n}\n")
	for content, want := range map[string]string{
		"#!/no/bash\n":          "the first line of the file asks for /no/bash, which does not exist",
		"#! /no/env bash -e\n":  "the first line of the file asks for /no/env, which does not exist",
		"#!no/bash\n":           "the first line of the file asks for no/bash, which does not exist",
		"#!/bin/sh\r\necho\r\n": `the first line of the file asks for "/bin/sh\r", because its lines end in CRLF. Save the file with LF`,
	} {
		if err := os.WriteFile(filepath.Join(s.folder, "x.sh"), []byte(content), 0o700); err != nil {
			t.Fatal(err)
		}
		output := s.expect(s.start("t"), 126)
		expectText(t, output, "error: x.sh cannot start\n  Cause: "+want+"\n")
	}
}

func TestAProgramThatCannotStartSaysTheRealReason(t *testing.T) {
	s := newStage(t, `
task bytes {
  x = run act
  run act ${x} {
    stdin x
  }
}

task many {
  x = run act
  run act ${x}
}

task format {
  run ./data
}
`)
	if err := os.WriteFile(filepath.Join(s.folder, "data"), []byte("\x01\x02\x03\x04"), 0o700); err != nil {
		t.Fatal(err)
	}
	// One argument of 4 MB is above the limit of macOS (ARG_MAX, 1 MB) and of Linux (MAX_ARG_STRLEN, 128 KB). Bash gives
	// 126 for it, as for a file that it cannot start.
	for task, one := range map[string]struct {
		output, want string
		code         int
	}{
		"bytes":  {"a\x00b", "an argument has a null byte", 2},
		"many":   {strings.Repeat("x", 4<<20), "its arguments are longer than this system accepts", 126},
		"format": {"", "the file cannot run on this system", 126},
	} {
		c := s.start(task)
		if task != "format" {
			s.next().end(0, one.output)
		}
		output := s.expect(c, one.code)
		expectText(t, output, "cannot start")
		expectText(t, output, one.want)
		if len(output) > 10_000 {
			t.Errorf("%s: the error has %d bytes", task, len(output))
		}
	}
}
