package lang

import "slices"

// ready has the values that dale gives. Only their names have an @, so a new one never takes a name of a file.
var ready = map[string]Version{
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
	"@system_version": V03,
}

var reserved = []string{"is", "not", "and", "or", "if", "else", "in", "run", "yes", "no", "nil", "null", "true", "false"}

var verbs = map[string][]string{
	"file":    {"exists", "size", "sha256", "read", "write", "append", "delete", "copy", "move"},
	"folder":  {"exists", "list", "glob", "create", "delete", "copy", "move", "temporary"},
	"text":    {"contains", "lines", "split", "find", "extract", "matches", "replace", "upper", "lower", "trim", "floor", "pad"},
	"list":    {"size", "item", "join", "contains", "sort", "add"},
	"json":    {"get", "keys", "set", "add", "remove"},
	"version": {"bump", "latest", "major", "minor", "patch", "prerelease"},
	"program": {"exists", "path"},
	"env":     {"exists"},
}

// ReadyValue gives the version of a value that dale gives, such as @root. ok is false for another name.
func ReadyValue(name string) (since Version, ok bool) {
	since, ok = ready[name]
	return since, ok
}

// ReadyValues gives the names of the values that dale gives up to a version, in order.
func ReadyValues(until Version) []string {
	var names []string
	for name, since := range ready {
		if since <= until {
			names = append(names, name)
		}
	}
	slices.Sort(names)
	return names
}

// IsReserved tells whether a word of the language can never be the name of a value.
func IsReserved(name string) bool {
	return slices.Contains(reserved, name)
}

// VerbsNow gives the verbs of a family that this version has.
func VerbsNow(family string) []string {
	var now []string
	for _, verb := range verbs[family] {
		if Arrived(FormOf(family, verb)) {
			now = append(now, verb)
		}
	}
	return now
}

// Verbs gives the words that can follow a family, such as file, and what it is about.
func Verbs(family string) []string {
	return verbs[family]
}
