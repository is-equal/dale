//go:build unix

package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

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
		output := s.expect(s.start("t"), 2)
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
	for task, one := range map[string]struct{ output, want string }{
		"bytes":  {"a\x00b", "an argument has a null byte"},
		"many":   {strings.Repeat("x", 4<<20), "its arguments are longer than this system accepts"},
		"format": {"", "the file cannot run on this system"},
	} {
		c := s.start(task)
		if task != "format" {
			s.next().end(0, one.output)
		}
		output := s.expect(c, 2)
		expectText(t, output, "cannot start")
		expectText(t, output, one.want)
		if len(output) > 10_000 {
			t.Errorf("%s: the error has %d bytes", task, len(output))
		}
	}
}
