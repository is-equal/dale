//go:build unix

package main

import (
	"os"
	"testing"
)

func TestOnlyAYesOfThePersonApprovesTheCall(t *testing.T) {
	s := newStage(t, "task t {\n  confirm \"Go?\"\n  run act\n}\n")
	for answer, approves := range map[string]bool{"y": true, "Y": true, "yes": true, "": false, "n": false, "yep": false} {
		c, keyboard := s.startInTerminal("t")
		s.await(c, "Continue?")
		if _, err := keyboard.WriteString(answer + "\n"); err != nil {
			t.Fatal(err)
		}
		if !approves {
			s.expect(c, 1)
			continue
		}
		s.next().end(0, "")
		s.expect(c, 0)
	}
	if len(s.began) > 0 {
		t.Error("a program ran without a yes")
	}
}

func TestACtrlCBeforeOrDuringTheQuestionEndsTheCallAndRunsNothing(t *testing.T) {
	s := newStage(t, confirmFile)
	c := s.start("publish", "--confirm")
	s.next()
	if err := c.cmd.Process.Signal(os.Interrupt); err != nil {
		t.Fatal(err)
	}
	s.expect(c, interruptedCode)

	c, keyboard := s.startInTerminal("publish")
	s.next().end(0, "v2")
	s.await(c, "Continue?")
	press(t, keyboard)
	s.expect(c, interruptedCode)
	if len(s.began) > 0 {
		t.Errorf("%s began after the Ctrl-C", s.next().words)
	}
}
