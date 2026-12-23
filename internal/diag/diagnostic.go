// Package diag has the table of the errors and the warnings of dale, and draws them. It does not decide
// when there is an error.
package diag

import "strings"

// Place is where a piece of a file is. Line and Column start at 1, and Column and Width count characters.
// Width is the part of the piece that is on its first line. The zero Place means that there is no place,
// as in an error of the command line.
type Place struct {
	File   string
	Line   int
	Column int
	Width  int
}

type Severity int

const (
	Error Severity = iota
	Warning
)

// Diagnostic is an error or a warning. Never put the value of a secret in one of its texts: use its name.
type Diagnostic struct {
	ID       ID
	Severity Severity
	Place    Place
	Message  string
	// Cause can have several lines.
	Cause      string
	Suggestion string
	// Questions has the lines of the questions that wait for a person, such as "Question: Updates the site".
	Questions []string
	// Next says what to do, and can have several lines.
	Next string
	// Code is the exit code of dale.
	Code int
}

// New makes a diagnostic from the table. The args fill the names in < > of the texts of the entry, in the
// order in which the names first appear in the message, the cause and the suggestion. A cause or a suggestion
// whose names have no arg stays out, because the caller gives its own with Because or Suggest.
func New(id ID, at Place, args ...string) Diagnostic {
	e := table[id]
	values := valuesOf(e, args)
	message, _ := fill(e.message, values)
	d := Diagnostic{ID: id, Severity: e.severity, Place: at, Message: message, Code: e.code}
	if e.severity == Error && e.code == 0 {
		d.Code = 2
	}
	if cause, whole := fill(e.cause, values); whole {
		d.Cause = cause
	}
	if id == TooEarly {
		d.Cause = untilThen[values["word"]]
	}
	if suggestion, whole := fill(e.suggestion, values); whole {
		d.Suggestion = suggestion
	}
	return d
}

// Because gives the same diagnostic with another cause. An empty cause takes the line out.
func (d Diagnostic) Because(cause string) Diagnostic {
	d.Cause = cause
	return d
}

// Suggest gives the same diagnostic with another text for "did you mean".
func (d Diagnostic) Suggest(suggestion string) Diagnostic {
	d.Suggestion = suggestion
	return d
}

// Error gives the first line, so that a Diagnostic can be used as an error.
func (d Diagnostic) Error() string {
	return d.headline()
}

func valuesOf(e entry, args []string) map[string]string {
	values := map[string]string{}
	for _, name := range namesIn(e.message + e.cause + e.suggestion) {
		if len(args) == 0 {
			return values
		}
		if _, seen := values[name]; seen {
			continue
		}
		values[name] = args[0]
		args = args[1:]
	}
	return values
}

func fill(template string, values map[string]string) (text string, whole bool) {
	whole = true
	text = placeholder.ReplaceAllStringFunc(template, func(name string) string {
		value, ok := values[strings.Trim(name, "<>")]
		if !ok {
			whole = false
			return name
		}
		return value
	})
	return text, whole
}

func namesIn(template string) []string {
	names := placeholder.FindAllString(template, -1)
	for i, name := range names {
		names[i] = strings.Trim(name, "<>")
	}
	return names
}
