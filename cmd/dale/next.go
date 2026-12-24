package main

import (
	"slices"
	"strconv"
	"strings"

	"github.com/is-equal/dale/internal/language/check"
	"github.com/is-equal/dale/internal/system"
)

// nextStep tells how to repeat the call of the person, with a question before it. If a value cannot be
// in the command, there is no command to copy, because without the value a param takes its default.
func nextStep(goos string, task *check.Task, c call, usesPipe bool) string {
	if missing := missingFromCommand(goos, task, c); len(missing) > 0 {
		return repeatByHand(c, usesPipe, missing)
	}
	before := []string{"dale", c.task}
	if usesPipe {
		before = slices.Insert(before, 0, "some-program", "|")
	}
	before = append(before, shellWords(goos, c.words)...)
	var after []string
	if c.hasArgs {
		after = append([]string{"--"}, shellWords(goos, c.args)...)
	}
	with := func(option string) string {
		return `"` + strings.Join(slices.Concat(before, []string{option}, after), " ") + `"`
	}
	return "show the person " + with("--dry-run") + ".\nIf they agree, run " + with("--confirm")
}

// missingFromCommand has a line for each value of the call that a command cannot show, and never the value.
func missingFromCommand(goos string, task *check.Task, c call) []string {
	var missing []string
	add := func(line string) {
		if !slices.Contains(missing, line) {
			missing = append(missing, line)
		}
	}
	for _, word := range c.words {
		option, _, _ := strings.Cut(word, "=")
		if hidesValue(task, option) {
			add("Give " + option + " the same value again, because dale does not show a secret")
		} else if _, ok := system.ShellWord(goos, word); !ok {
			add("Give " + option + " the same value again, because one line cannot hold it safely")
		}
	}
	for i, word := range c.args {
		if _, ok := system.ShellWord(goos, word); !ok {
			add("Give word " + strconv.Itoa(i+1) + " after -- again in its place, because one line cannot hold it safely")
		}
	}
	return missing
}

func repeatByHand(c call, usesPipe bool, missing []string) string {
	place := ""
	if c.hasArgs {
		place = " before --"
	}
	lines := []string{
		"repeat the same call with --dry-run" + place + ", and show it to the person",
		"If they agree, repeat the same call with --confirm" + place,
	}
	if usesPipe {
		lines = append(lines, "Send the same input through the pipe each time")
	}
	return strings.Join(append(lines, missing...), ".\n")
}

// shellWords takes only words that ShellWord can write.
func shellWords(goos string, words []string) []string {
	written := make([]string, len(words))
	for i, word := range words {
		written[i], _ = system.ShellWord(goos, word)
	}
	return written
}

func hasSecret(task *check.Task) bool {
	return slices.ContainsFunc(task.Params, func(p check.Variable) bool { return p.Type.Secret })
}

// hidesValue tells whether the param of an option such as --token is a secret.
func hidesValue(task *check.Task, option string) bool {
	param := paramOf(task, strings.TrimPrefix(option, "--"))
	return param != nil && param.Type.Secret
}
