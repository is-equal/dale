package diag

import "regexp"

// A name in { } with no space is a hole that New fills. The texts of the language, such as { } and ${ },
// do not look like one.
var placeholder = regexp.MustCompile(`\{[a-z]+\}`)

type entry struct {
	severity   Severity
	message    string
	cause      string
	suggestion string
	code       int
}

var table = map[ID]entry{}
