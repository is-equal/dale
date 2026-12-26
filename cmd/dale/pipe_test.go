package main

import (
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

const unusedPipe = "did not use what came through the pipe"

const pipeTasks = `task apply {
  param target: text = "test"
  run act ${target} {
    stdin @pipe
  }
}

task login {
  token: secret = @pipe
  print "the token is ${token}"
  run act login {
    stdin token
  }
}

task deploy {
  target = @pipe
  if target is "production" {
    run act production
  }
}

task publish {
  confirm "Publishes it"
  run act publish {
    stdin @pipe
  }
}

task both {
  needs parallel {
    apply target=a
    apply target=b
  }
}

task lint {
  run act lint
}
`

func TestTheContentOfThePipeReachesTheProgramAsItIs(t *testing.T) {
	s := newStage(t, pipeTasks)
	big := "\x00\xff" + strings.Repeat("a line of a backup\n", 200_000)
	c := s.startWith(strings.NewReader(big), "apply")
	r := s.next()
	r.end(0, "")
	if output := s.expect(c, 0); r.words != strings.TrimSpace("test "+big) || strings.Contains(output, unusedPipe) {
		t.Errorf("the program got %d bytes, want %d\n%s", len(r.words), len(big), output)
	}
}

func TestATextFromThePipeHasNoLastLineBreak(t *testing.T) {
	s := newStage(t, pipeTasks)
	c := s.startWith(strings.NewReader("production\r\n"), "deploy")
	s.next().end(0, "")
	s.expect(c, 0)

	c = s.startWith(strings.NewReader("\xff"), "deploy")
	expectText(t, s.expect(c, 2), "what came through the pipe is not text")
}

func TestASecretFromThePipeNeverReachesTheOutput(t *testing.T) {
	s := newStage(t, pipeTasks)
	c := s.startWith(strings.NewReader("hunter2-hunter2\n"), "login")
	r := s.next()
	r.end(0, "signed in with hunter2-hunter2\n")
	output := s.expect(c, 0)
	if r.words != "login hunter2-hunter2" {
		t.Errorf("the program got %q", r.words)
	}
	expectText(t, output, "the token is ${token}")
}

func TestATaskThatNeedsThePipeStopsBeforeTheFirstProgramWhenNothingIsThere(t *testing.T) {
	s := newStage(t, pipeTasks+"\ntask all {\n  needs lint\n  needs apply\n}\n")
	output, order := s.perform(2, nil, "all")
	expectOrder(t, order)
	expectText(t, output, "error: apply needs something through a pipe\n  did you mean: some-program | dale all")
}

func TestAnEmptyPipeIsAnEmptyInput(t *testing.T) {
	s := newStage(t, pipeTasks)
	c := s.startWith(strings.NewReader(""), "apply")
	r := s.next()
	r.end(0, "")
	s.expect(c, 0)
	if r.words != "test" {
		t.Errorf("the program got %q", r.words)
	}
}

func TestOnlyOneTaskOfACallReadsThePipe(t *testing.T) {
	s := newStage(t, pipeTasks)
	c := s.startWith(strings.NewReader("x"), "both")
	expectText(t, s.expect(c, 2), "apply target=a and apply target=b read it")
}

func TestThePipeNeverAnswersAQuestion(t *testing.T) {
	s := newStage(t, pipeTasks)
	c := s.startWith(strings.NewReader("y\n"), "publish")
	expectText(t, s.expect(c, 2), `"some-program | dale publish --confirm"`)

	c = s.startWith(strings.NewReader("y\n"), "publish", "--confirm")
	r := s.next()
	r.end(0, "")
	s.expect(c, 0)
	if r.words != "publish y" {
		t.Errorf("the program got %q", r.words)
	}
}

func TestAPipeThatNoTaskUsesGivesAWarningAndNoOtherCode(t *testing.T) {
	s := newStage(t, pipeTasks)
	// The other side stays open, as a program that is still running, so dale must not wait for its end.
	open := func(content string) io.Reader {
		out, in, err := os.Pipe()
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { out.Close(); in.Close() })
		if _, err := io.WriteString(in, content); err != nil {
			t.Fatal(err)
		}
		return out
	}
	lint := func(input io.Reader) string {
		c := s.startWith(input, "lint")
		s.next().end(0, "")
		return s.expect(c, 0)
	}
	expectText(t, lint(open("a.txt\n")), "warning: lint "+unusedPipe+"\n  did you mean: stdin @pipe, in the block of a run")
	if output := lint(open("")); strings.Contains(output, unusedPipe) {
		t.Errorf("an empty pipe gives the warning:\n%s", output)
	}

	list := filepath.Join(s.folder, "list")
	if err := os.WriteFile(list, []byte("a\nb\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	file, err := os.Open(list)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	expectText(t, lint(file), unusedPipe)
	// A loop of the shell reads the first line, and dale gets the rest of the file.
	if _, err := io.ReadFull(file, make([]byte, 2)); err != nil {
		t.Fatal(err)
	}
	if output := lint(file); strings.Contains(output, unusedPipe) {
		t.Errorf("a file that a loop reads gives the warning:\n%s", output)
	}

	usual := s.env
	for _, variable := range []string{"GIT_PREFIX=", "GIT_DIR=.git"} {
		s.env = append(slices.Clone(usual), variable)
		if output := lint(open("refs/heads/main\n")); strings.Contains(output, unusedPipe) {
			t.Errorf("a hook of git with %s gives the warning:\n%s", variable, output)
		}
	}
}
