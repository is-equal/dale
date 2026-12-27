// Package check finds what is wrong in the files of a project before anything runs: names, types, places,
// cycles and uses. It does not read the environment, the disk or the PATH.
package check

import (
	"slices"

	"github.com/is-equal/dale/internal/diagnostic"
	"github.com/is-equal/dale/internal/language/syntax"
)

// Project is what the check learned about the files. plan and run read it and calculate nothing of it again.
// It is complete only if the check gave no error.
type Project struct {
	// Top has the steps of the top of all files, in the order to run them: the included files come first.
	Top []syntax.Step
	// Tasks and Functions have the order of the text, with tasks.dale first.
	Tasks     []*Task
	Functions []*Function

	// taskNamed and functionNamed have the first one of each name.
	taskNamed     map[string]*Task
	functionNamed map[string]*Function

	types   map[syntax.Expr]Type
	names   map[*syntax.Name]Meaning
	known   map[Piece]bool
	calls   map[*syntax.Command]*Call
	outputs map[syntax.Step]OutputUse
	written func(diagnostic.Place) string
}

// Piece is an expression or a question of the tree.
type Piece interface{ Place() diagnostic.Place }

type Task struct {
	Decl   *syntax.Task
	Params []Variable
	// Env has the variables that must have a value when this task runs: the ones that it declares, the ones
	// that its functions declare, and the ones of the top that it, its functions and the lines env … = of the
	// top use. The ones of its needs are in the tasks of Needs.
	Env []Variable
	// Needs has the tasks of all lines needs, once each, in the order of the text.
	Needs []*Task
	// UsesArgs tells whether the words after -- have a use.
	UsesArgs bool
	// parts has the task, its functions and the lines of the top that they use.
	parts []lines
}

// Takes tells whether a needs can ask for the task with these arguments. The check gives the errors, see body.arguments.
func (t *Task) Takes(args []syntax.Argument) bool {
	given := map[string]bool{}
	for _, arg := range args {
		name := arg.Name.Name
		i := slices.IndexFunc(t.Params, func(p Variable) bool { return p.Name == name })
		if i < 0 || given[name] || !t.Params[i].Type.takes(arg.Value) {
			return false
		}
		given[name] = true
	}
	return !slices.ContainsFunc(t.Params, func(p Variable) bool { return p.Default == nil && !given[p.Name] })
}

type lines struct {
	file        string
	first, last int
}

// Uses tells whether a place is in the task, in one of its functions or in a line of the top that they use.
// The tasks of Needs answer for themselves.
func (t *Task) Uses(at diagnostic.Place) bool {
	return slices.ContainsFunc(t.parts, func(part lines) bool {
		return part.file == at.File && part.first <= at.Line && at.Line <= part.last
	})
}

type Function struct {
	Decl   *syntax.Function
	Params []Variable
	// Env has the variables that it declares.
	Env []Variable
	// Returns is nil if the function gives back no value.
	Returns *Type
	// UsesPipe tells whether a call can read @pipe.
	UsesPipe bool
	// startsInRoot tells whether it, or a function that it calls, starts a program without an in of its own.
	startsInRoot bool
}

// Variable is a declared param or a declared variable of the environment.
type Variable struct {
	Name string
	Type Type
	// Default is nil if there is none.
	Default syntax.Expr
	Place   diagnostic.Place
	// Reads has the variables of the top that the default of another one of the top reads, also through a value. They
	// need a value only if this variable has none.
	Reads []Variable
}

// HeaderLine is a param or a declared variable. The other one is nil.
type HeaderLine struct {
	Param *Variable
	Env   *syntax.EnvDecl
}

// Header gives the params and the variables of a task or of a function in the order of the text, because a default can
// read each name above it.
func Header(params []Variable, env []*syntax.EnvDecl) []HeaderLine {
	lines := make([]HeaderLine, 0, len(params)+len(env))
	for i := range params {
		for len(env) > 0 && env[0].At.Line < params[i].Place.Line {
			lines, env = append(lines, HeaderLine{Env: env[0]}), env[1:]
		}
		lines = append(lines, HeaderLine{Param: &params[i]})
	}
	for _, declared := range env {
		lines = append(lines, HeaderLine{Env: declared})
	}
	return lines
}

// Call is a command whose first word is a function.
type Call struct {
	Function *Function
	// Args has what comes after "name=" of each param that the call gives. A word is read in the type of the
	// param.
	Args map[string]syntax.Word
	// Rest has the words after --, which are the args of the function.
	Rest []syntax.Word
}

// Task gives nil if there is no task with this name.
func (p *Project) Task(name string) *Task { return p.taskNamed[name] }

// Function gives nil if there is no function with this name.
func (p *Project) Function(name string) *Function { return p.functionNamed[name] }

// LooksLikeATask tells whether a command has only the name of a task, so that a person can think that it runs the task. A
// name in quotes says that the program is right, and so does the task with the name of its own program.
func (p *Project) LooksLikeATask(command *syntax.Command, inTask string) bool {
	name := plainWord(command.Words[0])
	return len(command.Words) == 1 && name != inTask && p.Function(name) == nil && p.Task(name) != nil
}

// MeaningOf tells what a name stands for in its place. It works for the names of expressions, of texts, of
// patterns and of words.
func (p *Project) MeaningOf(name *syntax.Name) Meaning { return p.names[name] }

// IsSecret tells whether dale hides the value of an expression.
func (p *Project) IsSecret(e syntax.Expr) bool {
	if name, ok := e.(*syntax.Name); ok {
		return p.names[name].Type.Secret
	}
	return p.types[e].Secret
}

// IsOption tells whether a yes or a no is an option of a choice in its place, as in auto or yes or no.
func (p *Project) IsOption(e *syntax.YesNo) bool { return p.types[e].Kind == syntax.ChoiceType }

// Known tells whether an expression or a question has its value before the first program starts, so that the
// plan can calculate it. In a function, a param counts as known: the call says whether it really is.
func (p *Project) Known(piece Piece) bool { return p.known[piece] }

// Written gives the text of a piece as the file has it. A piece of several lines gives its first line.
func (p *Project) Written(piece Piece) string { return p.written(piece.Place()) }

// KnownWord is Known for a word of a command.
func (p *Project) KnownWord(word syntax.Word) bool {
	return (word.Spread == nil || p.Known(word.Spread)) && p.knownParts(word.Parts)
}

func (p *Project) knownParts(parts []syntax.Part) bool {
	return !slices.ContainsFunc(parts, func(part syntax.Part) bool { return part.Name != nil && !p.Known(part.Name) })
}

// CallOf gives nil if the command starts a program. The command is the field of a Run, a Capture or a Check.
func (p *Project) CallOf(command *syntax.Command) *Call { return p.calls[command] }

// OutputUse says what the block of a Run or of a Check does with its @output.
type OutputUse struct {
	// Kept tells whether a step uses it, so that dale must keep what the program writes.
	Kept bool
	// Handled tells whether the on error uses it for more than a question, so that the file decides what a person sees.
	Handled bool
	// Secret tells whether a name that is a secret gets it.
	Secret bool
}

func (p *Project) OutputUse(step syntax.Step) OutputUse { return p.outputs[step] }
