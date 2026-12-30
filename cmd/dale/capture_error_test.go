package main

import (
	"strings"
	"testing"
)

func TestTheOnErrorOfARunGivesTheNameItsValue(t *testing.T) {
	s := newStage(t, `task a {
  tag = run act tag {
    on error {
      tag = "dev ${@output}"
    }
  }
  env MODE = run act mode {
    on error {
      env MODE = "slow"
    }
  }
  run act ${tag} ${MODE}
}
`, "MODE=outside")
	c := s.start("a")
	s.next().end(3, "half\n")
	s.next().end(1, "")
	last := s.next()
	expectOrder(t, []string{last.words}, "dev half slow")
	last.end(0, "")
	output := s.expect(c, 0)
	expectText(t, output, "a   done, 2 failures handled: act tag (exit code 3), act mode (exit code 1)")

	c = s.start("a")
	s.next().end(0, "v1\n")
	s.next().end(0, "fast\n")
	last = s.next()
	expectOrder(t, []string{last.words}, "v1 fast")
	last.end(0, "")
	s.expect(c, 0)

	s.expectPlan(`
  1  a
       tag = run act tag   continues if it fails
         on error
           tag = "dev ${@output}"
       env MODE = run act mode   replaces the one from outside   continues if it fails
         on error
           env MODE = "slow"   replaces the one from outside
       act ${tag} ${MODE}
`, "a")
}

func TestTheOnErrorOfARunCanLeaveInsteadOfAValue(t *testing.T) {
	for leave, want := range map[string]struct {
		code int
		says string
	}{
		`fail "no tag"`:               {1, "error: no tag\n  Cause: act failed with exit code 1"},
		"return":                      {0, ", 1 failure ignored: act tag a (exit code 1)"},
		"run act undo\nreturn":        {0, ", 1 failure handled: act tag a (exit code 1)"},
		"tag = run act other\nreturn": {0, ", 1 failure handled: act tag a (exit code 1)"},
	} {
		t.Run(leave, func(t *testing.T) {
			t.Parallel()
			s := newStage(t, "task a {\nfor x in [\"a\", \"b\"] {\ntag = run act tag ${x} {\non error {\n"+leave+"\n}\n}\nrun act ${tag}\n}\n}\n")
			output, order := s.perform(want.code, []string{"tag a", "tag b"}, "a")
			expectOrder(t, order[:1], "tag a")
			expectText(t, output, want.says)
		})
	}
}

func TestTheOnErrorOfARunCoversATimeoutAMissingProgramAndAFunction(t *testing.T) {
	// 2 s, because a busy computer needs more than 100 ms to start act, and the test must see it before the timeout ends it.
	s := newStage(t, `task a {
  slow = run act slow {
    timeout 2s
    on error {
      slow = "late${@output}"
    }
  }
  gone = run missing-program {
    on error {
      gone = "gone"
    }
  }
  all = run list {
    on error {
      all = []
    }
  }
  run act ${slow} ${gone} ${all...}
}

function list {
  run act list
  return ["x"]
}
`)
	c := s.start("a")
	s.next() // the timeout ends it
	s.next().end(1, "")
	last := s.next()
	expectOrder(t, []string{last.words}, "late gone")
	last.end(0, "")
	s.expect(c, 0)

	check, _ := s.perform(0, nil, "--check")
	expectText(t, check, "only a uses it, with on error")
}

// The run looks at the kept output as in the block of a command: once, unless the on error uses it.
func TestTheKeptOutputOfAFailedValueAppearsOnce(t *testing.T) {
	for name, one := range map[string]struct {
		block string
		times int
	}{
		"without @output":    {`tag = "dev"`, 1},
		"with @output":       {`tag = "dev ${@output}"`, 0},
		"only in a question": {"if @output is \"\" {\nfail \"nothing\"\n}\ntag = \"dev\"", 1},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s := newStage(t, "task a {\ntag = run act tag {\non error {\n"+one.block+"\n}\n}\nquiet run act ${tag}\n}\n")
			c := s.start("a")
			s.next().end(1, "the reason\n")
			s.next().end(0, "")
			if output := s.expect(c, 0); strings.Count(output, "the reason") != one.times {
				t.Errorf("the output appears another number of times, want %d:\n%s", one.times, output)
			}
		})
	}
}

// The half of a token that a program writes before it fails is a secret too, and so is the value for the failure.
func TestTheOutputOfASecretStaysASecretInItsOnError(t *testing.T) {
	s := newStage(t, `task a {
  login: secret = run act mint {
    on error {
      print "got ${@output}"
      kept = @output
      print kept
      got = run act echo
      print got
      login = "kept-${kept}"
    }
  }
  print login
  quiet run act end
}
`)
	c := s.start("a")
	s.next().end(1, token+"\n")
	s.next().end(0, "echo "+token+"\n")
	s.next().end(1, "end "+token+"\n")
	output := s.expect(c, 1) // expect fails if the token is there
	expectText(t, output, "got ${login}\n${login}\necho ***\n")
	expectText(t, output, "end ***")
}

func TestAnOnErrorBelowAnotherOneGivesTheValueInTheEnd(t *testing.T) {
	s := newStage(t, `task a {
  tag = run act one {
    on error {
      tag = run act two {
        on error {
          tag = "none"
        }
      }
    }
  }
  run act ${tag}
}
`)
	_, order := s.perform(0, []string{"one", "two"}, "a")
	expectOrder(t, order, "one", "two", "none")
}

func TestAChangeInTheOnErrorOfAValueIsUnknownBelowIt(t *testing.T) {
	s := newStage(t, "task a {\nplace = \"first\"\ntag = run act tag {\non error {\nplace = \"second\"\ntag = \"dev\"\n}\n}\nrun act ${tag} ${place}\n}\n")
	plan, _ := s.perform(0, nil, "a", "--dry-run")
	expectText(t, plan, "act ${tag} ${place}\n")
	_, order := s.perform(0, []string{"tag"}, "a")
	expectOrder(t, order, "tag", "dev second")
}
