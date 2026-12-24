package main

import (
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/is-equal/dale/internal/language/check"
)

// nextStep tells how to repeat the call of the person, with a question before it. A secret is not in it.
func nextStep(system string, task *check.Task, c call, usesPipe bool) string {
	called := []string{"dale", c.task}
	var secret, unsafe, misplaced []string
	for _, word := range c.words {
		option, _, _ := strings.Cut(word, "=")
		safe, ok := shellWord(system, word)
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
		safe, ok := shellWord(system, word)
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

var (
	plainWord = regexp.MustCompile(`^[A-Za-z0-9_@%+:,./-][A-Za-z0-9_@%+:,./=-]*$`)
	// windowsWord has no sign that PowerShell reads in a word without quotes, such as a comma or a dot
	// after an option.
	windowsWord = regexp.MustCompile(`^[A-Za-z0-9_/-][A-Za-z0-9_/=-]*$`)
)

// shellWord writes a word so that the shell gives the same one to dale. ok is false if no form is safe.
func shellWord(system, text string) (word string, ok bool) {
	hidden := func(r rune) bool { return unicode.IsControl(r) || unicode.Is(unicode.Bidi_Control, r) }
	if !utf8.ValidString(text) || strings.ContainsFunc(text, hidden) {
		return "", false
	}
	if system == "windows" {
		return windowsShellWord(text)
	}
	if plainWord.MatchString(text) {
		return text, true
	}
	return "'" + strings.ReplaceAll(text, "'", `'\''`) + "'", true
}

// windowsShellWord gives a word that cmd and PowerShell read in the same way, because dale does not know
// which one the person uses. Inside double quotes, cmd reads % and !, and PowerShell reads $, ` and the
// curved quotes. A \ at the end takes the closing quote, and PowerShell 5 drops an empty word.
func windowsShellWord(text string) (word string, ok bool) {
	if windowsWord.MatchString(text) {
		return text, true
	}
	if text == "" || strings.HasSuffix(text, `\`) || strings.ContainsAny(text, "\"%!$`“”„") {
		return "", false
	}
	return `"` + text + `"`, true
}
