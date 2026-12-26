package syntax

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
	//exhaustive:enforce
	switch step.(type) {
	case *Skip:
		return EndOfItem
	case *Return:
		return EndOfFunction
	case *Fail, *Wait:
		return EndOfTask
	case *Assign, *EnvDecl, *EnvSet, *EnvPath, *Run, *In, *Check, *Spawn, *If, *For, *OnExit, *Print, *Confirm, *Action, *TemporaryFolder:
	}
	return NoEnding
}

// Changed gives the name that gets a new value from the step itself, or nil.
func Changed(step Step) *Name {
	//exhaustive:enforce
	switch s := step.(type) {
	case *Assign:
		return &s.Name
	case *EnvSet:
		return &s.Name
	case *For:
		return &s.Name
	case *Action:
		if name, ok := s.Subject.(*Name); ok && changesSubject(s) {
			return name
		}
	case *EnvDecl, *EnvPath, *Run, *In, *Check, *Spawn, *Wait, *If, *OnExit, *Print, *Confirm, *Fail, *Skip, *Return, *TemporaryFolder:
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
