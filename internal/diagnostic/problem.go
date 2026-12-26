// Package diagnostic has the table of the errors and the warnings of dale, and draws them. It does not decide
// when there is an error.
package diagnostic

import (
	"slices"
	"strings"
)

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

// Problem is an error or a warning. Never put the value of a secret in one of its texts: use its name.
type Problem struct {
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

	origins texts
}

// texts has the texts of a Problem with the origin of each part.
type texts struct {
	message, cause, suggestion, next Text
	questions                        []Text
}

// originOf gives the known origin of a text. A caller that wrote the field itself did not say where the text comes
// from, so all of it is from outside.
func originOf(field string, known Text) Text {
	if known.String() == field {
		return known
	}
	return Outside(field)
}

// New makes a diagnostic from the table. The args fill the names in < > of the texts of the entry, in the
// order in which the names first appear in the message, the cause and the suggestion. A cause or a suggestion
// whose names have no arg stays out, because the caller gives its own with Because or Suggest. The name of the hole
// says whether an arg is from outside.
func New(id ID, at Place, args ...string) Problem {
	e := table[id]
	names := namesIn(e.template())
	values := make([]Text, min(len(args), len(names)))
	for i := range values {
		values[i] = Outside(args[i])
		if neverOutside[names[i]] {
			values[i] = FromFile(args[i])
		}
	}
	return Make(id, at, values...)
}

// Make is New for a caller that knows where each value comes from.
func Make(id ID, at Place, args ...Text) Problem {
	e := table[id]
	values := valuesOf(e.template(), args)
	message, _ := fill(e.message, values)
	d := Problem{ID: id, Severity: e.severity, Place: at, Code: e.code}.WithMessage(message)
	if e.severity == Error && e.code == 0 {
		d.Code = 2
	}
	if cause, whole := fill(e.cause, values); whole {
		d = d.WithCause(cause)
	}
	if id == TooEarly {
		d = d.WithCause(from(FromDale, untilThen[values["word"].String()]))
	}
	if suggestion, whole := fill(e.suggestion, values); whole {
		d = d.WithSuggestion(suggestion)
	}
	return d
}

// WithMessage gives the same diagnostic with another message.
func (d Problem) WithMessage(message Text) Problem {
	d.Message, d.origins.message = message.String(), message
	return d
}

// WithCause gives the same diagnostic with another cause. An empty cause takes the line out.
func (d Problem) WithCause(cause Text) Problem {
	d.Cause, d.origins.cause = cause.String(), cause
	return d
}

// WithSuggestion gives the same diagnostic with another text for "did you mean".
func (d Problem) WithSuggestion(suggestion Text) Problem {
	d.Suggestion, d.origins.suggestion = suggestion.String(), suggestion
	return d
}

// WithNext gives the same diagnostic with another text of what to do.
func (d Problem) WithNext(next Text) Problem {
	d.Next, d.origins.next = next.String(), next
	return d
}

// WithQuestion adds the line of a question that waits for a person.
func (d Problem) WithQuestion(question Text) Problem {
	d.origins.questions = append(d.questionTexts(), question)
	d.Questions = append(slices.Clone(d.Questions), question.String())
	return d
}

// Because is WithCause for a text whose origin is not known.
func (d Problem) Because(cause string) Problem { return d.WithCause(Outside(cause)) }

// Suggest is WithSuggestion for a text whose origin is not known.
func (d Problem) Suggest(suggestion string) Problem { return d.WithSuggestion(Outside(suggestion)) }

// OfFile is for a diagnostic of the check of the file. All its words are from the file, which cannot have a secret.
func (d Problem) OfFile() Problem {
	d.origins = texts{
		message: FromFile(d.Message), cause: FromFile(d.Cause), suggestion: FromFile(d.Suggestion), next: FromFile(d.Next),
	}
	return d
}

func (d Problem) MessageText() Text { return originOf(d.Message, d.origins.message) }

func (d Problem) CauseText() Text { return originOf(d.Cause, d.origins.cause) }

func (d Problem) questionTexts() []Text {
	texts := make([]Text, len(d.Questions))
	for i, question := range d.Questions {
		texts[i] = Outside(question)
		if i < len(d.origins.questions) {
			texts[i] = originOf(question, d.origins.questions[i])
		}
	}
	return texts
}

// Error gives the first line, so that a Problem can be used as an error.
func (d Problem) Error() string {
	return d.headline().String()
}

func valuesOf(template string, args []Text) map[string]Text {
	values := map[string]Text{}
	for i, name := range namesIn(template) {
		if i < len(args) {
			values[name] = args[i]
		}
	}
	return values
}

func fill(template string, values map[string]Text) (text Text, whole bool) {
	var parts []Text
	whole = true
	pos := 0
	for _, at := range placeholder.FindAllStringIndex(template, -1) {
		value, ok := values[template[at[0]+1:at[1]-1]]
		if !ok {
			whole = false
			value = from(FromDale, template[at[0]:at[1]])
		}
		parts = append(parts, from(FromDale, template[pos:at[0]]), value)
		pos = at[1]
	}
	return Concat(append(parts, from(FromDale, template[pos:]))...), whole
}

// namesIn gives each name once, in the order in which it first appears.
func namesIn(template string) []string {
	var names []string
	for _, hole := range placeholder.FindAllString(template, -1) {
		if name := strings.Trim(hole, "<>"); !slices.Contains(names, name) {
			names = append(names, name)
		}
	}
	return names
}
