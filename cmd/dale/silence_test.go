package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const ignoringFile = `
task all {
  needs lint
  run act all
}

task lint {
  run act lint {
    on error {
      print "lint failed"
    }
  }
}

task many {
  for word in ["a", "b", "c"] {
    run act ${word} {
      on error {
        print "${word} failed"
      }
    }
  }
}

function step {
  run act inner
}

task calls {
  run step {
    on error {
      print "step failed"
    }
  }
}

task missing {
  run missing-program {
    on error {
      print "nothing to do"
    }
  }
}

task script {
  run ./missing.sh {
    on error {
      print "nothing to do"
    }
  }
}

task leaves {
  run act build {
    on error {
      return
    }
  }
  run act upload
}

task says {
  run act build {
    on error {
      print "no build"
      return
    }
  }
}

task cleans {
  run act build {
    on error {
      run act clean
      return
    }
  }
}

function guess {
  run act build {
    on error {
      return "none"
    }
  }
  return "built"
}

task guesses {
  state = run guess
  print state
}

task handles {
  run act first {
    on error {
      run act repair
    }
  }
  run act second {
    on error {
      state = "broken"
    }
    state = "good"
  }
  print state
}
`

func TestTheResultLineSaysWhichFailuresWereIgnored(t *testing.T) {
	for _, one := range []struct {
		task    string
		failing []string
		want    string
	}{
		{"lint", []string{"lint"}, "lint   done, 1 failure ignored: act lint (exit code 1)"},
		{"all", []string{"lint"}, "lint   done, 1 failure ignored: act lint (exit code 1)"},
		{"many", []string{"a", "b", "c"}, "many   done, 3 failures ignored: act a (exit code 1), act b (exit code 1)"},
		{"calls", []string{"inner"}, "calls   done, 1 failure ignored: step (exit code 1)"},
		{"missing", nil, "missing   done, 1 failure ignored: missing-program (not installed)"},
		{"script", nil, "script   done, 1 failure ignored: ./missing.sh (does not exist)"},
		{"leaves", []string{"build"}, "leaves   done, returned at line 56, 1 failure ignored: act build (exit code 1)"},
		{"says", []string{"build"}, "says   done, 1 failure ignored: act build (exit code 1)"},
	} {
		output, _ := newStage(t, ignoringFile, "CI=true").perform(0, one.failing, one.task)
		expectText(t, output, one.want)
	}
}

func TestAnIgnoredFailureWithoutAnExitCodeSaysItsReason(t *testing.T) {
	const ignored = "{\n    on error {\n      print \"went on\"\n    }\n"
	for name, one := range map[string]struct {
		step, output, want string
	}{
		"not text":             {"run act " + ignored + "    print @output\n  }", "\xff", "act (the output of act is not text)"},
		"too big":              {"run act " + ignored + "    print @output\n  }", strings.Repeat("x", 16<<20+1), "act (the output of act is too big)"},
		"a fail in a function": {"run f " + ignored + "  }", "", `f (no server\nhere)`},
		"a code of a function": {"run g " + ignored + "  }", "", "g (exit code 7)"},
	} {
		t.Run(name, func(t *testing.T) {
			s := newStage(t, "task t {\n  "+one.step+"\n}\n\nfunction f {\n  run act\n  fail \"no server\\nhere\"\n}\n\nfunction g {\n  run act coded\n}\n")
			c := s.start("t")
			r := s.next()
			code := 0
			if r.words == "coded" {
				code = 7
			}
			r.end(code, one.output)
			expectText(t, s.expect(c, 0), "done, 1 failure ignored: "+one.want)
		})
	}
}

func TestAFailureThatTheFileHandlesOrThatDidNotHappenIsNotIgnored(t *testing.T) {
	s := newStage(t, ignoringFile)
	handled, _ := s.perform(0, []string{"first", "second"}, "handles")
	cleaned, _ := s.perform(0, []string{"build"}, "cleans")
	gaveBack, _ := s.perform(0, []string{"build"}, "guesses")
	worked, _ := s.perform(0, nil, "lint")
	if all := handled + cleaned + gaveBack + worked; strings.Contains(all, "ignored") {
		t.Errorf("the output says that a failure was ignored:\n%s", all)
	}
}

func TestAStepOfAnOnErrorThatFailsAlsoSaysTheFirstFailure(t *testing.T) {
	for name, one := range map[string]struct{ step, want string }{
		"a program":            {"run act repair", "error: act failed with exit code 4\n"},
		"a function":           {"run repair", "error: act failed with exit code 4\n"},
		"a fail":               {"fail \"no build\"", "error: no build\n"},
		"a fail in an if":      {"if not file \"image\" exists {\n        fail \"no build\"\n      }", "error: no build\n"},
		"a fail of a function": {"run says", "error: no repair\n"},
	} {
		t.Run(name, func(t *testing.T) {
			s := newStage(t, "task t {\n  run act build {\n    on error {\n      "+one.step+"\n    }\n  }\n}\n\nfunction repair {\n  run act repair\n}\n\nfunction says {\n  fail \"no repair\"\n}\n")
			c := s.start("t")
			s.answer(c, map[string]func(*running){"build": gives(5, ""), "repair": gives(4, "")})
			<-c.ended
			output := c.errs.String()
			expectText(t, output, one.want)
			if got := strings.Count(output, "act failed with exit code 5"); got != 1 {
				t.Errorf("the first failure appears %d times, want 1:\n%s", got, output)
			}
		})
	}
}

// The first failure has the start of a text that is already in the cause.
func TestTheFirstFailureIsSaidAlsoIfAnotherOneBeginsInTheSameWay(t *testing.T) {
	s := newStage(t, "task t {\n  run act build {\n    on error {\n      run act repair {\n        on error {\n          fail \"no repair\"\n        }\n      }\n    }\n  }\n}\n")
	c := s.start("t")
	s.answer(c, map[string]func(*running){"build": gives(1, ""), "repair": gives(12, "")})
	output := s.expect(c, 1)
	expectText(t, output, "act failed with exit code 12\n")
	expectText(t, output, "act failed with exit code 1\n")
}

func TestTheNameOfAnIgnoredCommandHasNoSecret(t *testing.T) {
	s := newStage(t, `
task login {
  env TOKEN: secret
  run act show ${TOKEN} {
    on error {
      print "it failed"
    }
  }
}
`, "TOKEN="+token)
	output, _ := s.perform(0, []string{"show " + token}, "login")
	expectText(t, output, "1 failure ignored: act show ${TOKEN} (exit code 1)")
	if strings.Contains(output, token) {
		t.Errorf("the secret is in the output:\n%s", output)
	}
}

func TestACheckThatWorksSaysHowManyTriesFailedBefore(t *testing.T) {
	s := newStage(t, `
task send {
  env TOKEN: secret
  check act send ${TOKEN} {
    interval 1ms
    timeout 1m
  }
}
`, "TOKEN="+token)
	for _, one := range []struct {
		codes []int
		want  string
	}{
		{[]int{1, 0}, ", 1 try failed before: act send ${TOKEN} (exit code 1)\n"},
		{[]int{1, 7, 0}, ", 2 tries failed before: act send ${TOKEN} (exit code 7)\n"},
	} {
		c := s.start("send")
		for _, code := range one.codes {
			s.next().end(code, "")
		}
		output := s.expect(c, 0)
		expectText(t, output, one.want)
		if strings.Contains(output, token) {
			t.Errorf("the secret is in the output:\n%s", output)
		}
	}
}

func TestTheReportSaysThatANeedsUsesTheDefaultOfAParamThatBothTasksHave(t *testing.T) {
	s := newStage(t, `
task deploy {
  param target: staging or production
  needs build mode=fast
  run act deploy ${target}
}

task build {
  param target: staging or production = staging
  param mode: fast or full
  run act build ${target} ${mode}
}
`)
	output, _ := s.perform(0, nil, "--check")
	expectText(t, output, `tasks.dale:4:9  warning: deploy does not pass target to build
  Cause: build uses its default, staging. If that is right, write needs build mode=fast target=staging
  did you mean: needs build mode=fast target=${target}`)
}

func TestAWrongSignInAPatternFromAValueIsAnErrorOfThePattern(t *testing.T) {
	s := newStage(t, "task t {\n  param kinds: text\n  env NAME: secret\n  for f in folder \".\" glob \"${kinds}${NAME}\" {\n    print f\n  }\n}\n", "NAME="+token)
	output, _ := s.perform(2, nil, "t", "--kinds=*.{js,ts}")
	expectText(t, output, `tasks.dale:4:28  error: *.{js,ts}${NAME} does not work in glob`)
}

func TestAForWithoutFilesSaysItAndTheTaskGoesOn(t *testing.T) {
	const say = "▸ migrations/*.sql: no files\n"
	for _, one := range []struct {
		name, before, items string
		says                bool
	}{
		{"written in the for", "", `folder "migrations" glob "*.sql"`, true},
		{"through a name", `files = folder "migrations" glob "*.sql"`, "files", true},
		{"through a name with a type", `files: list of text = folder "migrations" glob "*.sql"`, "files", true},
		{"a list that is not of files", "files: list of text = []", "files", false},
		{"a file that exists", "", `folder "migrations" glob "*.md"`, false},
	} {
		t.Run(one.name, func(t *testing.T) {
			s := newStage(t, "task migrate {\n  "+one.before+"\n  for path in "+one.items+" {\n    print path\n  }\n  run act rest\n}\n")
			if err := os.Mkdir(filepath.Join(s.folder, "migrations"), 0o700); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(s.folder, "migrations", "notes.md"), nil, 0o600); err != nil {
				t.Fatal(err)
			}
			output, order := s.perform(0, nil, "migrate")
			expectOrder(t, order, "rest")
			if strings.Contains(output, say) != one.says || strings.Contains(output, "no files") != one.says {
				t.Errorf("the output says that there are no files: %t, want %t\n%s", !one.says, one.says, output)
			}
		})
	}
}
