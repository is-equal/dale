package main

import (
	"runtime"
	"testing"

	"github.com/is-equal/dale/internal/system"
)

const calledTask = `
task deploy {
  help "Sends the app"
  param target: dev or prod
  param watch: yes or no = no
  param msg: text = ""
  param apps: list of text = []
  run act ${target} ${watch} ${msg} ${apps...} ${@args...}
}

task prod {
  run act
}

task lint {
  run act
}
`

func TestEachFormOfAParamGivesTheSameCall(t *testing.T) {
	s := newStage(t, calledTask)
	for _, one := range []struct {
		words []string
		want  string
	}{
		{[]string{"--target=prod"}, "prod no"},
		{[]string{"--target", "prod"}, "prod no"},
		{[]string{"--target", "prod", "--watch"}, "prod yes"},
		{[]string{"--watch", "--target", "prod"}, "prod yes"},
		{[]string{"--watch=true", "--target=prod"}, "prod yes"},
		{[]string{"--watch=false", "--target=prod"}, "prod no"},
		{[]string{"--watch=1", "--target=prod"}, "prod yes"},
		{[]string{"--watch=0", "--target=prod"}, "prod no"},
		{[]string{"--target=prod", "--msg", "a=b c"}, "prod no a=b c"},
		{[]string{"--target=prod", "--msg", ""}, "prod no"},
		{[]string{"--target=prod", "--msg=--watch"}, "prod no --watch"},
		{[]string{"--target=prod", "--msg", "m", "--apps", "x", "--apps", "y"}, "prod no m x y"},
		{[]string{"--target=prod", "--msg", "m", "--watch", "--", "--msg", "no"}, "prod yes m --msg no"},
	} {
		_, order := s.perform(0, nil, append([]string{"deploy"}, one.words...)...)
		expectOrder(t, order, one.want)
	}
}

// inShell writes a word that a person can copy to the shell of this system.
func inShell(word string) string {
	written, _ := system.ShellWord(runtime.GOOS, word)
	return written
}

func TestACallWithTwoReadingsRunsNothing(t *testing.T) {
	s := newStage(t, calledTask)
	for _, one := range []struct {
		words []string
		want  string
	}{
		{[]string{"--target=prod", "--watch", "no"}, "deploy has no argument no\n  Cause: --watch alone already says yes, and its value comes after the =\n  did you mean: --watch=no"},
		{[]string{"--target=prod", "--watch", "false"}, "did you mean: --watch=no"},
		{[]string{"--target=prod", "--msg", "-x"}, "--msg has no value\n  Cause: a value that starts with - needs the =\n  did you mean: --msg=-x"},
		{[]string{"--msg", "--target=prod"}, "--msg has no value\n  Cause: msg accepts"},
		{[]string{"--target", "--dry-run", "prod"}, "--target has no value"},
		{[]string{"--target", "--confirm"}, "--target has no value"},
		{[]string{"--target", "--", "prod"}, "--target has no value"},
		{[]string{"--target", ""}, "--target has no value"},
		{[]string{"--target", "--dry-rum"}, "--target has no value\n  Cause: target accepts dev, prod\n"},
		{[]string{"--target=prod", "--apps", "-x"}, "did you mean: --apps=-x"},
		{[]string{"--target=prod", "--msg", "-x y"}, "did you mean: " + inShell("--msg=-x y")},
		{[]string{"--target=prod", "msg=a > b"}, "did you mean: " + inShell("--msg=a > b")},
		{[]string{"--target", "--help"}, "--target has no value"},
		{[]string{"--target=prod", "--msg", "--help"}, "--msg has no value\n  Cause: msg accepts a text"},
		{[]string{"--target=prod", "--apps", "--help", "--plain"}, "--apps has no value"},
		{[]string{"--target", "prod", "--msg", "a", "b"}, "deploy has no argument b\n  Cause: the space ended the value of --msg"},
		{[]string{"--target", "prod", "--target", "dev"}, "--target appears twice"},
		{[]string{"--target=prod", "--watch=on"}, "  Cause: watch accepts yes, no, true, false, 1, 0\n"},
	} {
		output, order := s.perform(2, nil, append([]string{"deploy"}, one.words...)...)
		expectOrder(t, order)
		expectText(t, output, one.want)
	}
}

func TestAnEmptySecretInTheCallIsAMissingValue(t *testing.T) {
	s := newStage(t, "task login {\n  param token: secret\n  run act login\n}\n")
	for _, words := range [][]string{{"--token="}, {"--token", ""}} {
		output, order := s.perform(2, nil, append([]string{"login"}, words...)...)
		expectOrder(t, order)
		expectText(t, output, "--token has no value\n  Cause: token accepts a secret\n")
	}
}

func TestTheHelpOfATaskTakesAValueWithTheNameOfAnotherTask(t *testing.T) {
	s := newStage(t, calledTask)
	for _, words := range [][]string{{"--help"}, {"--target", "prod", "--help"}, {"--watch", "--help"}, {"--msg=", "--help"}, {"--wrong", "--help"}} {
		output, _ := s.perform(0, nil, append([]string{"deploy"}, words...)...)
		expectText(t, output, "Sends the app")
	}
	output, _ := s.perform(2, nil, "deploy", "--watch", "lint", "--help")
	expectText(t, output, "lint is a task, and a call runs one task")
}
