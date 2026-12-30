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
		b.report(diagnostic.New(diagnostic.NoType, literal.At, name).WithCause(diagnostic.Say("a type comes before =, like <name>: version = <value>", diagnostic.Outside(name), diagnostic.Outside(literal.Raw))))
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
		now.output = &output{s.Name, b.secretLine(name, s.Value)}
	}
	lines := b.linesForSecret(s.Name, s.Value, st, false)
	if !exists {
		b.warnSecretName(s.Name, typ, lines)
		role := LocalValue
		if b.scope == "" {
			role = TopValue
		}
		empty := isEmptyList(s.Value) && s.Type == nil
		b.beganEmpty[name] = b.beganEmpty[name] || empty
		onlyYesNo := empty && !b.facts[fact{getsOther, b.scope, name}]
		b.create(st, &named{name: name, role: role, typ: typ, at: s.Name.At, onlyYesNo: onlyYesNo, hasSecretType: s.Type != nil && want.Secret, first: s.Value}, now)
		b.mean(&s.Name, role, st.value(name).typ, now.known)
		b.runFails(s, s.Value, holding{}, st)
		return
	}
	if b.canAssign(s, old.value, st) {
		b.store(name, typ, s.Value, st, now)
		b.runFails(s, s.Value, old, st)
		if old.value.scope != "" { // a variable of the top has its warning there
			b.warnSecretName(s.Name, st.value(name).typ, lines)
		}
	}
	b.mean(&s.Name, old.value.role, st.value(name).typ, now.known)
}

// runFails checks the on error of name = run …, if it has one. The name has its new type already, so that each value of the
// block must be of that type. before is what the name held above the line, or the zero holding.
func (b *body) runFails(step syntax.Step, value syntax.Expr, before holding, st state) {
	capture, ok := value.(*syntax.Capture)
	if !ok || capture.OnError == nil {
		return
	}
	name, command := syntax.Changed(step).Name, capture.Written()
	works, _ := st.get(name)
	inside := st.copy()
	if before.value == nil {
		before = works
		before.missing = name + " gets a value here only if " + command + " works"
	}
	before.value = works.value
	inside.set(name, before)
	failed := b.onError(capture.OnError, inside, command, step)
	if !failed.ends && !GivesValue(capture.OnError.Steps, name) {
		if len(capture.OnError.Steps) > 0 { // an empty one already has its error
			b.report(diagnostic.New(diagnostic.MaybeNoValue, b.wordIn(capture.OnError.At, "on error"), name).
				WithCause(diagnostic.Concat(diagnostic.Say("if "), diagnostic.Outside(command), diagnostic.Say(" fails, this on error can end without a new value for "), diagnostic.Outside(name))).
				WithNext(diagnostic.FromFile("give " + name + " a value in each way through it, or end with " + waysOut())))
		}
		h, _ := failed.state.get(name)
		h.missing = ""
		failed.state.set(name, h)
	}
	after, _ := st.merge(false, path{state: st.copy(), when: "if " + command + " works"}, failed)
	h, _ := after.get(name)
	h.output = works.output // the name still has the output if the command works, see warnLateSecret
	after.set(name, h)
}

// waysOut gives the steps of this version that end a block, as in "fail or return".
func waysOut() string {
	words := syntax.WordsNow([]string{"fail", "return", "skip"})
	last := len(words) - 1
	return strings.Join(words[:last], ", ") + " or " + words[last]
}

// GivesValue tells whether each way through the steps gives the name a value, or leaves the block.
func GivesValue(steps []syntax.Step, name string) bool {
	return slices.ContainsFunc(steps, func(step syntax.Step) bool {
		if syntax.Ends(step) != syntax.NoEnding {
			return true
		}
		all := func(blocks ...*syntax.Block) bool {
			return !slices.ContainsFunc(blocks, func(block *syntax.Block) bool { return block == nil || !GivesValue(block.Steps, name) })
		}
		// Any other step gives no value to a name, or may not run.
		//exhaustive:ignore
		switch s := step.(type) {
		case *syntax.Assign, *syntax.EnvSet:
			return syntax.Changed(s).Name == name
		case *syntax.EnvDecl:
			text, isText := constantText(s.Default)
			return s.Name.Name == name && s.Default != nil && (!isText || text != "") // an empty one creates no variable
		case *syntax.In:
			return all(&s.Body)
		case *syntax.If:
			return s.Else != nil && all(syntax.Blocks(s)...)
		case *syntax.Run:
			return all(s.Then) && (s.OnError == nil || all(s.OnError))
		}
		return false
	})
}

// convert gives the type of "name: type = value", and reports a value that dale can never read in the type.
func (b *body) convert(s *syntax.Assign, got, want Type) Type {
	result := want.hiddenLike(got)
	result.CanBeNil = got.CanBeNil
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

// cannotRead is the error of a written text that is not of the type. raw is the text as the file has it.
func cannotRead(at diagnostic.Place, name, raw, text string, want Type) diagnostic.Problem {
	switch want.Kind {
	case syntax.NumberType:
		return diagnostic.New(diagnostic.NotNumber, at, name, raw)
	case syntax.VersionType:
		return diagnostic.New(diagnostic.NotVersion, at, name, raw)
	}
	d := diagnostic.New(diagnostic.NotAValueOf, at).
		WithMessage(diagnostic.Say("<value> is not a value of <name>", diagnostic.FromFile(raw), diagnostic.FromFile(name)))
	return d.WithCause(diagnostic.Outside(want.accepts(name))).Suggest(want.nearest(text))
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
		d := diagnostic.New(diagnostic.CannotChange, name.At, name.Name).WithCause(diagnostic.Outside(old.fixed))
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
	b.noteItems(name, e)
	joined, same := unify(v.typ, typ)
	if text, constant := constantText(e); constant && text != "" && v.typ.Kind == syntax.ChoiceType && !v.typ.List && !v.typ.reads(text) {
		b.reportNeverChoice(e.Place(), "this value", text, v.typ)
		joined = v.typ
	} else if !same || v.typ.Kind == syntax.ChoiceType && typ.Kind == syntax.TextType {
		b.report(diagnostic.New(diagnostic.TwoTypes, e.Place(), name, v.typ.String(), b.raw(e.Place()), typ.String()))
		joined = v.typ
	} else if v.role == EnvValue && v.typ.Kind == syntax.ChoiceType {
		// A variable keeps its declared options, and the run reads the value in them.
		if !typ.canBecome(v.typ) {
			d := diagnostic.New(diagnostic.TwoTypes, e.Place()).WithCause(diagnostic.Outside(v.typ.accepts(name)))
			b.report(d.WithMessage(diagnostic.Say("<name> is <type>, and <value> is <other>", diagnostic.FromFile(name),
				diagnostic.FromFile(v.typ.options()), diagnostic.FromFile(b.raw(e.Place())), diagnostic.FromFile(typ.options()))))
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
	old, exists := st.get(name)
	if name == "PATH" {
		b.reportPathEquals(s.Name.At)
		if !exists { // so that a line that reads it has no second error
			b.create(st, &named{name: name, role: EnvValue, typ: textType, at: s.Name.At}, holding{})
		}
		return
	}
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
			// Only a text on one line is short and whole here. A person would copy a run without its last words.
			d = d.Because("to change it in this task, write the same line without env")
			if raw := b.raw(s.Value.Place()); isWholeText(s.Value) && !strings.HasPrefix(raw, `"""`) {
				d = d.WithCause(diagnostic.Say("to change it in this task, write <name> = <value>", diagnostic.Outside(name), diagnostic.Outside(raw)))
			}
		}
		b.report(d)
		return
	}
	now := holding{known: b.known(s.Value)}
	lines := b.linesForSecret(s.Name, s.Value, st, true)
	if b.showsAfterFailure(s.Value) {
		now.output = &output{s.Name, lines}
	}
	if !exists {
		b.warnSecretName(s.Name, typ, lines)
		set := &named{name: name, role: EnvValue, typ: textType.hiddenLike(typ), at: s.Name.At, first: s.Value}
		if b.scope == "" {
			set.fixed = "the top of the file gives its value"
		}
		b.create(st, set, now)
		b.runFails(s, s.Value, holding{}, st)
	}
	if exists && (old.value.role != EnvValue || b.scope == "") {
		b.isFree(st, s.Name, "variable")
		return
	}
	if exists {
		b.store(name, old.value.typ.hiddenLike(typ), s.Value, st, now)
		b.runFails(s, s.Value, old, st)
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
		raw := declared.asWritten(b.raw(e.Place()))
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
		d = d.WithCause(diagnostic.Outside(syntax.Advice("env PATH prepend adds a folder to the others", syntax.FormEnvPathPrepend))).Suggest("")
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

func isWholeText(e syntax.Expr) bool {
	_, isText := e.(*syntax.Text)
	return isText
}
