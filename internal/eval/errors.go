package eval

import (
	"errors"
	"path"
	"strconv"
	"strings"

	"github.com/is-equal/dale/internal/check"
	"github.com/is-equal/dale/internal/diag"
	"github.com/is-equal/dale/internal/host"
	"github.com/is-equal/dale/internal/lang"
	"github.com/is-equal/dale/internal/syntax"
	"github.com/is-equal/dale/internal/value"
)

// shownSubject says what an action is about: a path by its value, and a text by its name.
func shownSubject(a *syntax.Action, subject value.Value) string {
	family, _, _ := strings.Cut(string(a.Form), " ")
	if name, ok := a.Subject.(*syntax.Name); ok && family == "text" {
		return name.Name
	}
	return subject.String()
}

// explain turns an error of a value or of the disk into a diagnostic. Another error stays as it is.
func (f *Frame) explain(err error, name string, at diag.Place) error {
	if wrong, ok := errors.AsType[*value.Error](err); ok {
		return explainValue(wrong, name, at)
	}
	if refused, ok := errors.AsType[*host.Error](err); ok {
		return f.explainPath(refused, name, at)
	}
	return err
}

func explainValue(e *value.Error, name string, at diag.Place) error {
	switch e.ID {
	case diag.EmptySearch:
		d := diag.New(e.ID, at)
		d.Message = "the text to find is empty"
		return d.Because("every text contains an empty text")
	case diag.BadPattern:
		return diag.New(e.ID, at, e.Detail)
	case diag.NotAValueOf:
		d := diag.New(e.ID, at)
		d.Message = name + " is " + strconv.Quote(e.Got)
		return d.Because(name + " accepts " + strings.Join(e.Options, ", "))
	}
	return diag.New(e.ID, at, name)
}

// explainPath shows the path without its secrets, so it does not use the one of the error.
func (f *Frame) explainPath(e *host.Error, shown string, at diag.Place) error {
	switch e.ID {
	case diag.FileMissing, diag.FolderMissing:
		d := diag.New(diag.FileMissing, at, shown)
		if near := f.Nearest(shown); near != "" {
			return d.Suggest(near)
		}
		return d
	case diag.IsFolder:
		return diag.New(e.ID, at, shown).Because("file reads one file")
	case diag.IsFile:
		return diag.New(e.ID, at, shown).Because("folder needs a folder")
	case diag.SystemRefused:
		return diag.New(e.ID, at, shown, e.Verb, e.Err.Error())
	}
	return diag.New(e.ID, at, shown)
}

// Nearest gives the file or the folder with the closest name, or nothing.
func (f *Frame) Nearest(shown string) string {
	siblings, err := host.List(f.world.Root, path.Dir(shown))
	if err != nil {
		return ""
	}
	return diag.Nearest(shown, siblings)
}

// NotAValueOf is the error of a value that a param does not take. It has no place.
func NotAValueOf(err error, p check.Variable) diag.Diagnostic {
	d := diag.New(diag.NotAValueOf, diag.Place{}, got(err), lang.Option(p.Name), p.Name, Accepted(p.Type))
	return d.Suggest(nearestOption(err, p.Type))
}

func wrongVariable(err error, name string, t check.Type) error {
	shown := got(err)
	if t.Secret {
		shown = "${" + name + "}"
	}
	accepted := Accepted(t)
	if t.Kind == syntax.YesNoType {
		accepted += ", true, false, 1, 0"
	}
	return diag.New(diag.EnvValue, diag.Place{}, shown, name, accepted).Suggest(nearestOption(err, t))
}

// nearestOption gives nothing for a secret, because a near option tells what the value looks like.
func nearestOption(err error, t check.Type) string {
	wrong, ok := errors.AsType[*value.Error](err)
	if t.Secret || !ok {
		return ""
	}
	return diag.Nearest(wrong.Got, t.Options)
}

func got(err error) string {
	wrong, ok := errors.AsType[*value.Error](err)
	if !ok {
		return "this"
	}
	return diag.Quoted(wrong.Got)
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
