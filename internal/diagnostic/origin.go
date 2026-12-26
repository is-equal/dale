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
	text    string
	origins string // one Origin for each byte of text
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
)

// words is private, so that another package can give only a constant: a variable of the type string does not compile.
type words string

// Say is a text of dale. The values fill its names in < >, in the order in which the names first appear.
func Say(template words, values ...Text) Text {
	text, _ := fill(string(template), valuesOf(string(template), values))
	return text
}

// Outside is a text that dale did not write.
func Outside(text string) Text { return from(FromOutside, text) }

// Quote is Quoted for a value from outside.
func Quote(text string) Text {
	return concat(from(FromDale, `"`), from(FromOutsideEscaped, text), from(FromDale, `"`))
}

// Value is Clear for a value from outside.
func Value(text string) Text {
	if text == "" {
		return from(FromDale, Clear(text))
	}
	return from(FromOutsideClear, text)
}

// FromFile is a name or a piece of tasks.dale, or the mark ${NAME} of a secret. The file cannot have a secret, so the
// screen writes this text as it is. Never give it a value.
func FromFile(text string) Text { return from(FromDale, text) }

// Count is a number that dale counted.
func Count(n int) Text { return from(FromDale, strconv.Itoa(n)) }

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
	return concat(parts...)
}

// Parts gives the text in pieces of one origin.
func (t Text) Parts() iter.Seq2[Origin, string] {
	return func(yield func(Origin, string) bool) {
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
	}
	return text
}

func from(origin Origin, text string) Text {
	return Text{text, strings.Repeat(string([]byte{byte(origin)}), len(text))}
}

func concat(texts ...Text) Text {
	var text, origins strings.Builder
	for _, one := range texts {
		text.WriteString(one.text)
		origins.WriteString(one.origins)
	}
	return Text{text.String(), origins.String()}
}

// indented puts spaces of dale after each line break. In a value with quotes, a line break becomes \n.
func (t Text) indented(size int) Text {
	var parts []Text
	for origin, text := range t.Parts() {
		if origin == FromOutsideEscaped || origin == FromOutsideClear {
			parts = append(parts, from(origin, text))
			continue
		}
		for i, line := range strings.Split(text, "\n") {
			if i > 0 {
				parts = append(parts, from(FromDale, "\n"+strings.Repeat(" ", size)))
			}
			parts = append(parts, from(origin, line))
		}
	}
	return concat(parts...)
}
