package check

import (
	"fmt"
	"slices"
	"strings"

	"github.com/is-equal/dale/internal/diagnostic"
	"github.com/is-equal/dale/internal/language/syntax"
)

// assign checks "name = value".
func (b *body) assign(s *syntax.Assign, st state) {
	name := s.Name.Name
	old, exists := st.get(name)
	want := unknownType
	if exists {
		want = old.value.typ
	}
	if s.Type != nil {
		want = b.written(*s.Type)
	}
	b.takesPipe = s.Value
	typ := b.value(s.Value, st, want)
	if s.Type != nil {
		typ = b.convert(s, typ, want)
	}
	if literal, ok := s.Value.(*syntax.Version); ok && want.Kind != syntax.VersionType {
		b.report(diagnostic.New(diagnostic.NoType, literal.At, name).Because("a type comes before =, like " + name + ": version = " + literal.Raw))
	}
	if name == "PATH" {
		b.reportPathEquals(s.Name.At)
	}
	now := holding{constant: constantVersion(s.Value), known: b.known(s.Value)}
	if typ.CanBeNil {
		now.nilBecause, now.known = nilReason(s.Value), false
	}
	if typ.CanBeNil && now.nilBecause == "" {
		now.nilBecause = fmt.Sprintf("line %d can give it nil", s.At.Line)
	}
	typ.CanBeNil = false
	if typ.Kind == syntax.TextType && b.showsAfterFailure(s.Value) {
		now.output = s
	}
	lines := b.linesForSecret(s.Name, s.Value, st, false)
	if !exists {
		b.warnSecretName(s.Name, typ, lines)
		role := LocalValue
		if b.scope == "" {
			role = TopValue
		}
		b.create(st, &named{name: name, role: role, typ: typ, at: s.Name.At}, now)
		b.mean(&s.Name, role, st.value(name).typ, now.known)
		return
	}
	if b.canAssign(s, old.value, st) {
		b.store(name, typ, s.Value, st, now)
		if old.value.scope != "" { // a variable of the top has its warning there
			b.warnSecretName(s.Name, st.value(name).typ, lines)
		}
	}
	b.mean(&s.Name, old.value.role, st.value(name).typ, now.known)
}

// convert gives the type of "name: type = value", and reports a value that dale can never read in the type.
func (b *body) convert(s *syntax.Assign, got, want Type) Type {
	result := want.hiddenLike(got)
	result.CanBeNil = got.CanBeNil
	if want.Secret && isWritten(s.Value) {
		d := diagnostic.New(diagnostic.BadDefault, s.Value.Place())
		d.Message = "a secret has no written value"
		b.report(d)
		return result
	}
	if got.unknown() || want.unknown() {
		return result
	}
	at := s.Value.Place()
	if got.List != want.List {
		cause := s.Name.Name + " takes one value"
		if want.List {
			cause = "a " + want.String() + " is read from a list, such as the one of text … lines"
		}
		b.reportWrong(s.Value, got, cause)
		return result
	}
	text, constant := constantText(s.Value)
	if constant && !want.reads(text) {
		b.report(cannotRead(at, s.Name.Name, b.raw(at), text, want))
		return result
	}
	if _, same := unify(want, got); !same && got.Kind != syntax.TextType && want.Kind != syntax.TextType {
		b.reportTwoTypes(s.Name.Name, want, s.Value, got, "a type before = reads a text")
	}
	return result
}

// isWritten tells whether the file has the value itself, and it is not empty. One item of a list or one
// side of an if is enough.
func isWritten(e syntax.Expr) bool {
	// constantText below knows the texts. A yes or no tells no secret, and every other value has its content elsewhere.
	//exhaustive:ignore
	switch e := e.(type) {
	case *syntax.List:
		return slices.ContainsFunc(e.Items, isWritten)
	case *syntax.Conditional:
		return isWritten(e.Then) || isWritten(e.Else)
	case *syntax.Number, *syntax.Version:
		return true
	}
	text, constant := constantText(e)
	return constant && text != ""
}

// cannotRead is the error of a written text that is not of the type. raw is the text as the file has it.
func cannotRead(at diagnostic.Place, name, raw, text string, want Type) diagnostic.Problem {
	switch want.Kind {
	case syntax.NumberType:
		return diagnostic.New(diagnostic.NotNumber, at, name, raw)
	case syntax.VersionType:
		return diagnostic.New(diagnostic.NotVersion, at, name, raw)
	}
	d := diagnostic.New(diagnostic.NotAValueOf, at)
	d.Message = raw + " is not a value of " + name
	return d.Because(want.accepts(name)).Suggest(want.nearest(text))
}

func (b *body) canAssign(s *syntax.Assign, old *named, st state) bool {
	if b.scope == "" {
		return b.isFree(st, s.Name, "value")
	}
	return b.canChange(&s.Name, old, st)
}

func (b *body) canChange(name *syntax.Name, old *named, st state) bool {
	if old.role == TopValue {
		b.report(diagnostic.New(diagnostic.AtTop, name.At, name.Name))
		return false
	}
	if old.fixed != "" {
		free := "new_" + name.Name
		for b.isTaken(free, st) {
			free = "new_" + free
		}
		d := diagnostic.New(diagnostic.CannotChange, name.At, name.Name).Because(old.fixed)
		switch {
		case old.role == ParamValue:
			d = d.WithNext(diagnostic.FromFile("write " + free + " = " + name.Name + " before the other steps, and change " + free))
		case old.fixed == nameOfFor:
			d = d.WithNext(diagnostic.FromFile("give the new value another name, such as " + free))
		}
		b.report(d)
		return false
	}
	if old.scope == "" {
		b.changesTop[name.Name] = true
	}
	return true
}

// store gives a value to a name that already has a type.
func (b *body) store(name string, typ Type, e syntax.Expr, st state, now holding) {
	v := st.value(name)
	joined, same := unify(v.typ, typ)
	if !same || v.typ.Kind == syntax.ChoiceType && typ.Kind == syntax.TextType {
		b.report(diagnostic.New(diagnostic.TwoTypes, e.Place(), name, v.typ.String(), b.raw(e.Place()), typ.String()))
		joined = v.typ
	} else if v.role == EnvValue && v.typ.Kind == syntax.ChoiceType {
		// A variable keeps its declared options, and the run reads the value in them.
		if !typ.canBecome(v.typ) {
			d := diagnostic.New(diagnostic.TwoTypes, e.Place()).Because(v.typ.accepts(name))
			d.Message = name + " is " + v.typ.options() + ", and " + b.raw(e.Place()) + " is " + typ.options()
			b.report(d)
		}
		joined = v.typ
	}
	if !joined.unknown() {
		v.typ = joined
	}
	if typ.Secret {
		b.hide(v)
	}
	now.value, now.own = v, true
	b.put(st, name, now)
}

// put keeps what a name holds after a change.
func (b *body) put(st state, name string, h holding) {
	if h.nilBecause != "" {
		b.facts[fact{canBeNil, b.scope, name}] = true
	}
	b.changes++
	h.change = b.changes
	st.set(name, h)
}

func (b *body) envSet(s *syntax.EnvSet, st state) {
	name := s.Name.Name
	if name == "PATH" {
		b.reportPathEquals(s.Name.At)
		return
	}
	old, exists := st.get(name)
	declared := textType
	if exists && old.value.role == EnvValue && old.value.scope == b.scope {
		declared = old.value.typ
	}
	typ := b.value(s.Value, st, declared.unlessNamed(s.Value, st))
	if typ.List {
		b.reportEnvList(s.Value.Place())
	} else {
		b.checkVariable(name, s.Value, declared)
	}
	if typ.CanBeNil {
		b.report(diagnostic.New(diagnostic.NilValue, s.Value.Place(), name).Because("a program has no nil"))
	}
	if exists && old.value.scope == "" && b.scope != "" {
		d := diagnostic.New(diagnostic.AtTop, through(s.At, s.Name.At), name)
		if old.value.role == EnvValue && old.value.fixed == "" {
			d = d.Because("to change it in this task, write " + name + " = " + b.raw(s.Value.Place()))
		}
		b.report(d)
		return
	}
	now := holding{known: b.known(s.Value)}
	lines := b.linesForSecret(s.Name, s.Value, st, true)
	if !exists {
		b.warnSecretName(s.Name, typ, lines)
		set := &named{name: name, role: EnvValue, typ: textType.hiddenLike(typ), at: s.Name.At}
		if b.scope == "" {
			set.fixed = "the top of the file gives its value"
		}
		b.create(st, set, now)
	}
	if exists && (old.value.role != EnvValue || b.scope == "") {
		b.isFree(st, s.Name, "variable")
		return
	}
	if exists {
		b.store(name, old.value.typ.hiddenLike(typ), s.Value, st, now)
		b.warnSecretName(s.Name, st.value(name).typ, lines)
	}
	b.mean(&s.Name, EnvValue, st.value(name).typ, now.known)
}

// unlessNamed gives the type of a variable as the one of the place of its new value, so that an option goes without
// quotes. If the file has a value with the name of an option, the name is that value, and the place has no type.
func (t Type) unlessNamed(e syntax.Expr, st state) Type {
	if value, ok := e.(*syntax.Conditional); ok {
		return t.unlessNamed(value.Then, st).unlessNamed(value.Else, st)
	}
	if name, ok := e.(*syntax.Name); ok {
		if _, exists := st.get(name.Name); exists {
			return unknownType
		}
	}
	return t
}

// checkVariable refuses a new value that no run can read in the declared type of a variable. A value that can be right
// waits for its line. The caller already looked at the type of the value.
func (b *body) checkVariable(name string, e syntax.Expr, declared Type) {
	if value, ok := e.(*syntax.Conditional); ok {
		b.checkVariable(name, value.Then, declared)
		b.checkVariable(name, value.Else, declared)
		return
	}
	fits := b.project.types[e].canBecome(declared)
	if text, constant := constantText(e); constant {
		fits = text == "" || declared.readsVariable(text) // an empty text empties the variable for the programs
	}
	if !fits {
		raw := b.raw(e.Place())
		b.report(wrongDefault(e.Place(), raw, name, &named{role: EnvValue, typ: declared}))
	}
}

// ComesFromOutside tells whether a program or the pipe gives the value, so the file does not show what it is.
func ComesFromOutside(e syntax.Expr) bool {
	_, isOutput := e.(*syntax.Capture)
	return isOutput || IsPipe(e)
}

func (b *body) reportEnvList(at diagnostic.Place) {
	b.report(diagnostic.New(diagnostic.EnvList, at, syntax.Advice("read a text and use text … split", syntax.TextSplit)))
}

func (b *body) reportPathEquals(name diagnostic.Place) {
	d := diagnostic.New(diagnostic.PathEquals, b.wordIn(name, "="))
	if !syntax.Arrived(syntax.FormEnvPathPrepend) {
		d = d.Because(syntax.Advice("env PATH prepend adds a folder to the others", syntax.FormEnvPathPrepend)).Suggest("")
	}
	b.report(d)
}

func (b *body) envPath(s *syntax.EnvPath, st state) {
	b.path(s.Folder, st, "env PATH")
	folder, constant := constantText(s.Folder)
	// The second character can be the : of C:/tools.
	if constant && (strings.Contains(folder, ";") || strings.LastIndex(folder, ":") > 1) {
		b.report(diagnostic.New(diagnostic.PathSeparator, s.Folder.Place()))
	}
}
