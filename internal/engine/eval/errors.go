package eval

import (
	"errors"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/is-equal/dale/internal/diagnostic"
	"github.com/is-equal/dale/internal/language/check"
	"github.com/is-equal/dale/internal/language/syntax"
	"github.com/is-equal/dale/internal/language/value"
	"github.com/is-equal/dale/internal/system"
)

// Shown gives a value as a file writes it, and a secret as ${name}.
func Shown(v value.Value) diagnostic.Text {
	switch v.Kind() {
	case value.Text:
		return v.Text().Quoted()
	case value.List:
		items := make([]diagnostic.Text, len(v.Items()))
		for i, item := range v.Items() {
			items[i] = Shown(item)
		}
		return ShownList(items)
	}
	return v.Text()
}

// ShownList puts the items of a list in [ ].
func ShownList(items []diagnostic.Text) diagnostic.Text {
	return diagnostic.Say("[<items>]", diagnostic.Join(items, ", "))
}

// shownSubject says what an action is about: a path by its value, and a text by its name.
func shownSubject(a *syntax.Action, subject value.Value) diagnostic.Text {
	family, _, _ := strings.Cut(string(a.Form), " ")
	if name, ok := a.Subject.(*syntax.Name); ok && family == "text" {
		return diagnostic.FromFile(name.Name)
	}
	return subject.Text()
}

// explain turns an error of a value or of the disk into a diagnostic. Another error stays as it is.
func (f *Frame) explain(err error, name diagnostic.Text, at diagnostic.Place) error {
	if wrong, ok := errors.AsType[*value.Error](err); ok {
		return explainValue(wrong, name, at)
	}
	if _, ok := errors.AsType[*system.Error](err); ok {
		return f.ExplainPath(err, name, at)
	}
	return err
}

func explainValue(e *value.Error, name diagnostic.Text, at diagnostic.Place) error {
	switch e.ID {
	case diagnostic.EmptySearch:
		return diagnostic.Make(e.ID, at).WithMessage(diagnostic.Say("the text to find is empty")).
			WithCause(diagnostic.Say("every text contains an empty text"))
	case diagnostic.BadPattern:
		return diagnostic.Make(e.ID, at, diagnostic.FromFile(e.Detail)) // it has no value from outside
	case diagnostic.NotAValueOf:
		return diagnostic.Make(e.ID, at).WithMessage(diagnostic.Say("<name> is <value>", name, got(e, name.String(), check.Type{}))).
			WithCause(diagnostic.Say("<name> accepts <options>", name, diagnostic.FromFile(strings.Join(e.Options, ", "))))
	}
	return diagnostic.Make(e.ID, at, name)
}

// ExplainPath gives the diagnostic of an error of the disk. shown is the path without its secrets, so it does not use
// the one of the error.
func (f *Frame) ExplainPath(err error, shown diagnostic.Text, at diagnostic.Place) diagnostic.Problem {
	e, ok := errors.AsType[*system.Error](err)
	if !ok {
		return diagnostic.Make(diagnostic.SystemRefused, at, shown, diagnostic.Say("read"), diagnostic.Reason(err))
	}
	switch e.ID {
	case diagnostic.FileMissing, diagnostic.FolderMissing:
		d := diagnostic.Make(diagnostic.FileMissing, at, shown)
		if !f.here.IsRoot() && !filepath.IsAbs(strings.Trim(shown.String(), `"`)) {
			d = d.WithCause(diagnostic.Say("it starts from the folder <folder>", f.Shown(f.here)))
		}
		if near := f.Nearest(shown); near != "" {
			return d.Suggest(near)
		}
		return d
	case diagnostic.IsFolder:
		return diagnostic.Make(e.ID, at, shown).WithCause(diagnostic.Say("file reads one file"))
	case diagnostic.IsFile:
		return diagnostic.Make(e.ID, at, shown).WithCause(diagnostic.Say("folder needs a folder"))
	case diagnostic.EmptyPath:
		return diagnostic.Make(e.ID, at).WithCause(diagnostic.Say("a value in the path is empty"))
	case diagnostic.TooBig:
		return diagnostic.Make(e.ID, at).WithMessage(diagnostic.Say("<path> is too big", shown)).
			WithCause(diagnostic.Say("file reads up to 16 MB, and stdin file gives any size to a program"))
	case diagnostic.SystemRefused:
		if e.Folder != "" {
			shown = f.joinPath(shown, diagnostic.Outside(e.Folder))
		}
		return diagnostic.Make(e.ID, at, shown, diagnostic.FromFile(e.Verb), diagnostic.Reason(e.Err))
	}
	return diagnostic.Make(e.ID, at, shown)
}

// Nearest gives the file or the folder with the closest name, or nothing.
func (f *Frame) Nearest(shown diagnostic.Text) string { return f.nearest(shown, false) }

// NearestFolder is Nearest for a place that takes only a folder.
func (f *Frame) NearestFolder(shown diagnostic.Text) string { return f.nearest(shown, true) }

func (f *Frame) nearest(shown diagnostic.Text, onlyFolders bool) string {
	start, err := f.Start()
	if err != nil {
		return ""
	}
	siblings, err := system.List(start, path.Dir(shown.String()))
	if err != nil {
		return ""
	}
	if onlyFolders {
		siblings = slices.DeleteFunc(siblings, func(name string) bool {
			isFile, err := system.FileExists(system.Resolve(start, name))
			return err != nil || isFile
		})
	}
	return diagnostic.Nearest(shown.String(), siblings)
}

// joinPath puts two paths that a message shows together, without each "." and each "/" too many. It keeps each "..",
// because after a link the shorter path is of another place: "link/.." is the folder around the target of the link.
func (f *Frame) joinPath(folder, name diagnostic.Text) diagnostic.Text {
	whole := diagnostic.Say("<folder>/<name>", folder, name)
	return f.world.Shortened(whole, cleanPath(folder, whole))
}

func cleanPath(folder, path diagnostic.Text) diagnostic.Text {
	var parts []diagnostic.Text
	whole := path.Split('/')
	isAbsolute := folder.Raw() != "" && whole[0].Raw() == ""
	for _, part := range whole {
		if part.Raw() != "" && part.Raw() != "." {
			parts = append(parts, part)
		}
	}
	joined := diagnostic.Join(parts, "/")
	if isAbsolute {
		return diagnostic.Say("/<path>", joined)
	}
	if len(parts) == 0 {
		return diagnostic.Say(".")
	}
	return joined
}

// NotAValueOf is the error of a value that a param does not take. written is the param as the call writes it, and
// accepted says what the param takes there.
func NotAValueOf(err error, at diagnostic.Place, p check.Variable, written, accepted string) diagnostic.Problem {
	d := diagnostic.Make(diagnostic.NotAValueOf, at, got(err, p.Name, p.Type), diagnostic.FromFile(written), diagnostic.FromFile(p.Name),
		diagnostic.FromFile(accepted))
	return d.WithSuggestion(nearestOption(err, p.Type))
}

// wrongVariable has no place for a value that comes from the environment.
func wrongVariable(err error, at diagnostic.Place, name string, t check.Type) error {
	d := diagnostic.Make(diagnostic.EnvValue, at, got(err, name, t), diagnostic.FromFile(name), diagnostic.FromFile(AcceptedOutside(t)))
	return d.WithSuggestion(nearestOption(err, t))
}

// nearestOption gives nothing for a secret, because a near option tells what the value looks like.
func nearestOption(err error, t check.Type) diagnostic.Text {
	wrong, ok := errors.AsType[*value.Error](err)
	if !ok || t.Secret {
		return diagnostic.Text{}
	}
	return diagnostic.FromFile(diagnostic.Nearest(wrong.Got.String(), t.Options))
}

func got(err error, name string, t check.Type) diagnostic.Text {
	wrong, ok := errors.AsType[*value.Error](err)
	if !ok {
		return diagnostic.Say("this")
	}
	if t.Secret {
		return value.Mark(name)
	}
	return wrong.Got.Quoted()
}

// AcceptedOutside is Accepted for the terminal and the environment, where a yes or no has more forms than in the file.
func AcceptedOutside(t check.Type) string {
	if t.Kind == syntax.YesNoType {
		return Accepted(t) + ", true, false, 1, 0"
	}
	return Accepted(t)
}

// Accepted says what a type takes, as in "env accepts staging, production".
func Accepted(t check.Type) string {
	if t.Kind == syntax.TextType && t.Secret {
		return "a secret"
	}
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
