package diagnostic

import (
	"errors"
	"iter"
	"strconv"
	"strings"
	"syscall"
)

// Text is a text for the screen that knows where each of its parts comes from. The screen hides the secrets only in
// what came from outside. If it changed a word of dale, a person who knows the word would read the secret in it.
// The zero Text is empty.
type Text struct {
	text string
	// origins has one Origin for each byte of text. It is empty if all of the text is from outside, because such a text
	// can be large.
	origins string
}

// Origin says where a part of a Text comes from, and how the screen writes it.
type Origin byte

const (
	// FromDale is a word of dale, a number that it counted, or a name of the file.
	FromDale Origin = iota + 1
	// FromOutside is a value, such as a variable or the output of a program.
	FromOutside
	// FromOutsideEscaped is a value inside quotes. The escapes come after the secrets are hidden.
	FromOutsideEscaped
	// FromOutsideClear is a value that gets quotes only if Clear gives them, also after the secrets are hidden.
	FromOutsideClear
	// FromOutsideCommand is a value in a command to copy. A line with a secret there goes away, because *** in the place of
	// a value makes another command.
	FromOutsideCommand
	// FromOutsideLine is a value in one line without quotes. Its line breaks, codes and invisible signs show as escapes, also
	// after the secrets are hidden, so that a value cannot look like another one or like a line of dale.
	FromOutsideLine
	// fromFile is a piece of tasks.dale. Outside this package it is FromDale, because the screen never hides a secret in
	// the words of the file: docs/language.md, section 2.5. Only Problem.WithoutLine tells it apart, because in a statement
	// that names a secret each piece of the file that an error quotes becomes ***, and never a word of dale.
	fromFile
)

// words is private, so that another package can give only a constant: a variable of the type string does not compile.
type words string

// allOrigins has each Origin as a text of one byte.
var allOrigins = [...]string{FromDale: "\x01", FromOutside: "\x02", FromOutsideEscaped: "\x03", FromOutsideClear: "\x04", FromOutsideCommand: "\x05", FromOutsideLine: "\x06", fromFile: "\x07"}

// Say is a text of dale. The values fill its names in < >, in the order in which the names first appear.
func Say(template words, values ...Text) Text {
	text, _ := fill(string(template), valuesOf(string(template), values))
	return text
}

// Outside is a text that dale did not write.
func Outside(text string) Text { return Text{text: text} }

// Quote is Quoted for a value from outside.
func Quote(text string) Text {
	return Concat(from(FromDale, `"`), from(FromOutsideEscaped, text), from(FromDale, `"`))
}

// Value is Clear for a value from outside.
func Value(text string) Text {
	if text == "" {
		return from(FromDale, Clear(text))
	}
	return from(FromOutsideClear, text)
}

// InCommand is a value of a command to copy, as system.ShellWord writes it.
func InCommand(word string) Text { return from(FromOutsideCommand, word) }

// FromFile is a name or a piece of tasks.dale, the mark ${NAME} of a secret, or a word of dale that a variable holds.
// The file cannot have a secret, so the screen writes this text as it is. Never give it a value.
func FromFile(text string) Text { return from(fromFile, text) }

// Count is a number that dale counted.
func Count(n int) Text { return from(FromDale, strconv.Itoa(n)) }

// Spaces is the room that dale leaves.
func Spaces(size int) Text { return from(FromDale, strings.Repeat(" ", size)) }

// Reason is why the system refused something. Only a fixed text of the system is known to have no value in it.
func Reason(err error) Text {
	if number, ok := errors.AsType[syscall.Errno](err); ok && number.Error() == err.Error() {
		return from(FromDale, err.Error())
	}
	return Outside(err.Error())
}

// Join puts the separator between the texts.
func Join(texts []Text, separator words) Text {
	var parts []Text
	for i, text := range texts {
		if i > 0 {
			parts = append(parts, from(FromDale, string(separator)))
		}
		parts = append(parts, text)
	}
	return Concat(parts...)
}

// Split cuts the text at each separator, except inside a value that shows it as an escape.
func (t Text) Split(separator byte) []Text {
	var parts []Text
	start := 0
	for at := range len(t.text) {
		if t.text[at] == separator && !t.OriginAt(at).isOneLine() {
			parts = append(parts, t.Slice(start, at))
			start = at + 1
		}
	}
	return append(parts, t.Slice(start, len(t.text)))
}

// isOneLine tells whether Written shows the line breaks as escapes.
func (o Origin) isOneLine() bool {
	return o == FromOutsideEscaped || o == FromOutsideClear || o == FromOutsideLine
}

// Slice gives the bytes of Raw between two places.
func (t Text) Slice(from, to int) Text {
	if t.origins == "" {
		return Text{text: t.text[from:to]}
	}
	return Text{t.text[from:to], t.origins[from:to]}
}

// Raw is the text before Written, with its secrets.
func (t Text) Raw() string { return t.text }

// OriginAt tells where a byte of Raw comes from.
func (t Text) OriginAt(at int) Origin {
	if t.origins == "" {
		return FromOutside
	}
	return Origin(t.origins[at]).shown()
}

// shown gives the origin that the screen knows.
func (o Origin) shown() Origin {
	if o == fromFile {
		return FromDale
	}
	return o
}

// Instead gives another text with the origin of the start of this one.
func (t Text) Instead(text string) Text { return from(t.OriginAt(0), text) }

// HasCommand tells whether a part is a value of a command to copy.
func (t Text) HasCommand() bool { return strings.Contains(t.origins, allOrigins[FromOutsideCommand]) }

// IsFromDale tells whether no part is from outside.
func (t Text) IsFromDale() bool {
	return t.text == "" || t.origins != "" && strings.Trim(t.origins, allOrigins[FromDale]+allOrigins[fromFile]) == ""
}

// Quoted puts the text in quotes, as Quoted does.
func (t Text) Quoted() Text {
	parts := []Text{from(FromDale, `"`)}
	for origin, text := range t.pieces() {
		if origin.shown() == FromDale {
			parts = append(parts, from(origin, FromOutsideEscaped.Written(text)))
			continue
		}
		parts = append(parts, from(FromOutsideEscaped, text))
	}
	return Concat(append(parts, from(FromDale, `"`))...)
}

var lineBreaks = strings.NewReplacer("\r", `\r`, "\n", `\n`)

// OneLine makes the line breaks visible, and in a value also the codes and the invisible signs.
func (t Text) OneLine() Text {
	var parts []Text
	for origin, text := range t.pieces() {
		switch {
		case origin.isOneLine():
			parts = append(parts, from(origin, text))
			continue
		case origin == FromOutside && hasUnclear(text):
			parts = append(parts, from(FromOutsideLine, text))
			continue
		}
		parts = append(parts, from(origin, lineBreaks.Replace(text)))
	}
	return Concat(parts...)
}

// Clear puts the text in quotes only if Clear does.
func (t Text) Clear() Text {
	if t.origins == "" {
		return Value(t.text)
	}
	if Clear(t.text) == t.text {
		return t
	}
	return t.Quoted()
}

// Parts gives the text in pieces of one origin, as the screen knows it.
func (t Text) Parts() iter.Seq2[Origin, string] {
	return func(yield func(Origin, string) bool) {
		for origin, text := range t.pieces() {
			if !yield(origin.shown(), text) {
				return
			}
		}
	}
}

// pieces is Parts with the pieces of the file apart from the words of dale.
func (t Text) pieces() iter.Seq2[Origin, string] {
	return func(yield func(Origin, string) bool) {
		if t.origins == "" {
			_ = t.text == "" || yield(FromOutside, t.text)
			return
		}
		text, origins := t.text, t.origins
		for len(text) > 0 {
			size := len(origins) - len(strings.TrimLeft(origins, origins[:1]))
			if !yield(Origin(origins[0]), text[:size]) {
				return
			}
			text, origins = text[size:], origins[size:]
		}
	}
}

// String is the whole text with its secrets. Only the screen can write it, after it hides them.
func (t Text) String() string {
	if t.origins == "" {
		return t.text
	}
	var all strings.Builder
	for origin, text := range t.Parts() {
		all.WriteString(origin.Written(text))
	}
	return all.String()
}

// Written gives the form that the screen shows for a part of this origin.
func (o Origin) Written(text string) string {
	switch o {
	case FromOutsideEscaped:
		quoted := Quoted(text)
		return quoted[1 : len(quoted)-1]
	case FromOutsideClear:
		return Clear(text)
	case FromOutsideLine:
		return visible(text)
	}
	return text
}

func from(origin Origin, text string) Text {
	if origin == FromOutside {
		return Text{text: text}
	}
	return Text{text, strings.Repeat(allOrigins[origin], len(text))}
}

// Concat puts the texts one after the other.
func Concat(texts ...Text) Text {
	if len(texts) == 1 {
		return texts[0]
	}
	size, allOutside := 0, true
	for _, one := range texts {
		size += len(one.text)
		allOutside = allOutside && one.origins == ""
	}
	var text, origins strings.Builder
	text.Grow(size)
	for _, one := range texts {
		text.WriteString(one.text)
	}
	if allOutside {
		return Text{text: text.String()}
	}
	origins.Grow(size)
	for _, one := range texts {
		if one.origins == "" {
			one.origins = strings.Repeat(allOrigins[FromOutside], len(one.text))
		}
		origins.WriteString(one.origins)
	}
	return Text{text.String(), origins.String()}
}

// Indented puts spaces of dale after each line break. In a value with quotes, a line break becomes \n.
func (t Text) Indented(size int) Text {
	lines := t.Split('\n')
	for i := range lines[1:] {
		lines[i+1] = Concat(Spaces(size), lines[i+1])
	}
	return Join(lines, "\n")
}
