package main

import "testing"

func TestTheOnErrorOfACheckHasTheOutputOfTheLastTry(t *testing.T) {
	s := newStage(t, `
task start {
  check act ready {
    interval 1m
    timeout 2s
    on error {
      fail "It said: ${@output}"
    }
  }
}
`)
	c := s.start("start")
	s.next().end(1, "not yet\n")
	expectText(t, s.expect(c, 1), "It said: not yet")
}
