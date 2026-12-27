package main

import (
	"strings"
	"testing"
)

const releaseFile = `
task release {
  env GITHUB_REF: text
  env EVENT: text = "push"
  run act test
  if GITHUB_REF is "refs/heads/main" and EVENT is "push" {
    run act publish
  }
  if EVENT is "push" and GITHUB_REF is "refs/heads/main" {
    run act notify
  }
}
`

func TestTheResultLineSaysWhichValueSkippedAStep(t *testing.T) {
	for _, one := range []struct{ name, env, want string }{
		{"several", "GITHUB_REF=refs/heads/dev", `release   done, 2 steps skipped, first: GITHUB_REF is "refs/heads/dev", not "refs/heads/main"`},
		{"a long value of several lines", "GITHUB_REF=a\nb" + strings.Repeat("x", 100), `first: GITHUB_REF is "a\nb` + strings.Repeat("x", 37) + `…", not "refs/heads/main"`},
	} {
		t.Run(one.name, func(t *testing.T) {
			output, _ := newStage(t, releaseFile, one.env, "CI=true").perform(0, nil, "release")
			expectText(t, output, one.want)
		})
	}
}

func TestTheResultLineSaysNothingOfAnIfThatIsNoSurprise(t *testing.T) {
	for name, steps := range map[string]string{
		"the step ran":               "if ref is \"dev\" {\n run act a\n }",
		"a choice of the person":     "if target is production {\n run act a\n }",
		"a yes or no of the person":  "if fast and ref is \"main\" {\n run act a\n }",
		"there is nothing to do":     "if ref is not \"dev\" {\n run act a\n }\n if ref is \"\" {\n run act b\n }",
		"the else runs":              "if ref is \"main\" {\n run act a\n } else {\n run act b\n }",
		"the block does no work":     "if ref is \"main\" {\n print \"main\"\n }",
		"the block ends the task":    "if ref is \"main\" {\n run act a\n fail \"no\"\n }",
		"an on exit asks for a code": "on exit {\n if ref is \"main\" {\n run act a\n }\n }\n run act b",
	} {
		t.Run(name, func(t *testing.T) {
			s := newStage(t, "task go {\n param target: staging or production = staging\n param fast: yes or no = no\n"+
				" param ref: text = \"dev\"\n print \"${target} ${fast} ${ref}\"\n "+steps+"\n print \"end\"\n}\n")
			output, _ := s.perform(0, nil, "go")
			if strings.Contains(output, "skipped") {
				t.Errorf("the output says that a step was skipped:\n%s", output)
			}
		})
	}
}

func TestTheReasonOfASkippedStepHasNoSecret(t *testing.T) {
	for name, value := range map[string]string{
		"inside a text": `"${TOKEN}-dev"`,
		// The program gives the secret without its mark, and the cut of a long value goes through it.
		"in the output of a program": "run act show",
	} {
		t.Run(name, func(t *testing.T) {
			s := newStage(t, "task release {\n env TOKEN: secret\n run act ${TOKEN}\n mode = "+value+
				"\n if mode is \"live\" {\n run act publish\n }\n}\n", "TOKEN="+token)
			c := s.start("release")
			s.next().end(0, "")
			if name != "inside a text" {
				s.next().end(0, strings.Repeat("x", 36)+token)
			}
			output := s.expect(c, 0)
			expectText(t, output, `1 step skipped: mode is "`)
			if strings.Contains(output, token[:4]) {
				t.Errorf("a part of the secret is in the output:\n%s", output)
			}
		})
	}
}

// What the file compares with a secret can be the secret, and the plan hides it too.
func TestTheReasonOfASkippedStepHidesWhatTheFileComparesWithASecret(t *testing.T) {
	s := newStage(t, "task a {\n env PASS: secret\n env KIND: text\n if PASS is \"hunter2\" {\n run act x\n }\n print KIND\n}\n"+
		"task b {\n env PASS: secret\n env KIND: text\n url = \"x${PASS}\"\n if url is KIND {\n run act x\n }\n}\n"+
		"task c {\n env PASS: secret\n env OTHER: secret\n if PASS is \"hunter2-${OTHER}\" {\n run act x\n }\n}\n", "OTHER=zzz", "PASS="+token, "KIND=hunter2")
	output, _ := s.perform(0, nil, "a")
	expectText(t, output, `1 step skipped: PASS is "${PASS}", not "***"`)
	output, _ = s.perform(0, nil, "b")
	expectText(t, output, `1 step skipped: url is "x${PASS}", not "***"`)
	output, _ = s.perform(0, nil, "c")
	expectText(t, output, `1 step skipped: PASS is "${PASS}", not "***"`)
}

func TestAParallelFailureIsSaidAtOnceIfOtherTasksContinue(t *testing.T) {
	const say = "lint failed, the other tasks continue\n"
	s := newStage(t, `
task check {
  needs parallel {
    lint
    handled
    test
  }
}

task lint {
  on exit {
    run act cleanup
  }
  run act lint
}

task handled {
  run act handled {
    on error {
      print "it is fine"
    }
  }
}

task test {
  run act test
}
`, "CI=true")
	c := s.start("check")
	began := map[string]*running{}
	for range 3 {
		r := s.next()
		began[r.words] = r
	}
	began["handled"].end(1, "")
	began["lint"].end(1, "")
	s.next().end(0, "")
	began["test"].end(1, "")
	output := s.expect(c, 1)
	if strings.Count(output, "tasks continue") != 1 || strings.Index(output, say) > strings.Index(output, "From lint") {
		t.Errorf("want %q once, before the errors:\n%s", say, output)
	}
	expectText(t, output, say)
}
