package plan

import (
	"slices"
	"strings"

	"github.com/is-equal/dale/internal/diagnostic"
	"github.com/is-equal/dale/internal/engine/eval"
	"github.com/is-equal/dale/internal/language/syntax"
	"github.com/is-equal/dale/internal/language/value"
	"github.com/is-equal/dale/internal/system"
)

// Until 0.1.1, only the programs of an in ran in its folder. A file, a folder, an inner in and a function started at the
// project folder. This file finds what a call reaches now in another place, and gives the path that works.

// looksFor has the kind that each action needs at its path.
var looksFor = map[syntax.Form]func(path string) (bool, error){
	syntax.FileExists:   system.FileExists,
	syntax.FileRead:     system.FileExists,
	syntax.FolderExists: system.FolderExists,
	syntax.FolderGlob:   system.FolderExists,
}

func (w *walker) askMoved(frame *eval.Frame, a *syntax.Action, now situation) {
	// No is a right answer of these, so only the check of the file doubts it.
	if asks := a.Form == syntax.FileExists || a.Form == syntax.FolderExists || a.Form == syntax.ProgramExists; asks && !w.onlyChecks {
		return
	}
	is, isPath := looksFor[a.Form]
	if !isPath && a.Form != syntax.ProgramExists || !w.world.Project.Known(a.Subject) {
		return
	}
	v, err := frame.Expr(a.Subject, eval.NeverOver)
	if err != nil {
		return
	}
	if isPath {
		w.warnMoved(frame, a.Subject, v, is, a.At, now)
		return
	}
	// The task says what to do without the program, so nothing else shows that dale looks in another folder now.
	start, err := frame.Start()
	if err != nil || !strings.Contains(v.Reveal(), "/") {
		return
	}
	if file, found := w.lookPath(frame.Env, start, v.Reveal()); !found {
		text, hasNoValue := asText(a.Subject)
		w.addMoved(frame, v, w.movedProgram(frame, programWord{text, hasNoValue, v.Reveal()}, w.world.Root, "", file), a.At, now)
	}
}

// warnMoved warns once for each line. An earlier program can still create the right path, and a side for another system is
// not about this computer, so these give no warning.
func (w *walker) warnMoved(frame *eval.Frame, written syntax.Expr, v value.Value, is func(string) (bool, error), at diagnostic.Place, now situation) {
	right, _ := w.movedPath(frame, written, v, is)
	w.addMoved(frame, v, right, at, now)
}

func (w *walker) addMoved(frame *eval.Frame, v value.Value, right diagnostic.Text, at diagnostic.Place, now situation) {
	if w.began || now.chance == neverRuns || right == (diagnostic.Text{}) || w.movedAt(at) != nil {
		return
	}
	w.moved = append(w.moved, diagnostic.Make(diagnostic.WarnMoved, at, v.Text(), frame.Shown(frame.Here()), right))
}

// movedAt gives the warning of a place, or nil.
func (w *walker) movedAt(at diagnostic.Place) *diagnostic.Problem {
	i := slices.IndexFunc(w.moved, func(d diagnostic.Problem) bool { return d.Place == at })
	if i < 0 {
		return nil
	}
	return &w.moved[i]
}

// folderMoved gives the folder that works in the place of an in that is not there, or an empty text.
func (w *walker) folderMoved(folder eval.Folder) diagnostic.Text {
	if d := w.movedAt(folder.At); d != nil {
		return diagnostic.FromFile(d.Suggestion)
	}
	return diagnostic.Text{}
}

// notSaid leaves out the warning of an in whose folder another problem of the check already names, with its suggestion.
func (w *walker) notSaid(uses []Use, files []FileUse) []diagnostic.Problem {
	return slices.DeleteFunc(slices.Clone(w.moved), func(d diagnostic.Problem) bool { return isSaid(d.Place, uses, files) })
}

func isSaid(in diagnostic.Place, uses []Use, files []FileUse) bool {
	return slices.ContainsFunc(uses, func(use Use) bool { return !use.Found && use.Need != Asked && use.File.in == in }) ||
		slices.ContainsFunc(files, func(file FileUse) bool { return file.Problem.Place == in })
}

// movedPath gives the path that works now, as a file writes it, for one that is only in the project folder.
func (w *walker) movedPath(frame *eval.Frame, written syntax.Expr, v value.Value, is func(string) (bool, error)) (right diagnostic.Text, moved bool) {
	here := frame.Here()
	path, err := frame.Path(v)
	if err != nil || here.IsRoot() || v.Reveal() == "" || !system.IsRelative(v.Reveal()) {
		return diagnostic.Text{}, false
	}
	// Without an answer of the system, there is no warning: the run gives the error.
	if isThere, err := system.Exists(path); err != nil || isThere {
		return diagnostic.Text{}, false
	}
	if isThere, err := system.FolderExists(here.Path); err != nil || !isThere {
		return diagnostic.Text{}, false
	}
	old := system.Resolve(w.world.Root, v.Reveal())
	if wasThere, err := is(old); err != nil || !wasThere {
		return diagnostic.Text{}, false
	}
	text, hasNoValue := asText(written)
	return diagnostic.FromFile(`"` + pathFrom(here, hasNoValue, text, old) + `"`), true
}

// asText gives a path as it goes inside quotes. The parser takes only a text or a name as a path.
func asText(path syntax.Expr) (inside string, hasNoValue bool) {
	//exhaustive:ignore
	switch path := path.(type) {
	case *syntax.Text:
		return strings.Trim(path.Raw, `"`), isFixed(path.Parts)
	case *syntax.Name:
		return "${" + path.Name + "}", false
	}
	return "", false
}

// programWord is the path of a program: how the file writes it, without quotes, and its value.
type programWord struct {
	written    string
	hasNoValue bool
	name       string
}

// movedCommand is for the program of a run. In 0.1.1, it started in the nearest in of its own function.
func (w *walker) movedCommand(frame *eval.Frame, written syntax.Word, v value.Value, path string) diagnostic.Text {
	here, before := frame.Here(), w.world.Root
	prefix, _ := asText(here.From)
	if prefix != "" {
		before, prefix = system.Resolve(before, here.Written.Reveal()), prefix+"/"
	}
	return w.movedProgram(frame, programWord{strings.Trim(written.Raw, `"`), isFixed(written.Parts), v.Reveal()}, before, prefix, path)
}

// movedProgram is movedPath for a program that is not at the path, and that dale 0.1.1 found from the folder before. prefix
// is this folder as the file writes it.
func (w *walker) movedProgram(frame *eval.Frame, word programWord, before, prefix, path string) diagnostic.Text {
	here := frame.Here()
	if here.IsRoot() || !system.IsRelative(word.name) {
		return diagnostic.Text{}
	}
	if isThere, err := system.Exists(path); err != nil || isThere {
		return diagnostic.Text{}
	}
	old, wasThere := w.lookPath(frame.Env, before, word.name)
	if !wasThere {
		return diagnostic.Text{}
	}
	right := pathFrom(here, word.hasNoValue, prefix+strings.TrimPrefix(word.written, "./"), old)
	if !strings.Contains(right, "/") {
		right = "./" + right
	}
	if strings.Contains(right, " ") {
		right = `"` + right + `"`
	}
	return diagnostic.FromFile(right)
}

// pathFrom writes a path of the project folder for the lines inside an in: from the folder of the in if the file writes
// all of them without a value, and else from @root.
func pathFrom(here eval.Folder, hasNoValue bool, written, path string) string {
	if near, ok := system.Between(here.Path, path); ok && hasNoValue && isFixedFolder(here) {
		return strings.NewReplacer(`\`, `\\`, `"`, `\"`, "$", `\$`).Replace(near)
	}
	return "${@root}/" + strings.TrimPrefix(written, "./")
}

// isFixedFolder is false for a function that inherits its folder, because another call can come from another folder.
func isFixedFolder(here eval.Folder) bool {
	if here.IsRoot() {
		return true
	}
	text, isText := here.From.(*syntax.Text)
	return isText && isFixed(text.Parts) && isFixedFolder(*here.Outer)
}

func isFixed(parts []syntax.Part) bool {
	return !slices.ContainsFunc(parts, func(part syntax.Part) bool { return part.Name != nil })
}
