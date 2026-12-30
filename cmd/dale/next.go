package main

import (
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/is-equal/dale/internal/diagnostic"
	"github.com/is-equal/dale/internal/language/check"
	"github.com/is-equal/dale/internal/system"
	"github.com/is-equal/dale/internal/terminal"
)

// nextStep tells how to repeat the call of the person, with a question before it. If a value cannot be
// in the command, there is no command to copy, because without the value a param takes its default. hasSecret is the one
// of the screen.
func nextStep(goos string, task *check.Task, c call, usesPipe bool, hasSecret func(diagnostic.Text) bool) diagnostic.Text {
	if missing := missingFromCommand(goos, task, c, hasSecret); len(missing) > 0 {
		return repeatByHand(c, usesPipe, missing)
	}
	before := diagnostic.Say("dale <task>", diagnostic.FromFile(c.task))
	if usesPipe {
		before = diagnostic.Say("some-program | <call>", before)
	}
	var given, after []diagnostic.Text
	for _, word := range c.words {
		given = append(given, diagnostic.Say(" <word>", givenParam(goos, task, word)))
	}
	if c.hasArgs {
		after = append(after, diagnostic.Say(" --"))
	}
	for _, word := range c.args {
		after = append(after, diagnostic.Say(" <word>", shellWord(goos, "", word)))
	}
	next := diagnostic.Say("show the person \"<call> --dry-run<args>\".\nIf they agree, run \"<call> --confirm<args>\"",
		diagnostic.Concat(append([]diagnostic.Text{before}, given...)...), diagnostic.Concat(after...))
	if !fitsInError(next) {
		return repeatByHand(c, usesPipe, []diagnostic.Text{diagnostic.Say("Give each value again as in this call, because the command is too long to show")})
	}
	return next
}

// fitsInError tells whether the screen shows each line of a Next whole, because a part of a command is another command.
func fitsInError(next diagnostic.Text) bool {
	room := terminal.MaxLine - len("  Next: ")
	return !slices.ContainsFunc(next.Split('\n'), func(line diagnostic.Text) bool { return utf8.RuneCountInString(line.String()) > room })
}

// givenParam is a word such as --env=dev. Its option is the name of a param, and only the rest can be from outside.
func givenParam(goos string, task *check.Task, word string) diagnostic.Text {
	option, value, _ := strings.Cut(word, "=")
	if isOption(task, option, value) {
		return diagnostic.FromFile(shellWord(goos, "", word).Raw())
	}
	return shellWord(goos, option+"=", value)
}

// isOption tells whether the file has the value of an option such as --env, as one of the choices of its param.
func isOption(task *check.Task, option, value string) bool {
	param := paramOf(task, strings.TrimPrefix(option, "--"))
	return param != nil && slices.Contains(param.Type.Options, value)
}

// missingFromCommand has a line for each value of the call that a command cannot show, and never the value.
func missingFromCommand(goos string, task *check.Task, c call, hasSecret func(diagnostic.Text) bool) []diagnostic.Text {
	var missing []diagnostic.Text
	add := func(line diagnostic.Text) {
		if !slices.Contains(missing, line) {
			missing = append(missing, line)
		}
	}
	for _, word := range c.words {
		option, value, _ := strings.Cut(word, "=")
		name := diagnostic.FromFile(option)
		if hidesValue(task, option) || !isOption(task, option, value) && hasSecret(diagnostic.Say("<option>=<value>", name, diagnostic.Outside(value))) {
			add(diagnostic.Say("Give <option> the same value again, because dale does not show a secret", name))
		} else if _, ok := system.ShellWord(goos, word); !ok {
			add(diagnostic.Say("Give <option> the same value again, because one line cannot hold it safely", name))
		}
	}
	for i, word := range c.args {
		if hasSecret(diagnostic.Outside(word)) {
			add(diagnostic.Say("Give word <place> after -- again in its place, because dale does not show a secret", diagnostic.Count(i+1)))
		} else if _, ok := system.ShellWord(goos, word); !ok {
			add(diagnostic.Say("Give word <place> after -- again in its place, because one line cannot hold it safely", diagnostic.Count(i+1)))
		}
	}
	return missing
}

func repeatByHand(c call, usesPipe bool, missing []diagnostic.Text) diagnostic.Text {
	var place diagnostic.Text
	if c.hasArgs {
		place = diagnostic.Say(" before --")
	}
	lines := []diagnostic.Text{
		diagnostic.Say("repeat the same call with --dry-run<place>, and show it to the person", place),
		diagnostic.Say("If they agree, repeat the same call with --confirm<place>", place),
	}
	if usesPipe {
		lines = append(lines, diagnostic.Say("Send the same input through the pipe each time"))
	}
	return diagnostic.Join(append(lines, missing...), ".\n")
}

// shellWord takes only a word that ShellWord can write. start is the part of the word that is from the file. The quotes
// and the signs of the shell are of dale, so only the value can have a secret.
func shellWord(goos, start, value string) diagnostic.Text {
	written, _ := system.ShellWord(goos, start+value)
	if written == start+value {
		return diagnostic.Concat(diagnostic.FromFile(start), diagnostic.InCommand(value))
	}
	quote, inside := diagnostic.FromFile(written[:1]), diagnostic.InCommand(value)
	if goos != "windows" {
		var parts []diagnostic.Text
		for i, part := range strings.Split(value, "'") {
			if i > 0 {
				parts = append(parts, diagnostic.FromFile(`'\`), diagnostic.InCommand("'"), diagnostic.FromFile("'"))
			}
			parts = append(parts, diagnostic.InCommand(part))
		}
		inside = diagnostic.Concat(parts...)
	}
	return diagnostic.Concat(quote, diagnostic.FromFile(start), inside, quote)
}

func hasSecret(task *check.Task) bool {
	return slices.ContainsFunc(task.Params, func(p check.Variable) bool { return p.Type.Secret })
}

// hidesValue tells whether the param of an option such as --token is a secret.
func hidesValue(task *check.Task, option string) bool {
	param := paramOf(task, strings.TrimPrefix(option, "--"))
	return param != nil && param.Type.Secret
}
