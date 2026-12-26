package check

import (
	"errors"
	"strings"

	"github.com/is-equal/dale/internal/diagnostic"
	"github.com/is-equal/dale/internal/language/jsondoc"
	"github.com/is-equal/dale/internal/language/syntax"
)

func (b *body) jsonAction(a *syntax.Action, st state, want Type) Type {
	if syntax.Changes(a.Form) {
		b.changeJSON(a, st)
		return unknownType
	}
	source := b.jsonSource(a, st)
	path, ok := b.jsonPath(a.Path, st)
	if a.Form == syntax.JSONKeys {
		b.reportBrackets(a, path, "keys")
		return listOf(textType).hiddenLike(source)
	}
	if a.Where != nil {
		b.where(a.Where, st)
		if ok && path.Lists() != 1 {
			b.report(diagnostic.New(diagnostic.WhereList, b.wordIn(a.Path.At, "where"), path.String()))
		}
	}
	typ := textType
	typ.List = path.Lists() > 0
	if !want.unknown() && (want.List || !typ.List) {
		typ = want
		typ.CanBeNil = false
	}
	return b.withDefault(a.Default, typ.hiddenLike(source), st)
}

func (b *body) jsonSource(a *syntax.Action, st state) Type {
	if a.FromFile {
		b.path(a.Subject, st, "json file")
		return jsonType
	}
	source := b.value(a.Subject, st, jsonType)
	b.expectJSON(a.Subject, source)
	return source
}

// expectJSON accepts a text too, such as what a program wrote.
func (b *body) expectJSON(e syntax.Expr, typ Type) {
	b.expect(e, typ, "the action needs a json", syntax.JSONType, syntax.TextType)
}

// withDefault checks the value after default, which takes the place of a value that is not there. Without a default,
// e is nil.
func (b *body) withDefault(e syntax.Expr, typ Type, st state) Type {
	if e == nil {
		return typ
	}
	got := b.valueOrNil(e, st, typ)
	joined, same := unify(typ, got)
	if !same {
		b.reportTwoTypes("the value", typ, e, got, "the value after default has the same type")
		return typ
	}
	if got.unknown() {
		typ.CanBeNil = got.CanBeNil
		return typ
	}
	return joined
}

func (b *body) changeJSON(a *syntax.Action, st state) {
	var name *syntax.Name
	var h holding
	changes := false
	if a.FromFile {
		b.path(a.Subject, st, "json file")
	} else {
		name, h, changes = b.changing(a.Subject, st)
	}
	if changes {
		b.expectJSON(a.Subject, h.value.typ)
	}
	path, _ := b.jsonPath(a.Path, st)
	b.reportBrackets(a, path, strings.TrimPrefix(string(a.Form), "json "))
	if a.Where != nil {
		b.where(a.Where, st)
	}
	secret := a.Argument != nil && b.valueOrNil(a.Argument, st, unknownType).Secret
	if !changes {
		return
	}
	if secret {
		b.hide(h.value)
	}
	h.known = false
	b.put(st, name.Name, h)
}

func (b *body) reportBrackets(a *syntax.Action, path jsondoc.Path, verb string) {
	if path.Lists() > 0 {
		b.report(diagnostic.New(diagnostic.NoBrackets, a.Path.At, verb))
	}
}

func (b *body) jsonPath(text *syntax.Text, st state) (path jsondoc.Path, ok bool) {
	if text == nil {
		return jsondoc.Path{}, false
	}
	b.value(text, st, textType)
	var parts []jsondoc.Part
	for i, part := range text.Parts {
		if part.Name == nil {
			parts = append(parts, jsondoc.Part{Text: part.Text})
			continue
		}
		if !isPosition(text.Parts, i) {
			parts = append(parts, jsondoc.Part{Text: "x", Value: true})
			continue
		}
		if got := b.project.types[part.Name]; !got.unknown() && got.Kind != syntax.NumberType {
			b.report(diagnostic.New(diagnostic.WrongType, part.Name.At, part.Name.Name, got.String(), "[ ] takes a position, which is a number"))
		}
		parts = append(parts, jsondoc.Part{Text: "0", Value: true})
	}
	path, err := jsondoc.ParsePath(parts...)
	failure, bad := errors.AsType[*jsondoc.Error](err)
	if !bad {
		return path, true
	}
	d := diagnostic.New(diagnostic.BadPath, text.At, failure.Reason)
	if failure.Suggest != "" {
		d = diagnostic.New(diagnostic.PathDot, text.At, failure.Suggest)
	}
	b.report(d)
	return path, false
}

// isPosition tells whether the piece is the whole of the [ ] of a path.
func isPosition(parts []syntax.Part, i int) bool {
	return i > 0 && i < len(parts)-1 &&
		strings.HasSuffix(parts[i-1].Text, "[") && strings.HasPrefix(parts[i+1].Text, "]")
}

// where checks a question about each item of a list of a json. A text on the left is the path of a field.
func (b *body) where(q syntax.Question, st state) {
	b.project.known[q] = false
	//exhaustive:enforce
	switch q := q.(type) {
	case *syntax.Logic:
		for _, part := range q.Parts {
			b.where(part, st)
		}
	case *syntax.Not:
		b.where(q.Question, st)
	case *syntax.Asked:
		b.field(q.Value, st)
	case *syntax.Comparison:
		b.field(q.Left, st)
		b.expect(q.Right, b.valueOrNil(q.Right, st, unknownType), "where compares one value")
	}
}

func (b *body) field(e syntax.Expr, st state) {
	if path, ok := e.(*syntax.Text); ok {
		b.jsonPath(path, st)
		return
	}
	b.value(e, st, unknownType)
}
