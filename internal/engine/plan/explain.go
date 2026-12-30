package plan

import (
	"github.com/is-equal/dale/internal/engine/eval"
	"github.com/is-equal/dale/internal/language/check"
	"github.com/is-equal/dale/internal/language/syntax"
)

// The plan leaves out a line that gives a value that it knows, because the value is already in the lines that use it. Below
// a block that may not run, the plan does not know the value any more, so a later line shows the name. Then the line in
// the block appears, to explain the name (docs/language.md, section 4.2). Only the end of the walk tells whether a later
// line shows the name, so the plan follows the task a second time only then.

// spot is a name of the task or of one function.
type spot struct {
	body syntax.Step // the first step of the task or of the function
	name string
}

// explaining is what the first walk learns for the second one.
type explaining struct {
	// named has each name that a line shows without its value, and left each one whose line the walk left out.
	named, left map[spot]bool
	// show is nil in the first walk. In the second one, it has the names whose line in a block that may not run appears.
	show map[spot]bool
}

func newExplaining(show map[spot]bool) *explaining {
	return &explaining{named: map[spot]bool{}, left: map[spot]bool{}, show: show}
}

// needed gives the names whose line the second walk shows, or nothing if the first walk was enough.
func (e *explaining) needed() map[spot]bool {
	var show map[spot]bool
	for at := range e.left {
		if !e.named[at] {
			continue
		}
		if show == nil {
			show = map[spot]bool{}
		}
		show[at] = true
	}
	return show
}

func (f *follower) spot(name string) spot {
	if len(f.body) == 0 {
		return spot{name: name}
	}
	return spot{body: f.body[0], name: name}
}

// explains tells whether the line of a block that may not run, which gives the name a value that the plan knows, appears.
func (f *follower) explains(name *syntax.Name) bool {
	at := f.spot(name.Name)
	if f.explain.show != nil {
		return f.explain.show[at]
	}
	f.explain.left[at] = true
	return false
}

// givesSecret tells whether a line of the task or of the function gives the value of the name to a secret. Then the line that
// gives the name its value hides the value, because it can be the secret. It sees the name itself and the name in a ${ }.
func (f *follower) givesSecret(frame *eval.Frame, name *syntax.Name) bool {
	at := f.spot("")
	names, isKnown := f.toSecrets[at.body]
	if !isKnown {
		names = map[string]bool{}
		f.namesToSecrets(frame, f.body, names)
		f.toSecrets[at.body] = names
	}
	return names[name.Name]
}

// namesToSecrets adds the names that the steps give to a secret, also in their blocks and in an on exit.
func (f *follower) namesToSecrets(frame *eval.Frame, steps []syntax.Step, names map[string]bool) {
	project := f.world.Project
	isSecret := func(name *syntax.Name) bool { return project.IsSecret(name) || frame.IsSecret(name) }
	for _, step := range steps {
		// The other steps give no value to a name.
		//exhaustive:ignore
		switch s := step.(type) {
		case *syntax.Assign:
			if isSecret(&s.Name) {
				addNamesOf(s.Value, names)
			}
		case *syntax.EnvSet:
			if isSecret(&s.Name) {
				addNamesOf(s.Value, names)
			}
		case *syntax.Action:
			if s.Form == syntax.ListAdd && project.IsSecret(s.Subject) {
				addNamesOf(s.Argument, names)
			}
		}
		for _, command := range check.CommandsOf(step) {
			call := project.CallOf(command)
			if call == nil {
				continue
			}
			for _, param := range call.Function.Params {
				if word, isGiven := call.Args[param.Name]; isGiven && param.Type.Secret {
					addNamesOfParts(word.Parts, names)
				}
			}
		}
		for _, block := range syntax.Blocks(step) {
			f.namesToSecrets(frame, block.Steps, names)
		}
	}
}

// names gives named each name that a piece written as the file has it shows.
func (s *shower) names(piece check.Piece) {
	if s.named == nil {
		return
	}
	found := map[string]bool{}
	addNamesOfPiece(piece, found)
	for name := range found {
		s.named(name)
	}
}

func addNamesOfPiece(piece check.Piece, names map[string]bool) {
	// Every other piece is a value.
	//exhaustive:ignore
	switch piece := piece.(type) {
	case *syntax.Logic:
		for _, part := range piece.Parts {
			addNamesOfPiece(part, names)
		}
	case *syntax.Not:
		addNamesOfPiece(piece.Question, names)
	case *syntax.Asked:
		addNamesOf(piece.Value, names)
	case *syntax.Comparison:
		addNamesOf(piece.Left, names)
		addNamesOf(piece.Right, names)
	case syntax.Expr:
		addNamesOf(piece, names)
	}
}

// addNamesOf adds the names that a value reads.
func addNamesOf(e syntax.Expr, names map[string]bool) {
	// The other values read no name.
	//exhaustive:ignore
	switch e := e.(type) {
	case *syntax.Name:
		if e != nil {
			names[e.Name] = true
		}
	case *syntax.Text:
		addNamesOfParts(e.Parts, names)
	case *syntax.List:
		for _, item := range e.Items {
			addNamesOf(item, names)
		}
	case *syntax.Conditional:
		addNamesOf(e.Then, names)
		addNamesOf(e.Else, names)
	case *syntax.Math:
		addNamesOf(e.Left, names)
		addNamesOf(e.Right, names)
	case *syntax.Action:
		addNamesOf(e.Subject, names)
		addNamesOf(e.Argument, names)
		addNamesOf(e.With, names)
		addNamesOf(e.Default, names)
	}
}

func addNamesOfParts(parts []syntax.Part, names map[string]bool) {
	for _, part := range parts {
		if part.Name != nil {
			names[part.Name.Name] = true
		}
	}
}
