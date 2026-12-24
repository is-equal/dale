package check

import (
	"slices"
	"strings"

	"github.com/is-equal/dale/internal/diagnostic"
	"github.com/is-equal/dale/internal/language/syntax"
)

// ShellHides tells whether a program and its arguments start a shell with a command inside, as in
// bash -c "…". A shell that runs a script file is not one of them, and neither is a shell that another
// program starts, such as ssh.
func ShellHides(words []string) bool {
	if len(words) == 0 {
		return false
	}
	args := words[1:]
	switch programName(words[0]) {
	case "env":
		return ShellHides(afterVariables(args))
	case "sh", "bash", "dash", "zsh", "ksh", "fish":
		return hasShellCommand(args)
	case "pwsh", "powershell":
		return hasPowerShellCommand(args)
	case "cmd":
		return hasCmdSigns(args)
	}
	return false
}

// ShellText gives the fixed text of a word for ShellHides, with a NUL in the place of each value.
func ShellText(word syntax.Word) string {
	const unknown = "\x00"
	var text strings.Builder
	for _, part := range word.Parts {
		if part.Name != nil {
			text.WriteString(unknown)
		}
		text.WriteString(part.Text)
	}
	if word.Spread != nil {
		text.WriteString(unknown)
	}
	return text.String()
}

func (b *body) reportShell(words []syntax.Word) {
	texts := make([]string, len(words))
	for i, word := range words {
		texts[i] = ShellText(word)
	}
	if ShellHides(texts) {
		b.report(diagnostic.New(diagnostic.ShellCommand, words[0].At))
	}
}

// programName has only small letters, because Windows finds BASH.EXE too.
func programName(path string) string {
	name := strings.ToLower(path[strings.LastIndexAny(path, `/\`)+1:])
	return strings.TrimSuffix(name, ".exe")
}

// afterVariables goes over the options and the NAME=value of env.
func afterVariables(args []string) []string {
	takesValue := []string{"-u", "--unset", "-C", "--chdir", "-P"}
	for len(args) > 0 && (strings.HasPrefix(args[0], "-") || strings.Contains(args[0], "=")) {
		if slices.Contains(takesValue, args[0]) && len(args) > 1 {
			args = args[1:]
		}
		args = args[1:]
	}
	return args
}

// hasShellCommand looks for -c in the options. After them comes a script file, and its own -c is free.
func hasShellCommand(args []string) bool {
	for i := 0; i < len(args); i++ {
		arg := args[i]
		isLong := strings.HasPrefix(arg, "--")
		switch {
		case arg == "--command" || strings.HasPrefix(arg, "--command="):
			return true
		case arg == "--" || !strings.HasPrefix(arg, "-") && !strings.HasPrefix(arg, "+"):
			return false
		case arg == "--rcfile" || arg == "--init-file":
			i++
		case isLong:
		case arg[0] == '-' && strings.Contains(arg, "c"):
			return true
		case strings.ContainsAny(arg, "oO") && i+1 < len(args) && !strings.HasPrefix(args[i+1], "-"):
			i++ // the name of the option, as in -eo pipefail
		}
	}
	return false
}

// hasPowerShellCommand accepts the short forms, because PowerShell takes any start of the name of an option.
func hasPowerShellCommand(args []string) bool {
	switches := []string{"sta", "mta", "l", "login", "i", "interactive"}
	for i := 0; i < len(args); i++ {
		name := strings.ToLower(strings.TrimLeft(args[i], "-"))
		switch {
		case name == "" || !strings.HasPrefix(args[i], "-"):
			return false
		case strings.HasPrefix("commandwithargs", name), strings.HasPrefix("encodedcommand", name), name == "cwa", name == "ec":
			return true
		case strings.HasPrefix("file", name):
			return false
		case !strings.HasPrefix(name, "no") && !slices.Contains(switches, name):
			i++ // its value, as in -ExecutionPolicy Bypass
		}
	}
	return false
}

// hasCmdSigns lets cmd /c start URL pass, because start exists only inside cmd.
func hasCmdSigns(args []string) bool {
	for i, arg := range args {
		option := strings.ToLower(arg)
		if !strings.HasPrefix(option, "/") {
			return false
		}
		if strings.Contains(option, "/c") || strings.Contains(option, "/k") {
			return strings.ContainsAny(strings.Join(args[i:], " "), "|&<>")
		}
	}
	return false
}
