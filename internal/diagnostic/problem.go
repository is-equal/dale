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
	// lineHidden tells whether the statement of the problem names a secret, so that no text shows a part of its line.
	lineHidden bool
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

// ownHoles has the names that only words of dale fill, so that WithoutLine leaves them as they are. Each caller gives a
// constant there, or a word of a fixed table, and TestEachOwnHoleGetsOnlyWordsOfDale refuses any other value.
var ownHoles = map[ID][]string{
	TooEarly: {"version"}, MissingPart: {"word"}, HiddenSign: {"sign"}, NoBracesHere: {"kind", "word"},
	NameTaken: {"kind"}, WrongType: {"type"}, UnknownAction: {"family"}, NeedsFamily: {"family"},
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
		if slices.Contains(ownHoles[id], names[i]) {
			values[i] = from(FromDale, args[i])
		}
	}
	return Make(id, at, values...)
}

// Early is the error of a form of a later version. form is its name in the table of the forms, and never a word of the file.
func Early(at Place, form, version string) Problem {
	return Make(TooEarly, at, from(FromDale, form), from(FromDale, version))
}

// Unexpected is the error of a piece that the grammar does not have here, for a piece that the code writes. Only a
// constant fills it, so that a statement that names a secret still shows it.
func Unexpected(at Place, piece words) Problem {
	return Make(NotExpected, at, Say(piece))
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

// WithMessage gives the same diagnostic with another message. It is one line, so that a value cannot add one that looks
// like a line of dale. Only the text of a fail can have more, because the person wrote it.
func (d Problem) WithMessage(message Text) Problem {
	if d.ID != OwnMessage {
		message = message.OneLine()
	}
	d.Message, d.origins.message = message.String(), message
	return d
}

// WithCause gives the same diagnostic with another cause. An empty cause takes the line out.
func (d Problem) WithCause(cause Text) Problem {
	d.Cause, d.origins.cause = cause.String(), cause
	return d
}

// WithSuggestion gives the same diagnostic with another text for "did you mean".
// A suggestion that dale cut has none, because the person would write the line without its end.
func (d Problem) WithSuggestion(suggestion Text) Problem {
	if isCut(suggestion.String()) {
		suggestion = Text{}
	}
	d.Suggestion, d.origins.suggestion = suggestion.String(), suggestion
	return d
}

// isCut tells whether a … ends a word that is too long. A … that stands for any text comes after a space, or alone in
// quotes or in { }.
func isCut(suggestion string) bool {
	for before, after, found := strings.Cut(suggestion, cut); found; before, after, found = strings.Cut(after, cut) {
		isPlace := before == "" || strings.HasSuffix(before, " ") || strings.HasSuffix(before, `"`) && strings.HasPrefix(after, `"`) ||
			strings.HasSuffix(before, "{") && strings.HasPrefix(after, "}")
		if !isPlace {
			return true
		}
	}
	return false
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

// WithoutLine gives the same diagnostic for a statement that names a secret, whose line no text shows: docs/language.md,
// section 2.5. Only the words of dale stay in the message and the questions, and each other piece becomes ***. The cause
// stays only if all of it is of dale. There is no suggestion and no next step, because they copy a part of the line.
func (d Problem) WithoutLine() Problem {
	if d.lineHidden {
		return d
	}
	cause := d.CauseText()
	if !cause.isOfDale() {
		cause = Text{}
	}
	questions := d.questionTexts()
	d = d.WithMessage(d.MessageText().onlyOfDale()).WithCause(cause).WithSuggestion(Text{}).WithNext(Text{})
	d.Questions, d.origins.questions = nil, nil
	for _, question := range questions {
		d = d.WithQuestion(question.onlyOfDale())
	}
	d.lineHidden = true
	return d
}

// onlyOfDale gives the text with *** in place of each run of pieces that is not a word of dale.
func (t Text) onlyOfDale() Text {
	var parts []Text
	inHidden := false
	for origin, part := range t.pieces() {
		if origin == FromDale {
			parts, inHidden = append(parts, from(FromDale, part)), false
			continue
		}
		if !inHidden {
			parts = append(parts, from(FromDale, hiddenValue))
		}
		inHidden = true
	}
	return Concat(parts...)
}

// isOfDale tells whether each piece is a word of dale, and none is a piece of the file.
func (t Text) isOfDale() bool {
	return t.text == "" || t.origins != "" && strings.Trim(t.origins, allOrigins[FromDale]) == ""
}

// StopsOnlyItsTask tells whether a call that does not reach the place of the error goes on.
func (d Problem) StopsOnlyItsTask() bool { return table[d.ID].onlyItsTask }

// IsOfTheFile tells whether the error is a mistake in the words of the file, also when only the plan finds it. An error that
// a call or a run can give is about a value, except a shell with a command inside, whose texts never have one.
func (d Problem) IsOfTheFile() bool {
	when := table[d.ID].when
	return d.ID == ShellCommand || when&(inRead|inCheck) != 0 && when&(inCall|inRun) == 0
}

// Because is WithCause for a constant, whose words are all of dale.
func (d Problem) Because(cause words) Problem { return d.WithCause(from(FromDale, string(cause))) }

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
	for _, at := range placeholder().FindAllStringIndex(template, -1) {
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
	for _, hole := range placeholder().FindAllString(template, -1) {
		if name := strings.Trim(hole, "<>"); !slices.Contains(names, name) {
			names = append(names, name)
		}
	}
	return names
}
