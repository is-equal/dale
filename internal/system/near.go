package system

import (
	"slices"
	"strings"
)

// minNearWord is the shortest word in which one other letter is a typing mistake and not another word. Shorter
// words have many real pairs, such as ID and IID, HTTP and HTTPS, APP and API, and STAGE and STATE.
const minNearWord = 6

// givenNames has the names that a system, a shell, a terminal or a pipeline gives, and the ones that dale reads.
// No person typed them, so LOGNAME is no mistake for LOG_NAME.
var givenNames = []string{
	"APPDATA", "COLORFGBG", "COLORTERM", "COLUMNS", "COMPUTERNAME", "DISPLAY", "HISTFILE", "HISTSIZE", "HOMEDRIVE",
	"HOMEPATH", "HOSTFILE", "HOSTNAME", "HOSTTYPE", "LOCALAPPDATA", "LOGNAME", "LOGONSERVER", "MACHTYPE", "MANPATH",
	"OLDPWD", "OSTYPE", "PATHEXT", "PROGRAMDATA", "PROGRAMFILES", "SESSIONNAME", "SYSTEMDRIVE", "SYSTEMROOT", "TMPDIR",
	"USERDOMAIN", "USERNAME", "USERPROFILE", "WINDIR",
	"DALE_RESOURCES", "DALE_TASK", "GITHUB_ACTIONS", "GIT_PREFIX", "LC_CTYPE", "NO_COLOR", "XDG_CACHE_HOME",
}

// Near gives the name in the environment that looks like a typing mistake of a name, or nothing. The names in
// declared are no mistake.
func (e Env) Near(name string, declared []string) string {
	right := slices.Clone(givenNames)
	for _, other := range declared {
		right = append(right, e.key(other))
	}
	var near []string
	for key, variable := range e.state().vars {
		if isNear(e.key(name), key) && !slices.Contains(right, key) {
			near = append(near, variable.Name)
		}
	}
	if len(near) == 0 {
		return ""
	}
	return slices.Min(near)
}

// isNear accepts one letter or _ that is missing, extra or changed inside a word, and two neighbors that changed
// places. At the start or at the end of a word, one letter makes another word, as in ACTIONS, HANDLER and RPROMPT.
func isNear(a, b string) bool {
	long, short := a, b
	if len(long) < len(short) {
		long, short = short, long
	}
	start := 0
	for start < len(short) && long[start] == short[start] {
		start++
	}
	end := 0
	for end < len(short)-start && long[len(long)-1-end] == short[len(short)-1-end] {
		end++
	}
	other, instead := long[start:len(long)-end], short[start:len(short)-end]
	if strings.ContainsFunc(other+instead, func(r rune) bool { return !isLetter(r) }) {
		return false
	}

	before := long[strings.LastIndex(long[:start], "_")+1 : start]
	after, _, _ := strings.Cut(long[len(long)-end:], "_")
	if len(before)+len(other)+len(after) < minNearWord {
		return false
	}
	if len(other) == 2 && len(instead) == 2 {
		return other[0] == instead[1] && other[1] == instead[0]
	}
	return len(other) == 1 && before != "" && after != ""
}

func isLetter(r rune) bool {
	return r == '_' || 'a' <= r && r <= 'z' || 'A' <= r && r <= 'Z'
}
