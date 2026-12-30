package plan

import (
	"path/filepath"

	"github.com/is-equal/dale/internal/diagnostic"
	"github.com/is-equal/dale/internal/engine/eval"
	"github.com/is-equal/dale/internal/language/syntax"
	"github.com/is-equal/dale/internal/system"
)

// asked is a question of a task about a path.
type asked struct {
	task, path string
	form       syntax.Form
}

type wrongKind struct {
	asked
	problem diagnostic.Problem
}

// kinds has the questions about a path that exists as the other kind.
type kinds struct {
	asked map[asked]bool
	wrong []wrongKind
}

// otherKind has, for each question, the other one and what is there if only the other one has a yes.
var otherKind = map[syntax.Form]struct {
	form          syntax.Form
	kind, instead diagnostic.Text
	is            func(path string) (bool, error)
}{
	syntax.FileExists:   {syntax.FolderExists, diagnostic.Say("folder"), diagnostic.Say("file"), system.FolderExists},
	syntax.FolderExists: {syntax.FileExists, diagnostic.Say("file"), diagnostic.Say("folder"), system.FileExists},
}

// askKind looks at the path of a file … exists or of a folder … exists. An earlier program can put another kind there, and
// a side for another system is not about this computer, so these give no warning.
func (w *walker) askKind(frame *eval.Frame, a *syntax.Action, now situation) {
	other, asks := otherKind[a.Form]
	if !asks || !w.onlyChecks || !w.world.Project.Known(a.Subject) {
		return
	}
	v, err := frame.Expr(a.Subject, eval.NeverOver)
	if err != nil {
		return
	}
	path, err := frame.Path(v)
	if err != nil {
		return
	}
	one := asked{w.task, filepath.Clean(path), a.Form}
	if w.kinds.asked == nil {
		w.kinds.asked = map[asked]bool{}
	}
	w.kinds.asked[one] = true
	if w.began || now.chance == neverRuns {
		return
	}
	if isOther, err := other.is(path); err != nil || !isOther { // the run gives the error of a path that dale cannot see
		return
	}
	right := diagnostic.FromFile(string(other.form[:len(other.form)-len("exists")]) + w.world.Project.Written(a.Subject) + " exists")
	w.kinds.wrong = append(w.kinds.wrong, wrongKind{one, diagnostic.Make(diagnostic.WarnKind, a.At, v.Text(), other.kind,
		diagnostic.FromFile(string(a.Form)), other.instead, right)})
}

// warnings gives one for each line. A task that asks for both kinds of a path already knows the difference.
func (k kinds) warnings() []diagnostic.Problem {
	var warnings []diagnostic.Problem
	seen := map[diagnostic.Place]bool{}
	for _, one := range k.wrong {
		both := asked{one.task, one.path, otherKind[one.form].form}
		if k.asked[both] || seen[one.problem.Place] {
			continue
		}
		seen[one.problem.Place] = true
		warnings = append(warnings, one.problem)
	}
	return warnings
}
