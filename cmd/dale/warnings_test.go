package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const warnedFile = `
env API_TOKEN: text = "none"

task ship {
  needs build
  confirm "Updates the live site"
  run act ship
}

task build {
  run pack
}

task fetch {
  run act fetch ${API_TOKEN}
}

task report {
  run fetch-all
}

task clean {
  run act clean
}

function pack {
  run act pack @root
}

function fetch-all {
  run act report ${API_TOKEN}
}
`

func TestACallSaysOnceHowManyWarningsItsTasksHaveBeforeItAsksOrRuns(t *testing.T) {
	const line = "1 warning in the tasks of this call. To see it, run \"dale --check\"\n"
	s := newStage(t, warnedFile)
	s.joined = true
	for _, one := range []struct {
		args   []string
		before string
	}{
		{[]string{"build"}, "build   done"},
		{[]string{"fetch"}, "fetch   done"},
		{[]string{"report"}, "report   done"},
		{[]string{"ship", "--confirm"}, "Updates the live site"},
		{[]string{"ship", "--dry-run"}, "1  build"},
	} {
		output, _ := s.perform(0, nil, one.args...)
		at, next := strings.Index(output, line), strings.Index(output, one.before)
		if at < 0 || next < at || strings.Count(output, "To see it") != 1 {
			t.Errorf("%v does not say it once before %q:\n%s", one.args, one.before, output)
		}
	}
}

func TestANameThatIsLeftOverIsAWarningAndStopsNothing(t *testing.T) {
	file := `
registry = "registry.example"

task build {
  param tag: text = "latest"
  for i in ["1", "2"] {
    print "again"
  }
}
`
	output, _ := newStage(t, file).perform(0, nil, "--check")
	for _, want := range []string{
		"File      ok, 1 task, 3 warnings", "tasks.dale:2:1  warning: registry is never used", "tasks.dale:5:9  warning: tag is never used",
		"tasks.dale:6:7  warning: i is never used\n  Cause: a step inside the for takes each item, as in print \"${i}\"",
	} {
		expectText(t, output, want)
	}
	s := newStage(t, file)
	s.joined = true
	output, _ = s.perform(0, nil, "build", "--tag=v1")
	expectText(t, output, "2 warnings in the tasks of this call")
	if strings.Count(output, "again\n") != 2 {
		t.Errorf("the steps did not run:\n%s", output)
	}
}

func TestAProgramWithTheNameOfATaskSaysSoWhenItFails(t *testing.T) {
	file := `
task act {
  run act
}

task release {
  run act
}

task quoted {
  run "act"
}
`
	for call, says := range map[string]bool{"release": true, "quoted": false, "act": false} {
		s := newStage(t, file)
		c := s.start(call)
		s.next().end(1, "")
		output := s.expect(c, 1)
		expectText(t, output, "act failed with exit code 1")
		if got := strings.Contains(output, "  Cause: act is also a task, and run starts a program"); got != says {
			t.Errorf("%s says it: %v, want %v\n%s", call, got, says, output)
		}
	}
}

func TestAWarningOutsideOfTheCallIsNotCounted(t *testing.T) {
	output, _ := newStage(t, warnedFile).perform(0, nil, "clean")
	if strings.Contains(output, "warning") {
		t.Errorf("clean has no warning:\n%s", output)
	}
}

// expectCopied changes the wrong line of the file into the advice of dale. It wants a file without a warning that hides
// the token, also when mint fails.
func expectCopied(t *testing.T, file, wrong, warning string) {
	t.Helper()
	output, _ := newStage(t, file).perform(0, nil, "--check")
	expectText(t, output, warning)
	_, advice, found := strings.Cut(output, "write ")
	if !found || strings.Count(output, "warning: ") != 1 {
		t.Fatalf("want one warning with its advice:\n%s", output)
	}
	first, second, _ := strings.Cut(strings.TrimSpace(advice), "\n")
	indent := wrong[:len(wrong)-len(strings.TrimLeft(wrong, " "))]
	lines := indent + first
	if _, after, hasTwo := strings.Cut(second, "and after it "); hasTwo {
		lines += "\n" + indent + after
	}
	fixed := strings.Replace(file, wrong, lines, 1)
	s := newStage(t, fixed)
	if err := os.Mkdir(filepath.Join(s.folder, "b"), 0o700); err != nil {
		t.Fatal(err)
	}
	if output, _ = s.perform(0, nil, "--check"); t.Failed() || strings.Contains(output, "warning") {
		t.Fatalf("%s\n%s", fixed, output)
	}
	c := s.start("a")
	s.next().end(0, token+"\n")
	push := s.next()
	expectText(t, push.words, "push "+token)
	push.end(1, token+"\n") // it is quiet, so dale shows its output
	expectText(t, s.expect(c, 1), "***\n")
	c = s.start("a")
	s.next().end(3, token+"\n")
	s.expect(c, 3) // it fails if the token is there
}

func TestTheLineForASecretWorksWhenAPersonCopiesIt(t *testing.T) {
	const (
		byName = " has the type text, so its value appears\n"
		late   = "got gets the output of a program, and becomes a secret only at line "
		mints  = "\nfunction mints {\n  got = run act mint\n  return got\n}\n"
	)
	for _, one := range []struct{ wrong, rest, name, warning, others string }{
		{"  api_key = run act mint", "", "api_key", "api_key" + byName, ""},
		{"  api_key: text = run act mint", "", "api_key", "api_key" + byName, ""},
		{"  api_key = run mints", "", "api_key", "api_key" + byName, mints},
		{"  env API_KEY = run act mint", "", "API_KEY", "API_KEY" + byName, ""},
		{"  env API_KEY = run act mint", "  api_key = \"a\"\n  print api_key\n", "API_KEY", "API_KEY" + byName, ""},
		{"  env token = run act mint", "", "token", "token" + byName, ""},
		{"  got = run act mint", "  env API_KEY = got\n", "API_KEY", "API_KEY" + byName, ""},
		{"  got = run act mint \\", "    --long\n  api_key = \"${got}\"\n", "api_key", "api_key" + byName, ""},
		{"  got = run act mint", "  t: secret = got\n", "t", late, ""},
		{"  got = run act mint \\", "    --long\n  t: secret = got\n", "t", late, ""},
		{"  got = run act mint {", "    timeout 1m\n  }\n  t: secret = got\n", "t", late, ""},
		{"  got: text = run act mint", "  t: secret = got\n", "t", late, ""},
		{"  got = in \"b\" run act mint", "  t: secret = got\n", "t", late, ""},
	} {
		t.Run(one.wrong+one.rest, func(t *testing.T) {
			file := "task a {\n" + one.wrong + "\n" + one.rest + "  quiet run act push ${" + one.name + "}\n}\n" + one.others
			expectCopied(t, file, one.wrong, one.warning)
		})
	}
	t.Run("a name that exists", func(t *testing.T) {
		file := "task a {\n  api_key = \"\"\n  api_key = run act mint\n  quiet run act push ${api_key}\n}\n"
		expectCopied(t, file, "  api_key = run act mint", "api_key"+byName)
	})
	t.Run("a variable that exists", func(t *testing.T) {
		file := "task a {\n  env API_KEY = \"\"\n  env API_KEY = run act mint\n  quiet run act push ${API_KEY}\n}\n"
		expectCopied(t, file, "  env API_KEY = run act mint", "API_KEY"+byName)
	})
	t.Run("@output", func(t *testing.T) {
		file := "task a {\n  run act mint {\n    api_key = @output\n    quiet run act push ${api_key}\n  }\n}\n"
		expectCopied(t, file, "    api_key = @output", "api_key"+byName)
	})
}

func TestAWarningAboutASecretChangesNoExitCode(t *testing.T) {
	for _, lines := range []string{
		"env API_TOKEN = run act mint\n  run act push",
		"got = run act mint\n  t: secret = got\n  run act push {\n    stdin t\n  }",
	} {
		s := newStage(t, "task a {\n  "+lines+"\n}\n")
		output, _ := s.perform(0, nil, "--check")
		expectText(t, output, "File      ok, 1 task, 1 warning")
		output, order := s.perform(0, nil, "a")
		expectOrder(t, order, "mint", "push")
		expectText(t, output, "1 warning in the tasks of this call")
	}
}
