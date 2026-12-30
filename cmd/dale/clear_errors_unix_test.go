//go:build unix

package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestAScriptWithoutTheLineThatSaysWhatRunsItSaysSo(t *testing.T) {
	for text, want := range map[string]string{
		"echo hello\n": "Cause: the file has no first line that says what runs it, such as #!/bin/sh\n",
		"":             "Cause: the file is empty\n",
		"\x00\x01\x02": "Cause: the file cannot run on this system\n",
	} {
		s := newStage(t, "task a {\nrun ./tool\n}\n")
		if err := os.WriteFile(filepath.Join(s.folder, "tool"), []byte(text), 0o700); err != nil {
			t.Fatal(err)
		}
		output, _ := s.perform(126, nil, "a") // the system refuses it at the start, which the plan cannot know
		expectText(t, output, want)
	}
}

func TestAVariableWithANullByteSaysTheReason(t *testing.T) {
	s := newStage(t, "task a {\nenv X = file \"nul\" read\nrun act\n}\n")
	if err := os.WriteFile(filepath.Join(s.folder, "nul"), []byte("a\x00b"), 0o600); err != nil {
		t.Fatal(err)
	}
	output, _ := s.perform(2, nil, "a")
	expectText(t, output, "Cause: the variable X has a null byte (\\x00), and no system can give one to a program\n")
}
