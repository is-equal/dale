package system

import (
	"regexp"
	"strings"
	"sync"
	"unicode"
	"unicode/utf8"
)

var (
	plainWord = sync.OnceValue(func() *regexp.Regexp { return regexp.MustCompile(`^[A-Za-z0-9_@%+:,./-][A-Za-z0-9_@%+:,./=-]*$`) })
	// windowsWord has no sign that PowerShell reads in a word without quotes, such as a comma or a dot
	// after an option.
	windowsWord = sync.OnceValue(func() *regexp.Regexp { return regexp.MustCompile(`^[A-Za-z0-9_/-][A-Za-z0-9_/=-]*$`) })
)

// ShellWord writes a word so that the shell of the system goos gives the same one to a program. ok is
// false if no form is safe.
func ShellWord(goos, text string) (word string, ok bool) {
	hidden := func(r rune) bool { return unicode.IsControl(r) || unicode.Is(unicode.Bidi_Control, r) }
	if !utf8.ValidString(text) || strings.ContainsFunc(text, hidden) {
		return "", false
	}
	if goos == "windows" {
		return windowsShellWord(text)
	}
	if plainWord().MatchString(text) {
		return text, true
	}
	return "'" + strings.ReplaceAll(text, "'", `'\''`) + "'", true
}

// windowsShellWord gives a word that cmd and PowerShell read in the same way, because dale does not know
// which one the person uses. Inside double quotes, cmd reads % and !, and PowerShell reads $, ` and the
// curved quotes. A \ at the end takes the closing quote, and PowerShell 5 drops an empty word.
func windowsShellWord(text string) (word string, ok bool) {
	if windowsWord().MatchString(text) {
		return text, true
	}
	if text == "" || strings.HasSuffix(text, `\`) || strings.ContainsAny(text, "\"%!$`“”„") {
		return "", false
	}
	return `"` + text + `"`, true
}
