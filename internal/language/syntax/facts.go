package syntax

import "github.com/is-equal/dale/internal/diagnostic"

// Ending is what a step always ends, so that no step below it runs.
type Ending int

const (
	NoEnding Ending = iota
	EndOfItem
	EndOfFunction
	EndOfTask
)

// Ends looks only at the step itself, and not at its blocks.
func Ends(step Step) Ending {
	switch step.(type) {
	case *Skip:
		return EndOfItem
	case *Return:
		return EndOfFunction
	case *Fail, *Wait:
		return EndOfTask
	case *Assign, *EnvDecl, *EnvSet, *EnvPath, *Run, *In, *Check, *Spawn, *If, *For, *OnExit, *Print, *Confirm, *Needs, *Action, *TemporaryFolder:
	}
	return NoEnding
}

// Changed gives the name that gets a new value from the step itself, or nil.
func Changed(step Step) *Name {
	switch s := step.(type) {
	case *Assign:
		return &s.Name
	case *EnvSet:
		return &s.Name
	case *EnvDecl:
		return &s.Name
	case *For:
		return &s.Name
	case *Action:
		if name, ok := s.Subject.(*Name); ok && changesSubject(s) {
			return name
		}
	case *EnvPath, *Run, *In, *Check, *Spawn, *Wait, *If, *OnExit, *Print, *Confirm, *Needs, *Fail, *Skip, *Return, *TemporaryFolder:
	}
	return nil
}

// changesSubject tells whether an action changes a value of the task, as list NAME add does.
func changesSubject(a *Action) bool {
	switch a.Form {
	case ListAdd:
		return true
	case JSONSet, JSONAdd, JSONRemove:
		return !a.FromFile
	}
	return false
}

// GoesOn tells whether a question, or a value with one, takes more than one line, so that its first line does not say it.
func GoesOn(piece interface{ Place() diagnostic.Place }) bool {
	first := piece.Place().Line
	var parts []interface{ Place() diagnostic.Place }
	// No other piece can take several lines without quotes or a \.
	//exhaustive:ignore
	switch p := piece.(type) {
	case *Logic:
		for _, part := range p.Parts {
			parts = append(parts, part)
		}
	case *Not:
		parts = append(parts, p.Question)
	case *Comparison:
		parts = append(parts, p.Left, p.Right)
	case *List:
		for _, item := range p.Items {
			parts = append(parts, item)
		}
	case *Conditional:
		parts = append(parts, p.Then, p.Question, p.Else)
	}
	for _, part := range parts {
		if part.Place().Line != first || GoesOn(part) {
			return true
		}
	}
	return false
}
