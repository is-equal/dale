package check

import (
	"errors"
	"strings"

	"github.com/is-equal/dale/internal/diag"
	"github.com/is-equal/dale/internal/jsondoc"
	"github.com/is-equal/dale/internal/lang"
	"github.com/is-equal/dale/internal/syntax"
	"github.com/is-equal/dale/internal/version"
)

func (b *body) jsonAction(a *syntax.Action, st state, want Type) Type {
	if lang.Changes(a.Form) {
		b.changeJSON(a, st)
		return unknownType
	}
	source := b.jsonSource(a, st)
	path, ok := b.jsonPath(a.Path, st)
	if a.Form == lang.JSONKeys {
		b.reportBrackets(a, path, "keys")
		return listOf(textType).hiddenLike(source)
	}
	if a.Where != nil {
		b.where(a.Where, st)
		if ok && path.Lists() != 1 {
			b.report(diag.New(diag.WhereList, b.wordIn(a.Path.At, "where"), path.String()))
		}
	}
	typ := textType
	typ.List = path.Lists() > 0
	if !want.unknown() && (want.List || !typ.List) {
		typ = want
		typ.CanBeNil = false
	}
	typ = typ.hiddenLike(source)
	if a.Else != nil {
		typ = b.otherwise(a.Else, typ, st)
	}
	return typ
}

func (b *body) jsonSource(a *syntax.Action, st state) Type {
	if a.FromFile {
		b.path(a.Subject, st, "json file")
		return jsonType
	}
	source := b.value(a.Subject, st, jsonType)
	b.reportNotJSON(a.Subject, source)
	return source
}

// reportNotJSON accepts a text too, such as what a program wrote.
func (b *body) reportNotJSON(e syntax.Expr, typ Type) {
	isJSON := typ.Kind == syntax.JSONType || typ.Kind == syntax.TextType
	if !typ.unknown() && (typ.List || !isJSON) {
		b.reportWrong(e, typ, "the action needs a json")
	}
}

// otherwise checks the value after else, which takes the place of a value that is not there.
func (b *body) otherwise(e syntax.Expr, typ Type, st state) Type {
	got := b.valueOrNil(e, st, typ)
	joined, same := unify(typ, got)
	if !same {
		b.report(diag.New(diag.TwoTypes, e.Place(), "the value", typ.String(), b.raw(e.Place()), got.String()).
			Because("the value after else has the same type"))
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
		b.reportNotJSON(a.Subject, h.value.typ)
	}
	path, _ := b.jsonPath(a.Path, st)
	b.reportBrackets(a, path, strings.TrimPrefix(string(a.Form), "json "))
	if a.Where != nil {
		b.where(a.Where, st)
	}
	secret := false
	if a.Argument != nil {
		secret = b.valueOrNil(a.Argument, st, unknownType).Secret
	}
	if !changes {
		return
	}
	if secret {
		b.hide(h.value)
	}
	b.changed(name, h, false, st)
}

func (b *body) reportBrackets(a *syntax.Action, path jsondoc.Path, verb string) {
	if path.Lists() > 0 {
		b.report(diag.New(diag.NoBrackets, a.Path.At, verb))
	}
}

func (b *body) jsonPath(text *syntax.Text, st state) (path jsondoc.Path, ok bool) {
	if text == nil {
		return jsondoc.Path{}, false
	}
	typ, known := b.parts(text.Parts, st)
	b.record(text, typ, known)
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
			b.report(diag.New(diag.WrongType, part.Name.At, part.Name.Name, got.String(), "[ ] takes a position, which is a number"))
		}
		parts = append(parts, jsondoc.Part{Text: "0", Value: true})
	}
	path, err := jsondoc.ParsePath(parts...)
	if failure, bad := errors.AsType[*jsondoc.Error](err); bad {
		if failure.Suggest != "" {
			b.report(diag.New(diag.PathDot, text.At, failure.Suggest))
			return path, false
		}
		b.report(diag.New(diag.BadPath, text.At, failure.Reason))
		return path, false
	}
	return path, true
}

// isPosition tells whether the piece is the whole of the [ ] of a path.
func isPosition(parts []syntax.Part, i int) bool {
	return i > 0 && i < len(parts)-1 &&
		strings.HasSuffix(parts[i-1].Text, "[") && strings.HasPrefix(parts[i+1].Text, "]")
}

// where checks a question about each item of a list of a json. A text on the left is the path of a field.
func (b *body) where(q syntax.Question, st state) {
	b.project.known[q] = false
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
		right := b.valueOrNil(q.Right, st, unknownType)
		if right.List {
			b.reportWrong(q.Right, right, "where compares one value")
		}
	}
}

func (b *body) field(e syntax.Expr, st state) {
	if path, ok := e.(*syntax.Text); ok {
		b.jsonPath(path, st)
		return
	}
	b.value(e, st, unknownType)
}

func (b *body) latest(a *syntax.Action, st state) Type {
	list := b.value(a.Subject, st, listOf(versionType))
	if !list.unknown() && (!list.List || list.Kind != syntax.VersionType && list.Kind != syntax.UnknownType) {
		at := a.Subject.Place()
		b.report(diag.New(diag.WrongType, at, b.raw(at), list.String(), "latest needs a list of version"))
	}
	typ := versionType.hiddenLike(list)
	if a.Else != nil {
		typ = b.otherwise(a.Else, typ, st)
	}
	return typ
}

func (b *body) bump(a *syntax.Action, st state) {
	if a.With != nil {
		b.oneValue(a.With, st, "with")
	}
	if a.With != nil && a.Part == "release" {
		b.report(diag.New(diag.NotExpected, b.wordIn(a.With.Place(), "with"), "with", "release takes the pre-release out"))
	}
	name, ok := a.Subject.(*syntax.Name)
	if !ok {
		return
	}
	constant := st[name.Name].constant
	parsed, err := version.Parse(constant)
	if err != nil {
		return
	}
	_, err = parsed.Bump(version.Patch)
	if failure, bad := errors.AsType[*version.Error](err); bad && failure.Kind == version.ThreeNumbers {
		d := diag.New(diag.BumpThree, a.Verb, name.Name, constant)
		if failure.Zero != "" {
			d = d.Because(failure.Zero + " starts with a zero")
		}
		b.report(d)
	}
}
