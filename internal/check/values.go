package check

import (
	"fmt"
	"slices"
	"strings"

	"github.com/is-equal/dale/internal/diag"
	"github.com/is-equal/dale/internal/lang"
	"github.com/is-equal/dale/internal/syntax"
)

// value checks an expression and gives its type. want is the type of the place, or unknownType: it says how to
// read a number, the option of a choice and a json.
func (b *body) value(e syntax.Expr, st state, want Type) Type {
	switch e := e.(type) {
	case *syntax.Text:
		typ, known := b.parts(e.Parts, st)
		return b.record(e, typ, known)
	case *syntax.Number:
		if want.Kind == syntax.VersionType && !want.List {
			return b.record(e, versionType, true)
		}
		return b.record(e, numberType, true)
	case *syntax.Version, *syntax.Wildcard:
		return b.record(e, versionType, true)
	case *syntax.YesNo:
		return b.record(e, yesNoType, true)
	case *syntax.Nil:
		b.report(diag.New(diag.NilValue, e.At, "this value"))
		return b.record(e, unknownType, false)
	case *syntax.Name:
		return b.name(e, st, want)
	case *syntax.List:
		return b.list(e, st, want)
	case *syntax.Capture:
		return b.record(e, b.capture(e, st), false)
	case *syntax.Math:
		cause := e.Op + " takes two numbers"
		typ := b.number(e.Left, st, cause).hiddenLike(b.number(e.Right, st, cause))
		return b.record(e, typ, b.known(e.Left) && b.known(e.Right))
	case *syntax.Conditional:
		return b.conditional(e, st, want)
	case *syntax.TemporaryFolder:
		return b.record(e, textType, false)
	case *syntax.NewJSON:
		typ, known := b.fields(e, st)
		return b.record(e, typ, known)
	case *syntax.Action:
		return b.action(e, st, want)
	}
	return b.record(e, unknownType, false)
}

func (b *body) record(e syntax.Expr, typ Type, known bool) Type {
	b.project.types[e] = typ
	b.project.known[e] = known
	return typ
}

func (b *body) known(e syntax.Expr) bool { return b.project.known[e] }

func (b *body) reportWrong(e syntax.Expr, typ Type, cause string) {
	name := typ.String()
	if typ.List {
		name = "list"
	}
	b.report(diag.New(diag.WrongType, e.Place(), b.raw(e.Place()), name, cause))
}

// parts gives the type of the pieces of a text or of a pattern.
func (b *body) parts(parts []syntax.Part, st state) (typ Type, known bool) {
	typ, known = textType, true
	for _, part := range parts {
		if part.Name == nil {
			continue
		}
		got := b.read(part.Name, st, reading{})
		if got.List {
			b.report(diag.New(diag.ListAsOne, part.Name.At, part.Name.Name).
				Because("a text has one value. Join the items first, with list " + part.Name.Name + " join").Suggest(""))
		}
		typ = typ.hiddenLike(got)
		known = known && b.known(part.Name)
	}
	return typ, known
}

func (b *body) name(e *syntax.Name, st state, want Type) Type {
	if want.Kind != syntax.ChoiceType || want.List || want.Options == nil {
		return b.read(e, st, reading{bare: true})
	}
	if slices.Contains(want.Options, e.Name) {
		want.Secret, want.CanBeNil = false, false
		return b.mean(e, Option, want, true)
	}
	_, exists := st[e.Name]
	_, ready := lang.ReadyValue(e.Name)
	if exists || ready {
		return b.read(e, st, reading{bare: true})
	}
	b.reportNeverChoice(e.At, "this value", e.Name, want)
	return b.mean(e, UnknownRole, unknownType, false)
}

// archNames gives the name of dale for the ones that uname and other tools use.
var archNames = map[string]string{"x86_64": "amd64", "x64": "amd64", "aarch64": "arm64", "i386": "x86", "i686": "x86"}

func (b *body) reportNeverChoice(at diag.Place, name, option string, typ Type) {
	d := diag.New(diag.NeverChoice, at, name, option, typ.options(), diag.Nearest(option, typ.Options))
	if right := archNames[option]; right != "" && name == "@system_arch" {
		d = d.Because("dale calls it " + right).Suggest(right)
	}
	b.report(d)
}

func (b *body) list(e *syntax.List, st state, want Type) Type {
	wantItem := unknownType
	if want.List {
		wantItem = itemOf(want)
	}
	item, known := unknownType, true
	for i, piece := range e.Items {
		got := b.value(piece, st, wantItem)
		known = known && b.known(piece)
		if got.List {
			b.reportWrong(piece, got, "each item of a list is one value")
			continue
		}
		joined, same := unify(item, got)
		if !same {
			first := e.Items[0].Place()
			b.report(diag.New(diag.TwoTypes, piece.Place(), b.raw(first), item.String(), b.raw(piece.Place()), got.String()).
				Because("all items of a list have the same type"))
			continue
		}
		if i == 0 {
			joined = got
		}
		item = joined
	}
	return b.record(e, listOf(item), known)
}

func (b *body) number(e syntax.Expr, st state, cause string) Type {
	typ := b.value(e, st, numberType)
	if typ.unknown() {
		return numberType
	}
	if typ.List {
		cause += ", and a list grows with list … add"
	}
	if typ.List || typ.Kind != syntax.NumberType {
		b.reportWrong(e, typ, cause)
	}
	return numberType.hiddenLike(typ)
}

func (b *body) conditional(e *syntax.Conditional, st state, want Type) Type {
	yes, no := b.ask(e.Question, st)
	then := b.value(e.Then, yes, want)
	otherwise := b.value(e.Else, no, want)
	typ, same := unify(then, otherwise)
	if !same {
		b.report(diag.New(diag.TwoTypes, e.Else.Place(), b.raw(e.Then.Place()), then.String(), b.raw(e.Else.Place()), otherwise.String()).
			Because("both sides of else have the same type"))
		typ = then
	}
	return b.record(e, typ, b.project.known[e.Question] && b.known(e.Then) && b.known(e.Else))
}

func (b *body) capture(e *syntax.Capture, st state) Type {
	call := b.command(&e.Command, st)
	if call == nil {
		return textType
	}
	if b.inCycle[call.Function] {
		return unknownType
	}
	if call.Function.Returns == nil {
		b.report(diag.New(diag.NoReturn, e.Words[0].At, call.Function.Decl.Name.Name))
		return unknownType
	}
	return *call.Function.Returns
}

func (b *body) fields(e *syntax.NewJSON, st state) (typ Type, known bool) {
	typ, known = jsonType, true
	add := func(got Type, isKnown bool) {
		typ = typ.hiddenLike(got)
		known = known && isKnown
	}
	for i := range e.Fields {
		field := &e.Fields[i]
		add(b.parts(field.Key.Parts, st))
		if field.Object != nil {
			add(b.fields(field.Object, st))
			continue
		}
		add(b.valueOrNil(field.Value, st, unknownType), b.known(field.Value))
	}
	return typ, known
}

// valueOrNil is value for a place that takes nil.
func (b *body) valueOrNil(e syntax.Expr, st state, want Type) Type {
	if _, ok := e.(*syntax.Nil); ok {
		typ := unknownType
		typ.CanBeNil = true
		return b.record(e, typ, true)
	}
	return b.value(e, st, want)
}

// path checks the path of a file or of a folder. action names the word that takes it.
func (b *body) path(e syntax.Expr, st state, action string) Type {
	typ := b.value(e, st, textType)
	if typ.unknown() {
		return typ
	}
	if typ.List || !isWords(typ.Kind) {
		b.reportWrong(e, typ, action+" takes one path")
		return typ
	}
	if constant, ok := constantText(e); ok && constant == "" {
		d := diag.New(diag.EmptyPath, e.Place())
		if !strings.HasSuffix(action, "delete") {
			d = d.Because(action + " needs a path")
		}
		b.report(d)
	}
	if text, ok := e.(*syntax.Text); ok && len(text.Parts) > 0 {
		if rest, found := afterTilde(text.Parts[0].Text, strings.Trim(text.Raw, `"`)); found {
			b.report(homeAdvice(diag.New(diag.Tilde, e.Place(), rest), rest))
		}
	}
	return typ
}

// homeAdvice gives what works in this version, because @home comes in a later one.
func homeAdvice(d diag.Diagnostic, rest string) diag.Diagnostic {
	if since, _ := lang.ReadyValue("@home"); since <= lang.Current {
		return d
	}
	return d.Because("write env HOME: text at the start of the task, and then ${HOME}/" + rest).Suggest("")
}

// afterTilde gives what follows ~/ in a path. start is its first fixed piece, and raw is the whole path.
func afterTilde(start, raw string) (rest string, found bool) {
	if start != "~" && !strings.HasPrefix(start, "~/") {
		return "", false
	}
	return strings.TrimPrefix(strings.TrimPrefix(raw, "~"), "/"), true
}

// nilReason says why an expression can be nil. It is empty if its form never gives nil.
func nilReason(e syntax.Expr) string {
	action, ok := e.(*syntax.Action)
	if !ok {
		return ""
	}
	if action.Form == lang.VersionPart && action.Part == "prerelease" {
		return "a final version has no pre-release"
	}
	if _, ok := action.Else.(*syntax.Nil); ok {
		return fmt.Sprintf("line %d has else nil", action.Else.Place().Line)
	}
	return ""
}

// constantVersion gives the text of a value that the file writes and that can be a version.
func constantVersion(e syntax.Expr) string {
	switch e := e.(type) {
	case *syntax.Version:
		return e.Raw
	case *syntax.Number:
		return e.Raw
	}
	text, _ := constantText(e)
	return text
}

// secretWords has the words that make a name look like a secret.
var secretWords = []string{"TOKEN", "SECRET", "PASSWORD", "KEY"}

// warnSecret tells whether a declared text has the name of a secret. line is the start of its line.
func (b *body) warnSecret(name syntax.Name, typ Type, line string) bool {
	word := secretWord(name.Name, typ)
	if word == "" {
		return false
	}
	b.report(diag.New(diag.WarnSecret, name.At, name.Name, word, line+name.Name))
	return true
}

// secretWord gives the word that makes the name of a text look like a secret, or nothing.
func secretWord(name string, typ Type) string {
	if typ.Kind != syntax.TextType || typ.List || typ.Secret {
		return ""
	}
	words := strings.Split(strings.ToUpper(name), "_")
	for _, word := range secretWords {
		if slices.Contains(words, word) {
			return word
		}
	}
	return ""
}
