package terminal

import (
	"strings"
	"unicode"
)

// isGitHubCommand is true for a line such as ::error file=a.js::text. GitHub Actions reads it only at the start of a
// line, after any blanks, and ::add-mask:: hides a secret there:
// https://github.com/actions/runner/blob/main/src/Runner.Common/ActionCommand.cs
func isGitHubCommand(line string) bool {
	return strings.HasPrefix(strings.TrimLeftFunc(line, unicode.IsSpace), "::")
}

// withoutCommands splits the sign of each command of a copy with a space, because GitHub would do the command again, and
// two equal annotations look like two errors. The older sign ##[ is a command anywhere in the line, and a \r ends a line
// for GitHub. A mask stays: it hides the same word again, and as a text it would show the word if GitHub reads the copy
// first.
func withoutCommands(line string) string {
	parts := strings.Split(line, "\r")
	for i, part := range parts {
		if isGitHubMask(part) {
			continue
		}
		if isGitHubCommand(part) {
			part = strings.Replace(part, "::", ": :", 1)
		}
		parts[i] = strings.ReplaceAll(part, "##[", "## [")
	}
	return strings.Join(parts, "\r")
}

func isGitHubMask(line string) bool {
	const name = "add-mask"
	command, isCommand := strings.CutPrefix(strings.TrimLeftFunc(line, unicode.IsSpace), "::")
	if !isCommand {
		_, command, _ = strings.Cut(line, "##[")
	}
	return len(command) >= len(name) && strings.EqualFold(command[:len(name)], name)
}
