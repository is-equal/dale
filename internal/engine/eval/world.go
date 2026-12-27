// Package eval gives the values of the expressions of a file. It reads the disk, the clock and the
// environment, but it starts no program and changes no file. plan and run share it.
package eval

import (
	"errors"
	"maps"
	"runtime"
	"time"

	"github.com/is-equal/dale/internal/diagnostic"
	"github.com/is-equal/dale/internal/language/check"
	"github.com/is-equal/dale/internal/language/syntax"
	"github.com/is-equal/dale/internal/language/value"
	"github.com/is-equal/dale/internal/system"
)

// World is what all the tasks of a call share. Another package can make one only with NewWorld, so nobody forgets hide.
// The pointer is the reason: without it, Go accepts the fields of shared in World{Root: …}.
type World struct{ *shared }

type shared struct {
	Project *check.Project
	Root    string
	System  system.Info
	Now     func() time.Time
	hide    func(secrets ...string)
	// searches has a place for each search with a pattern that runs apart.
	searches chan struct{}
}

// NewWorld takes in hide what makes the screen write *** in the place of each secret.
func NewWorld(project *check.Project, root string, info system.Info, now func() time.Time, hide func(secrets ...string)) *World {
	return &World{&shared{project, root, info, now, hide, make(chan struct{}, runtime.GOMAXPROCS(0))}}
}

// TellSecrets gives the screen the secrets that the environment already has. Call it before any text about the tasks
// appears, because an error can come before a frame has the value, and another variable can have the same text.
func (w *World) TellSecrets(env system.Env, variables []check.Variable) {
	for _, variable := range variables {
		if text, _ := env.Lookup(variable.Name); variable.Type.Secret && text != "" {
			w.hide(text)
		}
	}
}

// kept is a value that the screen already knows how to hide. Only keep and with make one.
type kept struct{ value.Value }

// with adds an item to a list. The screen knows the two, so it does not look at the whole list again.
func (list kept) with(item kept) kept { return kept{value.Add(list.Value, item.Value)} }

// keep is the only way into the names of a frame.
func (f *Frame) keep(v value.Value) kept {
	if secrets := v.Secrets(); len(secrets) > 0 {
		f.world.hide(secrets...)
	}
	return kept{v}
}

// Frame has the names that one task or function sees, and the environment of its programs.
type Frame struct {
	Env system.Env

	world  *World
	top    map[string]kept
	vars   map[string]kept // the declared variables of the environment
	locals map[string]kept
	// secret has the names that a line declares as a secret, so that a new value is one too.
	secret map[string]bool
	// unknown has the variables that a line changed to a value that the plan cannot know. Env still has their old text.
	unknown map[string]bool
	args    kept
	output  *kept
}

// MissingError says that a name has no value yet, as in a plan, where no program ran.
type MissingError struct{ Name string }

func (e *MissingError) Error() string { return e.Name + " has no value yet" }

func IsMissing(err error) bool {
	_, missing := errors.AsType[*MissingError](err)
	return missing
}

// Top runs the steps of the top of the files. A variable that is not in required can be missing or
// wrong, and then only the names that depend on it have no value.
func (w *World) Top(env system.Env, required map[string]bool) (*Frame, error) {
	f := &Frame{
		Env: env, world: w,
		top: map[string]kept{}, vars: map[string]kept{}, locals: map[string]kept{}, secret: map[string]bool{}, unknown: map[string]bool{},
	}
	f.SetArgs(value.NewList())
	for _, step := range w.Project.Top {
		err := f.topStep(step)
		declared, isDeclaration := step.(*syntax.EnvDecl)
		optional := isDeclaration && !required[declared.Name.Name]
		if err != nil && !optional && !IsMissing(err) {
			return nil, err
		}
	}
	return f, nil
}

func (f *Frame) topStep(step syntax.Step) error {
	// The parser refuses every other step at the top.
	//exhaustive:ignore
	switch s := step.(type) {
	case *syntax.EnvDecl:
		return f.Declare(s)
	case *syntax.EnvSet:
		v, err := f.Expr(s.Value, NeverOver)
		if err != nil {
			return err
		}
		return f.SetEnv(s, v)
	case *syntax.Assign:
		v, err := f.Expr(s.Value, NeverOver)
		if err != nil {
			return err
		}
		if v, err = f.converted(s, v); err != nil {
			return err
		}
		f.top[s.Name.Name] = f.keep(v)
	}
	return nil
}

// Enter gives the frame of a task or of a function: new names, and its own copy of the environment.
func (f *Frame) Enter(args []value.Value) *Frame {
	secret := maps.Clone(f.secret)
	for name := range f.locals {
		delete(secret, name)
	}
	return &Frame{
		Env: f.Env.Clone(), world: f.world, top: f.top, secret: secret, unknown: maps.Clone(f.unknown),
		vars: maps.Clone(f.vars), locals: map[string]kept{}, args: f.keep(value.NewList(args...)),
	}
}

// Clone gives a copy whose changes do not reach the first one.
func (f *Frame) Clone() *Frame {
	copied := *f
	copied.Env, copied.vars, copied.locals = f.Env.Clone(), maps.Clone(f.vars), maps.Clone(f.locals)
	copied.secret, copied.unknown = maps.Clone(f.secret), maps.Clone(f.unknown)
	return &copied
}

// Bind gives each param the given value, or its default.
func (f *Frame) Bind(params []check.Variable, given map[string]value.Value) error {
	for _, p := range params {
		f.secret[p.Name] = p.Type.Secret
		if v, ok := given[p.Name]; ok {
			f.Set(p.Name, v)
			continue
		}
		if p.Default == nil {
			continue
		}
		v, err := f.Expr(p.Default, NeverOver) // a written value or a name
		if err != nil {
			return err
		}
		if v, err = ReadGiven(p.Name, p.Type, v); err != nil {
			return f.explain(err, diagnostic.FromFile(p.Name), p.Default.Place())
		}
		f.Set(p.Name, v)
	}
	return nil
}

// Declare gives a declared variable the value of the environment, or its default. An empty variable
// counts as missing, because a pipeline gives an empty text for a secret that nobody created.
func (f *Frame) Declare(d *syntax.EnvDecl) error {
	name := d.Name.Name
	typ := f.world.Project.MeaningOf(&d.Name).Type
	f.secret[name] = typ.Secret
	if f.unknown[name] {
		return &MissingError{name}
	}
	if text, _ := f.Env.Lookup(name); text != "" {
		v, err := value.ReadEnv(name, TypeOf(typ), value.NewText(text))
		if err != nil {
			return wrongVariable(err, diagnostic.Place{}, name, typ)
		}
		f.vars[name] = f.keep(concealed(v, name, typ))
		return nil
	}
	if d.Default == nil {
		return &MissingError{name}
	}
	v, err := f.Expr(d.Default, NeverOver) // a written value or a name
	if err != nil {
		return err
	}
	read, err := value.ReadEnv(name, TypeOf(typ), v)
	if err != nil {
		return f.explain(err, diagnostic.FromFile(name), d.Default.Place())
	}
	f.vars[name] = f.keep(concealed(read, name, typ))
	// The programs get the text as it is, as they get a variable that already exists.
	if v.Reveal() == "" {
		f.Env.Unset(name)
		return nil
	}
	f.Env.Set(name, v.Reveal())
	return nil
}

// CheckVariable refuses a value of the environment that is not of the declared type.
func CheckVariable(env system.Env, variable check.Variable) error {
	text, _ := env.Lookup(variable.Name)
	if text == "" {
		return nil
	}
	if _, err := value.ReadEnv(variable.Name, TypeOf(variable.Type), value.NewText(text)); err != nil {
		return wrongVariable(err, diagnostic.Place{}, variable.Name, variable.Type)
	}
	return nil
}

// SetEnv changes a variable for the next programs of the frame. The file sees the value in the declared type, and the
// programs get the text as it is, as with a default.
func (f *Frame) SetEnv(line *syntax.EnvSet, v value.Value) error {
	return f.setVariable(&line.Name, line.Value, v)
}

func (f *Frame) setVariable(variable *syntax.Name, from syntax.Expr, v value.Value) error {
	name, typ, read := variable.Name, f.world.Project.MeaningOf(variable).Type, v
	if v.Reveal() != "" { // an empty text empties the variable for the programs, whatever its type is
		var err error
		if read, err = value.ReadEnv(name, TypeOf(typ), v); err != nil {
			return wrongVariable(err, from.Place(), name, typ)
		}
	}
	f.vars[name] = f.keep(f.marked(variable, from, read))
	f.Env.Set(name, v.Reveal())
	delete(f.unknown, name)
	return nil
}

// IsSecret tells whether dale hides all that this name gets, also from a program.
func (f *Frame) IsSecret(name *syntax.Name) bool {
	return f.secret[name.Name] || f.world.Project.MeaningOf(name).Type.Secret
}

// marked hides the new value of a name that is a secret. A value that comes from a secret has its own
// mark, but the output of a program and the content of a pipe have none.
func (f *Frame) marked(name *syntax.Name, from syntax.Expr, v value.Value) value.Value {
	if f.secret[name.Name] || check.ComesFromOutside(from) && f.IsSecret(name) && !v.HasSecret() {
		return v.Conceal(name.Name)
	}
	return v
}

// Assign keeps the value of a line "name = value", in the type that the line writes.
func (f *Frame) Assign(line *syntax.Assign, v value.Value) error {
	v, err := f.converted(line, v)
	if err != nil {
		return err
	}
	if f.world.Project.MeaningOf(&line.Name).Role == check.EnvValue {
		return f.setVariable(&line.Name, line.Value, v)
	}
	f.Set(line.Name.Name, v)
	return nil
}

func (f *Frame) converted(line *syntax.Assign, v value.Value) (value.Value, error) {
	if line.Type == nil {
		return f.marked(&line.Name, line.Value, v), nil
	}
	name, typ := line.Name.Name, f.world.Project.MeaningOf(&line.Name).Type
	f.secret[name] = typ.Secret
	read, err := Convert(name, typ, v)
	if err != nil {
		return value.Value{}, f.explain(err, diagnostic.FromFile(name), line.Value.Place())
	}
	return read, nil
}

// Set gives a value to a name of the task or of the function.
func (f *Frame) Set(name string, v value.Value) { f.locals[name] = f.keep(v) }

// Local gives the value of a param or of another name of the task, and nil if it has none.
func (f *Frame) Local(name string) value.Value { return f.locals[name].Value }

// Forget takes the value of a name out, because the plan cannot know it. A function that declares the same variable then
// has no value for it either.
func (f *Frame) Forget(name *syntax.Name) {
	if f.world.Project.MeaningOf(name).Role == check.EnvValue {
		f.unknown[name.Name] = true
	}
	delete(f.locals, name.Name)
	delete(f.vars, name.Name)
}

// SetArgs gives the list of @args. The zero Value says that the plan cannot know it.
func (f *Frame) SetArgs(args value.Value) { f.args = f.keep(args) }

// WithOutput gives the frame a value for @output until restore. A command that gave no output has an empty one, because
// @output is a text and never nil.
func (f *Frame) WithOutput(v value.Value) (restore func()) {
	if v.Kind() == value.Nil {
		v = value.NewText("")
	}
	before, output := f.output, f.keep(v)
	f.output = &output
	return func() { f.output = before }
}

// Secrets gives each secret text that the frame knows.
func (f *Frame) Secrets() []string {
	var found []string
	for _, names := range []map[string]kept{f.top, f.vars, f.locals} {
		for _, v := range names {
			found = append(found, v.Secrets()...)
		}
	}
	return found
}

var kinds = map[syntax.Kind]value.Kind{
	syntax.TextType:    value.Text,
	syntax.NumberType:  value.Number,
	syntax.VersionType: value.Version,
	syntax.YesNoType:   value.YesNo,
	syntax.ChoiceType:  value.Option,
}

// TypeOf gives the type in the form that the package value reads.
func TypeOf(t check.Type) value.Type {
	if t.List {
		return value.Type{Kind: value.List, Items: kinds[t.Kind], Options: t.Options}
	}
	return value.Type{Kind: kinds[t.Kind], Options: t.Options}
}

// Convert reads a value in a type, and hides it under the name if the type is secret.
func Convert(name string, t check.Type, from value.Value) (value.Value, error) {
	v, err := value.Read(name, TypeOf(t), from)
	if err != nil {
		return v, err
	}
	return concealed(v, name, t), nil
}

// ReadGiven is Convert for what the command line, a call or a default gives to a param. A yes or no then also accepts
// true, false, 1 and 0.
func ReadGiven(name string, t check.Type, from value.Value) (value.Value, error) {
	v, err := value.ReadEnv(name, TypeOf(t), from)
	if err != nil {
		return v, err
	}
	return concealed(v, name, t), nil
}

func concealed(v value.Value, name string, t check.Type) value.Value {
	if !t.Secret {
		return v
	}
	return v.Conceal(name)
}
