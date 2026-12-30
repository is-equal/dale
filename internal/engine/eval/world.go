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
	// HasSecret tells whether the screen hides a part of a text. Without it, as in a test, no text has a secret.
	HasSecret func(text diagnostic.Text) bool
	// searches has a place for each search with a pattern that runs apart.
	searches chan struct{}
}

// NewWorld takes in hide what makes the screen write *** in the place of each secret.
func NewWorld(project *check.Project, root string, info system.Info, now func() time.Time, hide func(secrets ...string)) *World {
	return &World{&shared{Project: project, Root: root, System: info, Now: now, hide: hide, searches: make(chan struct{}, runtime.GOMAXPROCS(0))}}
}

// Shortened gives the short form of a path for a message, or the whole one if a secret is in it: the screen finds only a
// whole secret, and the short form can have a part of it.
func (w *World) Shortened(whole, short diagnostic.Text) diagnostic.Text {
	if w.hides(whole) {
		return whole
	}
	return short
}

func (w *World) hides(text diagnostic.Text) bool { return w.HasSecret != nil && w.HasSecret(text) }

// TellSecrets gives the screen the secrets that the environment already has. Call it before any text about the tasks
// appears, because an error can come before a frame has the value, and another variable can have the same text.
func (w *World) TellSecrets(env system.Env, variables []check.Variable) {
	for _, variable := range variables {
		if text, _ := env.Lookup(variable.Name); variable.Type.Secret && text != "" {
			w.hide(text)
		}
	}
}

// TellSecretsOfTheTop is for an error of the call, whose words can have a secret that no line of the task reads.
func (w *World) TellSecretsOfTheTop(env system.Env) {
	for _, step := range w.Project.Top {
		if line, ok := step.(*syntax.EnvDecl); ok {
			w.TellSecrets(env, []check.Variable{{Name: line.Name.Name, Type: w.Project.MeaningOf(&line.Name).Type}})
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
	// outside is the environment before the first line of the file, without what a line of this frame replaced by a value
	// that the plan cannot know.
	outside system.Env

	world  *World
	top    map[string]kept
	vars   map[string]kept // the declared variables of the environment
	locals map[string]kept
	// secretVars and secretLocals have the names that a line declares as a secret, so that a new value is one too. A function
	// gets only the variables.
	secretVars, secretLocals map[string]bool
	// unknown has the variables that a line changed to a value that the plan cannot know. Env still has their old text.
	unknown map[string]doubt
	args    kept
	output  *kept
	here    Folder
}

// doubt is what the plan knows about a variable whose value it cannot know.
type doubt int

const (
	none     doubt = iota
	given          // it has a value
	maybeNot       // no line surely gives it one, and the environment has none
	maybeOld       // as maybeNot, but the environment has one, which Env keeps
)

// MissingError says that a name has no value yet, as in a plan, where no program ran.
type MissingError struct {
	Name string
	// doubt says more if a line can give the name a value that only the run knows.
	doubt doubt
}

func (e *MissingError) Error() string { return e.Name + " has no value yet" }

func IsMissing(err error) bool {
	_, missing := errors.AsType[*MissingError](err)
	return missing
}

// IsGiven tells whether a line of the file may give the missing value, so that the environment does not need it.
func IsGiven(err error) bool {
	missing, ok := errors.AsType[*MissingError](err)
	return ok && missing.doubt != none
}

// IsMaybeNot is for the variable that IsGiven finds, if only the run knows whether a line gives it a value.
func IsMaybeNot(err error) bool {
	missing, ok := errors.AsType[*MissingError](err)
	return ok && missing.doubt == maybeNot
}

// Top runs the steps of the top of the files. A variable can be missing or wrong, and then only the names that depend on it
// have no value. wrong has the errors of the second kind.
func (w *World) Top(env system.Env) (f *Frame, wrong map[string]error, err error) {
	f = w.beforeTop(env)
	wrong, err = f.runTop()
	return f, wrong, err
}

// TopOfAnyCall is Top without what changes from one call to another: the values of the variables that the file declares, and
// with them each name that depends on one.
func (w *World) TopOfAnyCall(env system.Env) (*Frame, error) {
	f := w.beforeTop(env)
	for _, step := range w.Project.Top {
		if declared, ok := step.(*syntax.EnvDecl); ok {
			f.unknown[declared.Name.Name] = given
		}
	}
	_, err := f.runTop()
	return f, err
}

func (w *World) beforeTop(env system.Env) *Frame {
	f := &Frame{
		Env: env, outside: env.Clone(), world: w,
		top: map[string]kept{}, vars: map[string]kept{}, locals: map[string]kept{},
		secretVars: map[string]bool{}, secretLocals: map[string]bool{}, unknown: map[string]doubt{},
	}
	f.SetArgs(value.NewList())
	return f
}

func (f *Frame) runTop() (wrong map[string]error, err error) {
	wrong = map[string]error{}
	for _, step := range f.world.Project.Top {
		err := f.topStep(step)
		declared, isDeclaration := step.(*syntax.EnvDecl)
		switch {
		case err == nil || IsMissing(err):
		case isDeclaration:
			wrong[declared.Name.Name] = err
		default:
			return nil, err
		}
	}
	return wrong, nil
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

// Enter gives the frame of a task or of a function: new names, its own copy of the environment, and the folder of the call.
func (f *Frame) Enter(args []value.Value) *Frame {
	here := f.here
	here.From = nil
	return &Frame{
		here: here,
		Env:  f.Env.Clone(), outside: f.outside, world: f.world, top: f.top, unknown: maps.Clone(f.unknown),
		secretVars: maps.Clone(f.secretVars), secretLocals: map[string]bool{},
		vars: maps.Clone(f.vars), locals: map[string]kept{}, args: f.keep(value.NewList(args...)),
	}
}

// Clone gives a copy whose changes do not reach the first one.
func (f *Frame) Clone() *Frame {
	copied := *f
	copied.Env, copied.vars, copied.locals = f.Env.Clone(), maps.Clone(f.vars), maps.Clone(f.locals)
	copied.secretVars, copied.secretLocals, copied.unknown = maps.Clone(f.secretVars), maps.Clone(f.secretLocals), maps.Clone(f.unknown)
	return &copied
}

// Bind gives each param the given value, or its default.
func (f *Frame) Bind(params []check.Variable, given map[string]value.Value) error {
	for _, p := range params {
		f.secretLocals[p.Name] = p.Type.Secret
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
	typ.Secret = typ.Secret || f.world.Project.IsCalledSecret(&d.Name) // the secret of a called function wins
	f.secretVars[name] = typ.Secret
	if doubt := f.unknown[name]; doubt != none {
		if doubt == maybeOld {
			old, _ := f.Env.Lookup(name)
			if _, err := value.ReadEnv(name, TypeOf(typ), value.NewText(old)); err != nil {
				return &MissingError{Name: name, doubt: maybeNot}
			}
			return &MissingError{Name: name, doubt: given}
		}
		if d.Default != nil {
			doubt = given
			if text, isText := d.Default.(*syntax.Text); !isText || len(text.Parts) > 0 { // an empty one creates no variable
				f.unknown[name] = given // also for the functions that this one calls
			}
		}
		return &MissingError{Name: name, doubt: doubt}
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
		return &MissingError{Name: name}
	}
	v, err := f.Expr(d.Default, NeverOver) // a written value or a name
	if IsMissing(err) {
		return &MissingError{Name: name, doubt: given} // the other name has its own error, or only the run knows it
	}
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

// IsFromFile tells whether a line of the file gave a variable its text, and not the environment of dale.
func (f *Frame) IsFromFile(name string) bool {
	outside, _ := f.outside.Lookup(name)
	now, _ := f.Env.Lookup(name)
	return now != outside
}

// ReplacesOutside tells whether a line that gives this text to a variable takes the value from outside away from the
// programs. isKnown is false if only the run knows the text.
func (f *Frame) ReplacesOutside(name, text string, isKnown bool) bool {
	outside, _ := f.outside.Lookup(name)
	now, _ := f.Env.Lookup(name)
	return outside != "" && now == outside && (!isKnown || text != outside)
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

func (f *Frame) isDeclaredSecret(name string) bool { return f.secretVars[name] || f.secretLocals[name] }

// IsSecret tells whether dale hides all that this name gets, also from a program.
func (f *Frame) IsSecret(name *syntax.Name) bool {
	return f.isDeclaredSecret(name.Name) || f.world.Project.MeaningOf(name).Type.Secret || f.world.Project.IsCalledSecret(name)
}

// HidesAll tells whether dale hides each value that a line gives to the name, also a text of the file, because the task or a
// called function declares the name secret. A name that only gets a secret, as key in key = TOKEN, hides only the secret.
func (f *Frame) HidesAll(name *syntax.Name) bool {
	return f.isDeclaredSecret(name.Name) || f.world.Project.IsCalledSecret(name)
}

// marked hides the new value of a name that is a secret. A value that comes from a secret has its own
// mark, but the output of a program and the content of a pipe have none.
func (f *Frame) marked(name *syntax.Name, from syntax.Expr, v value.Value) value.Value {
	if f.isDeclaredSecret(name.Name) || f.world.Project.IsCalledSecret(name) || check.ComesFromOutside(from) && f.IsSecret(name) && !v.HasSecret() {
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
	f.secretLocals[name] = typ.Secret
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
		if text, _ := f.Env.Lookup(name.Name); f.unknown[name.Name] == none && text == "" {
			f.unknown[name.Name] = maybeNot
		} else if f.unknown[name.Name] == none {
			f.unknown[name.Name] = maybeOld
		}
	}
	delete(f.locals, name.Name)
	delete(f.vars, name.Name)
}

// Hide makes each new value of a name a secret, also before the line that declares the name gave it one.
func (f *Frame) Hide(name *syntax.Name) {
	if f.world.Project.MeaningOf(name).Role == check.EnvValue {
		f.secretVars[name.Name] = true
		return
	}
	f.secretLocals[name.Name] = true
}

// HideNext is for a plan. It hides each later value of the name that a line gives a value, if the run of the line can hide
// them: the line declares the name as a secret, or its on error ran.
func (f *Frame) HideNext(line syntax.Step) {
	name := syntax.Changed(line)
	if name == nil || !f.IsSecret(name) {
		return
	}
	assign, isAssign := line.(*syntax.Assign)
	_, isDeclaration := line.(*syntax.EnvDecl)
	_, isFor := line.(*syntax.For) // its block is no on error
	if isDeclaration || isAssign && assign.Type != nil || !isFor && len(syntax.Blocks(line)) > 0 {
		f.Hide(name)
	}
}

// ForgetChange is Forget for the name that a step gives a value, if it gives one.
func (f *Frame) ForgetChange(step syntax.Step) {
	name := syntax.Changed(step)
	if name == nil {
		return
	}
	f.HideNext(step)
	if line, ok := step.(*syntax.EnvDecl); ok {
		if text, _ := f.Env.Lookup(name.Name); text != "" || line.Default == nil {
			return // it changes nothing in the environment
		}
	}
	f.Forget(name)
}

// Give says that a variable that the plan cannot know surely has a value.
func (f *Frame) Give(name *syntax.Name) {
	if f.unknown[name.Name] != none {
		f.unknown[name.Name] = given
	}
}

// ForgetNew is ForgetChange for a line that surely runs, after which the programs do not have the value from outside any
// more.
func (f *Frame) ForgetNew(line syntax.Step) {
	f.ForgetChange(line)
	if name := syntax.Changed(line); f.unknown[name.Name] != none {
		f.Give(name)
		f.outside = f.outside.Clone() // another frame can have the same one
		f.outside.Unset(name.Name)
	}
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
