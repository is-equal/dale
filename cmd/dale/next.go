package main

import (
	"slices"
	"strconv"
	"strings"

	"github.com/is-equal/dale/internal/language/check"
	"github.com/is-equal/dale/internal/system"
)

// nextStep tells how to repeat the call of the person, with a question before it. A secret is not in it.
func nextStep(goos string, task *check.Task, c call, usesPipe bool) string {
	called := []string{"dale", c.task}
	var secret, unsafe, misplaced []string
	for _, word := range c.words {
		option, _, _ := strings.Cut(word, "=")
		safe, ok := system.ShellWord(goos, word)
		switch {
		case hidesValue(task, option):
			secret = append(secret, option)
		case !ok:
			unsafe = append(unsafe, option)
		default:
			called = append(called, safe)
		}
	}
	before := ""
	if usesPipe {
		before = "some-program | "
	}
	var after []string
	if c.hasArgs {
		after = append(after, "--")
	}
	for i, word := range c.args {
		safe, ok := system.ShellWord(goos, word)
		if !ok {
			misplaced = append(misplaced, "word "+strconv.Itoa(i+1))
			continue
		}
		after = append(after, safe)
	}
	with := func(option string) string {
		return `"` + before + strings.Join(slices.Concat(called, []string{option}, after), " ") + `"`
	}
	text := "show the person " + with("--dry-run") + ".\nIf they agree, run " + with("--confirm")
	if len(secret) > 0 {
		text += ".\nAdd " + eachOnce(secret) + " again, because dale does not show a secret"
	}
	if len(unsafe) > 0 {
		text += ".\nAdd " + eachOnce(unsafe) + " again, because one line cannot hold its value safely"
	}
	if len(misplaced) > 0 {
		text += ".\nPut " + strings.Join(misplaced, " and ") + " after -- back in its place, because one line cannot hold it safely"
	}
	return text
}

func eachOnce(options []string) string {
	slices.Sort(options)
	return strings.Join(slices.Compact(options), " and ")
}

func hasSecret(task *check.Task) bool {
	return slices.ContainsFunc(task.Params, func(p check.Variable) bool { return p.Type.Secret })
}

// hidesValue tells whether the param of an option such as --token is a secret.
func hidesValue(task *check.Task, option string) bool {
	param := paramOf(task, strings.TrimPrefix(option, "--"))
	return param != nil && param.Type.Secret
}
