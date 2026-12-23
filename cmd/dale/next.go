package main

import (
	"regexp"
	"slices"
	"strings"

	"github.com/is-equal/dale/internal/check"
)

// nextStep tells how to repeat the call of the person, with a question before it. A secret is not in it.
func nextStep(task *check.Task, c call, usesPipe bool) string {
	called := []string{"dale", c.task}
	var missing []string
	for _, word := range c.words {
		option, _, _ := strings.Cut(word, "=")
		if !hidesValue(task, option) {
			called = append(called, shellWord(word))
			continue
		}
		if !slices.Contains(missing, option) {
			missing = append(missing, option)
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
	for _, word := range c.args {
		after = append(after, shellWord(word))
	}
	with := func(option string) string {
		return `"` + before + strings.Join(slices.Concat(called, []string{option}, after), " ") + `"`
	}
	text := "show the person " + with("--dry-run") + ".\nIf they agree, run " + with("--confirm")
	if len(missing) > 0 {
		text += ".\nAdd " + strings.Join(missing, " and ") + " again, because dale does not show a secret"
	}
	return text
}

// hidesValue tells whether the param of an option such as --token is a secret.
func hidesValue(task *check.Task, option string) bool {
	param := paramOf(task, strings.TrimPrefix(option, "--"))
	return param != nil && param.Type.Secret
}

var plainWord = regexp.MustCompile(`^[A-Za-z0-9_@%+:,./-][A-Za-z0-9_@%+:,./=-]*$`)

func shellWord(text string) string {
	if plainWord.MatchString(text) {
		return text
	}
	return "'" + strings.ReplaceAll(text, "'", `'\''`) + "'"
}
