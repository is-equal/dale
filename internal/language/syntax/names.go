package syntax

import "slices"

// ready has the values that dale gives. Only their names have an @, so a new one never takes a name of a file.
var ready = map[string]LanguageVersion{
	"@root":           V01,
	"@system":         V01,
	"@args":           V01,
	"@output":         V01,
	"@pipe":           V01,
	"@home":           V02,
	"@system_arch":    V02,
	"@system_name":    V02,
	"@system_temp":    V02,
	"@system_cache":   V02,
	"@exit_code":      V02,
	"@status":         V02,
	"@system_version": V03,
}

// starters has each word that begins a step, a value, an action, a type or a line of a block, of all versions, with the
// verbs that follow a family. It also has the words that join values and questions, such as is and default. None of them
// can be the name of a value. A word that only comes after one of them, such as path, is not here, because its place is
// never confused. The name of a spawn is not here either, because name = is always a value.
var starters = map[string][]string{
	"include": nil, "task": nil, "function": nil, "lock": nil, "help": nil, "param": nil, "needs": nil,

	"run": nil, "quiet": nil, "in": nil, "check": nil, "spawn": nil, "wait": nil, "if": nil, "else": nil, "for": nil,
	"on": nil, "print": nil, "confirm": nil, "fail": nil, "skip": nil, "return": nil,
	"stdin": nil, "stdout": nil, "timeout": nil, "interval": nil,
	// These come in 0.2 and 0.3. They are reserved now, so that a new version never breaks a file.
	"download": nil, "request": nil, "response": nil, "retry": nil, "query": nil, "header": nil, "body": nil,
	"method": nil, "sha256": nil, "executable": nil,

	"is": nil, "not": nil, "and": nil, "or": nil, "default": nil, "yes": nil, "no": nil, "nil": nil, "now": nil,
	"number": nil, "secret": nil,
	// These are the yes, no and nil of other languages.
	"true": nil, "false": nil, "null": nil,

	"file":    {"exists", "size", "sha256", "read", "write", "append", "delete", "copy", "move"},
	"folder":  {"exists", "list", "glob", "create", "delete", "copy", "move", "temporary"},
	"text":    {"contains", "lines", "split", "find", "extract", "matches", "replace", "upper", "lower", "trim", "floor", "pad"},
	"list":    {"size", "item", "join", "contains", "sort", "add"},
	"json":    {"get", "keys", "set", "add", "remove"},
	"version": {"bump", "latest", "major", "minor", "patch", "prerelease"},
	"program": {"exists", "path"},
	"env":     {"exists"},
}

var betterNames = map[string]string{
	"body":       "payload",
	"default":    "fallback",
	"download":   "downloaded",
	"env":        "target",
	"executable": "binary",
	"file":       "path",
	"folder":     "dir",
	"header":     "headers",
	"json":       "data",
	"list":       "items",
	"method":     "http_method",
	"number":     "count",
	"program":    "tool",
	"query":      "search",
	"response":   "answer",
	"retry":      "attempts",
	"secret":     "token",
	"sha256":     "checksum",
	"text":       "content",
	"version":    "app_version",
}

// ReadyValue gives the version of a value that dale gives, such as @root. ok is false for another name.
func ReadyValue(name string) (since LanguageVersion, ok bool) {
	since, ok = ready[name]
	return since, ok
}

// ReadyValues gives the names of the values that dale gives up to a version, in order.
func ReadyValues(until LanguageVersion) []string {
	var names []string
	for name, since := range ready {
		if since <= until {
			names = append(names, name)
		}
	}
	slices.Sort(names)
	return names
}

// IsReserved tells whether a name is a word of the language that no value, param or for can take.
func IsReserved(name string) bool {
	_, isStarter := starters[name]
	return isStarter
}

// FreeName gives a name to use in the place of a reserved one, or "" if isTaken knows all of them. A name that is not
// reserved stays the same.
func FreeName(name string, isTaken func(string) bool) string {
	if !IsReserved(name) {
		return name
	}
	for _, free := range []string{betterNames[name], "my_" + name} {
		if free != "" && !isTaken(free) {
			return free
		}
	}
	return ""
}

// VerbsNow gives the verbs of a family that this version has.
func VerbsNow(family string) []string {
	return slices.DeleteFunc(slices.Clone(starters[family]), func(verb string) bool { return !Arrived(FormOf(family, verb)) })
}

// Verbs gives the words that can follow a family, such as file, and what it is about.
func Verbs(family string) []string {
	return starters[family]
}
