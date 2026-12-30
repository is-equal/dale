package syntax

import (
	"regexp"
	"strings"
	"sync"
)

var (
	valueName = sync.OnceValue(func() *regexp.Regexp { return regexp.MustCompile(`^[a-z][a-z0-9_]*$`) })
	taskName  = sync.OnceValue(func() *regexp.Regexp { return regexp.MustCompile(`^[a-z][a-z0-9_-]*$`) })
	// wordStart finds where a new word starts in a name such as webPort or HTTPProxy.
	wordStart = sync.OnceValue(func() *regexp.Regexp { return regexp.MustCompile(`([a-z0-9])([A-Z])|([A-Z])([A-Z][a-z])`) })
)

// IsValueName tells whether a value, a param or the name of a for can have this name.
func IsValueName(name string) bool { return valueName().MatchString(name) }

// IsTaskName tells whether a task, a function or a lock can have this name.
func IsTaskName(name string) bool { return taskName().MatchString(name) }

// ValueName gives the right form of the name of a value, such as web_port for webPort. It can be a reserved word.
func ValueName(name string) string {
	return strings.TrimLeft(strings.ReplaceAll(splitWords(name, "_"), "-", "_"), "@_0123456789")
}

// TaskName gives the right name for a task, such as build-android for buildAndroid.
func TaskName(name string) string { return splitWords(strings.TrimPrefix(name, "@"), "-") }

func splitWords(name, separator string) string {
	return strings.ToLower(wordStart().ReplaceAllString(name, "${1}${3}"+separator+"${2}${4}"))
}

// Option gives the option of the command line for a param, such as web-port for web_port.
func Option(param string) string { return strings.ReplaceAll(param, "_", "-") }
