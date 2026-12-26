package main

import "testing"

func TestALongerTimeoutInsideAFunctionDoesNotReplaceTheOneAroundIt(t *testing.T) {
	for _, command := range []string{"run", "check"} {
		t.Run(command, func(t *testing.T) {
			t.Parallel()
			s := newStage(t, `
task t {
  run outer {
    timeout 1s
  }
  run act never
}

function outer {
  `+command+` act hangs {
    timeout 1m
  }
}
`)
			c := s.start("t")
			s.next()
			expectText(t, s.expect(c, 1), "outer ran out of time after 1s")
		})
	}
}
