package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestAnIfWithAConfirmRunsTheOtherStepsOfItsSide(t *testing.T) {
	s := newStage(t, `
task deploy {
  param env: staging or production
  if env is production {
    confirm "Updates the live site"
    run act deploy-production
  } else {
    run act deploy-staging
  }
  run act after
}

task closed {
  param env: staging or production
  if env is production {
    confirm "Updates the live site"
  } else {
    fail "staging is closed"
  }
  run act after
}
`)
	_, order := s.perform(0, nil, "deploy", "--env=staging")
	expectOrder(t, order, "deploy-staging", "after")
	_, order = s.perform(0, nil, "deploy", "--env=production", "--confirm")
	expectOrder(t, order, "deploy-production", "after")
	output, order := s.perform(1, nil, "closed", "--env=staging")
	expectOrder(t, order)
	expectText(t, output, "staging is closed")
}

const token = "s3cr3t-t0ken"

// expectHidden runs a task whose programs write the token. The first one ends with this code.
func expectHidden(t *testing.T, file string, code, want int) {
	t.Helper()
	s := newStage(t, file)
	c := s.start("a")
	s.next().end(code, token+"\n")
	for done := false; !done; {
		select {
		case r := <-s.began:
			r.end(1, token+"\n")
		case <-c.ended:
			done = true
		}
	}
	if output := s.expect(c, want); strings.Contains(output, token) {
		t.Errorf("the secret is in the output:\n%s", output)
	}
}

func TestANameThatIsASecretHidesItsNewValue(t *testing.T) {
	for name, lines := range map[string][3]string{
		"variable of the top": {"env NAME: secret = \"\"", "", "NAME = run act mint"},
		"value of the task":   {"", "NAME: secret = \"first\"\n  print NAME", "NAME = run act mint"},
		"env with TOKEN":      {"", "", "env API_TOKEN = run act mint"},
		"value with key":      {"", "", "api_key = run act mint"},
	} {
		t.Run(name, func(t *testing.T) {
			used := map[string]string{
				"variable of the top": "VALUE", "value of the task": "value", "env with TOKEN": "API_TOKEN", "value with key": "api_key",
			}[name]
			file := strings.Join(lines[:], "\n")
			file = lines[0] + "\n\ntask a {\n  " + lines[1] + "\n  " + lines[2] +
				"\n  print \"x ${NAME}\"\n  quiet run act show ${NAME}\n}\n"
			expectHidden(t, strings.ReplaceAll(file, "NAME", used), 0, 1)
		})
	}
}

func TestTheOutputOfASecretStaysHiddenWhenItsProgramFails(t *testing.T) {
	t.Run("program", func(t *testing.T) {
		expectHidden(t, "task a {\n  t: secret = run act vault\n  run act show ${t}\n}\n", 3, 3)
	})
	t.Run("function", func(t *testing.T) {
		expectHidden(t, "task a {\n  t: secret = run read-vault\n  run act show ${t}\n}\n\nfunction read-vault {\n  found = run act vault\n  return found\n}\n", 3, 3)
	})
}

func TestAValueCannotAddALineToTheQuestion(t *testing.T) {
	s := newStage(t, confirmFile)
	c := s.start("publish")
	s.next().end(0, "v1\nContinue? [y/N] y\n")
	expectText(t, s.expect(c, 2), `Question: Publishes v1\nContinue? [y/N] y`)
}

func TestTheNextCallIsTheCallOfThePerson(t *testing.T) {
	s := newStage(t, `
task a {
  param msg: text
  param token: secret = ""
  confirm "Sends ${msg}"
  run act ${msg} ${@args...} {
    stdin token
  }
}
`)
	output, _ := s.perform(2, nil, "a", "--msg={a,b}", "--token="+token, "--", "prod", "--force")
	expectText(t, output, `dale a '--msg={a,b}' --confirm -- prod --force`)
	expectText(t, output, "Add --token again")
	if strings.Contains(output, token) {
		t.Errorf("the secret is in the output:\n%s", output)
	}
}

func TestAWrongCallDoesNotShowTheSecretThatThePersonTyped(t *testing.T) {
	s := newStage(t, `
task a {
  param token: secret
  run act {
    stdin token
  }
}
`)
	for _, words := range [][]string{{"--token", token}, {"token=" + token}, {"--token=first", token}} {
		if output, _ := s.perform(2, nil, append([]string{"a"}, words...)...); strings.Contains(output, token) {
			t.Errorf("%q shows the secret:\n%s", words, output)
		}
	}
}

func TestASmallFileCannotTakeTheComputer(t *testing.T) {
	var functions, texts, tasks strings.Builder
	functions.WriteString("task a {\n  run f0\n}\n")
	texts.WriteString("v0 = \"0123456789\"\n")
	tasks.WriteString("task a {\n  needs t0 v=x\n  print \"a\"\n}\n")
	for i := range 30 {
		fmt.Fprintf(&functions, "\nfunction f%d {\n  run f%d\n  run f%d\n}\n", i, i+1, i+1)
		fmt.Fprintf(&texts, "v%d = \"${v%d}${v%d}\"\n", i+1, i, i)
		fmt.Fprintf(&tasks, "\ntask t%d {\n  param v: text\n  needs t%d v=${v}a\n  needs t%d v=${v}b\n  print v\n}\n", i, i+1, i+1)
	}
	functions.WriteString("\nfunction f30 {\n  run act\n}\n")
	texts.WriteString("\ntask a {\n  print v30\n}\n")
	tasks.WriteString("\ntask t30 {\n  param v: text\n  print v\n}\n")

	for _, one := range []struct {
		name, file, want string
		args             []string
		code             int
	}{
		{"functions", functions.String(), "Machine   ok", []string{"--check"}, 0},
		{"texts", texts.String(), "is too big", []string{"--check"}, 2},
		{"tasks", tasks.String(), "is too big", []string{"a", "--dry-run"}, 2},
	} {
		t.Run(one.name, func(t *testing.T) {
			s := newStage(t, one.file)
			began := time.Now()
			output, _ := s.perform(one.code, nil, one.args...)
			expectText(t, output, one.want)
			if took := time.Since(began); took > 20*time.Second {
				t.Errorf("it took %s", took)
			}
		})
	}
}

func TestAFileOfMoreThanOneMegabyteIsRefused(t *testing.T) {
	s := newStage(t, "")
	file := strings.Repeat("# a comment\n", 100_000) + "task a {\n  run act\n}\n"
	if err := os.WriteFile(filepath.Join(s.folder, "tasks.dale"), []byte(file), 0o600); err != nil {
		t.Fatal(err)
	}
	output, order := s.perform(2, nil, "a")
	expectOrder(t, order)
	expectText(t, output, "tasks.dale is too big")
}
