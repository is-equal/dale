package eval

import (
	"errors"
	"path"
	"strings"

	"github.com/is-equal/dale/internal/diagnostic"
	"github.com/is-equal/dale/internal/language/check"
	"github.com/is-equal/dale/internal/language/syntax"
	"github.com/is-equal/dale/internal/language/value"
	"github.com/is-equal/dale/internal/system"
)

// Shown gives a value as a file writes it, and a secret as ${name}.
func Shown(v value.Value) string {
	switch v.Kind() {
	case value.Text:
		return diagnostic.Quoted(v.String())
	case value.List:
		items := make([]string, len(v.Items()))
		for i, item := range v.Items() {
			items[i] = Shown(item)
		}
		return "[" + strings.Join(items, ", ") + "]"
	}
	return v.String()
}

// shownSubject says what an action is about: a path by its value, and a text by its name.
func shownSubject(a *syntax.Action, subject value.Value) string {
	family, _, _ := strings.Cut(string(a.Form), " ")
	if name, ok := a.Subject.(*syntax.Name); ok && family == "text" {
		return name.Name
	}
	return subject.String()
}

// explain turns an error of a value or of the disk into a diagnostic. Another error stays as it is.
func (f *Frame) explain(err error, name string, at diagnostic.Place) error {
	if wrong, ok := errors.AsType[*value.Error](err); ok {
		return explainValue(wrong, name, at)
	}
	if _, ok := errors.AsType[*system.Error](err); ok {
		return f.ExplainPath(err, name, at)
	}
	return err
}

func explainValue(e *value.Error, name string, at diagnostic.Place) error {
	switch e.ID {
	case diagnostic.EmptySearch:
		d := diagnostic.New(e.ID, at)
		d.Message = "the text to find is empty"
		return d.Because("every text contains an empty text")
	case diagnostic.BadPattern:
		return diagnostic.New(e.ID, at, e.Detail)
	case diagnostic.NotAValueOf:
		d := diagnostic.New(e.ID, at)
		d.Message = name + " is " + got(e, name, check.Type{})
		return d.Because(name + " accepts " + strings.Join(e.Options, ", "))
	}
	return diagnostic.New(e.ID, at, name)
}

// ExplainPath gives the diagnostic of an error of the disk. shown is the path without its secrets, so it does not use
// the one of the error.
func (f *Frame) ExplainPath(err error, shown string, at diagnostic.Place) diagnostic.Problem {
	e, ok := errors.AsType[*system.Error](err)
	if !ok {
		return diagnostic.New(diagnostic.SystemRefused, at, shown, "read", err.Error())
	}
	switch e.ID {
	case diagnostic.FileMissing, diagnostic.FolderMissing:
		d := diagnostic.New(diagnostic.FileMissing, at, shown)
		if near := f.Nearest(shown); near != "" {
			return d.Suggest(near)
		}
		return d
	case diagnostic.IsFolder:
		return diagnostic.New(e.ID, at, shown).Because("file reads one file")
	case diagnostic.IsFile:
		return diagnostic.New(e.ID, at, shown).Because("folder needs a folder")
	case diagnostic.EmptyPath:
		return diagnostic.New(e.ID, at).Because("a value in the path is empty")
	case diagnostic.TooBig:
		d := diagnostic.New(e.ID, at)
		d.Message = shown + " is too big"
		return d.Because("file reads up to 16 MB, and stdin file gives any size to a program")
	case diagnostic.SystemRefused:
		if e.Folder != "" {
			shown = path.Join(shown, e.Folder)
		}
		return diagnostic.New(e.ID, at, shown, e.Verb, e.Err.Error())
	}
	return diagnostic.New(e.ID, at, shown)
}

// Nearest gives the file or the folder with the closest name, or nothing.
func (f *Frame) Nearest(shown string) string {
	siblings, err := system.List(f.world.Root, path.Dir(shown))
	if err != nil {
		return ""
	}
	return diagnostic.Nearest(shown, siblings)
}

// NotAValueOf is the error of a value that a param does not take. written is the param as the call writes it.
func NotAValueOf(err error, at diagnostic.Place, p check.Variable, written string) diagnostic.Problem {
	d := diagnostic.New(diagnostic.NotAValueOf, at, got(err, p.Name, p.Type), written, p.Name, Accepted(p.Type))
	return d.Suggest(nearestOption(err, p.Name, p.Type))
}

func wrongVariable(err error, name string, t check.Type) error {
	accepted := Accepted(t)
	if t.Kind == syntax.YesNoType {
		accepted += ", true, false, 1, 0"
	}
	return diagnostic.New(diagnostic.EnvValue, diagnostic.Place{}, got(err, name, t), name, accepted).Suggest(nearestOption(err, name, t))
}

// nearestOption gives nothing for a secret, because a near option tells what the value looks like.
func nearestOption(err error, name string, t check.Type) string {
	wrong, ok := errors.AsType[*value.Error](err)
	if !ok || canHoldSecret(name, t) {
		return ""
	}
	return diagnostic.Nearest(wrong.Got, t.Options)
}

// canHoldSecret is also true for a name such as API_KEY with another type, because the wrong value can be the key.
func canHoldSecret(name string, t check.Type) bool {
	return t.Secret || check.SecretWord(name) != ""
}

func got(err error, name string, t check.Type) string {
	wrong, ok := errors.AsType[*value.Error](err)
	if !ok {
		return "this"
	}
	if canHoldSecret(name, t) {
		return "${" + name + "}"
	}
	return diagnostic.Quoted(wrong.Got)
}

// Accepted says what a type takes, as in "env accepts staging, production".
func Accepted(t check.Type) string {
	switch t.Kind {
	case syntax.ChoiceType:
		return strings.Join(t.Options, ", ")
	case syntax.YesNoType:
		return "yes, no"
	case syntax.NumberType:
		return "a whole number"
	case syntax.VersionType:
		return "a version"
	}
	return "a text"
}
