package check

import (
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/is-equal/dale/internal/diag"
	"github.com/is-equal/dale/internal/lang"
	"github.com/is-equal/dale/internal/syntax"
	"github.com/is-equal/dale/internal/value"
	"github.com/is-equal/dale/internal/version"
)

// action checks the parts of an action. known is true only for a calculation on values that are known.
func (b *body) action(a *syntax.Action, st state, want Type) (typ Type, known bool) {
	family, verb, _ := strings.Cut(string(a.Form), " ")
	switch family {
	case "file", "folder":
		return b.fileAction(a, st), false
	case "text":
		typ = b.textAction(a, verb, st)
		return typ, b.allKnown(a)
	case "list":
		if a.Form == lang.ListAdd {
			b.listAdd(a, st)
			return unknownType, false
		}
		typ = b.listAction(a, verb, st)
		return typ, b.allKnown(a)
	case "json":
		return b.jsonAction(a, st, want), false
	case "version":
		return b.versionAction(a, st), false
	case "program":
		return b.programAction(a, st), false
	case "env":
		if a.Argument != nil {
			b.path(a.Argument, st, string(a.Form))
		}
		return yesNoType, false
	case "now":
		return b.nowAction(a, st), false
	}
	return unknownType, false
}

func (b *body) allKnown(a *syntax.Action) bool {
	for _, e := range []syntax.Expr{a.Subject, a.Argument, a.With} {
		if e != nil && !b.known(e) {
			return false
		}
	}
	return a.Pattern == nil || b.project.knownParts(a.Pattern.Parts)
}

// oneValue checks an argument that is not a list.
func (b *body) oneValue(e syntax.Expr, st state, action string) Type {
	typ := b.value(e, st, textType)
	b.expect(e, typ, action+" takes one text")
	return typ
}

func (b *body) fileAction(a *syntax.Action, st state) Type {
	b.path(a.Subject, st, string(a.Form))
	isFile := strings.HasPrefix(string(a.Form), "file")
	if isFile {
		b.reportFolder(a.Subject, "a path that ends in / is a folder")
	}
	switch a.Form {
	case lang.FileExists, lang.FolderExists:
		return yesNoType
	case lang.FileSize:
		return numberType
	case lang.FileRead, lang.FileSHA256:
		return textType
	case lang.FolderList:
		return listOf(textType)
	case lang.FolderGlob:
		b.glob(a.Argument, st)
		return listOf(textType)
	case lang.FileWrite, lang.FileAppend:
		if typ := b.value(a.Argument, st, textType); typ.List {
			verb := strings.TrimPrefix(string(a.Form), "file ")
			b.report(diag.New(diag.WriteList, a.Argument.Place(), b.raw(a.Argument.Place()), verb))
		}
	case lang.FileCopy, lang.FileMove, lang.FolderCopy, lang.FolderMove:
		b.path(a.Argument, st, "to")
		if isFile {
			b.reportFolder(a.Argument, "the path after to is the full path of the file")
		}
	}
	return unknownType
}

func (b *body) reportFolder(e syntax.Expr, cause string) {
	text, ok := e.(*syntax.Text)
	if !ok || len(text.Parts) == 0 {
		return
	}
	if last := text.Parts[len(text.Parts)-1]; last.Name == nil && strings.HasSuffix(last.Text, "/") {
		b.report(diag.New(diag.IsFolder, e.Place(), strings.Trim(text.Raw, `"`)).Because(cause).Suggest(""))
	}
}

func (b *body) glob(e syntax.Expr, st state) {
	b.oneValue(e, st, "glob")
	text, ok := e.(*syntax.Text)
	if !ok {
		return
	}
	for _, part := range text.Parts {
		if i := strings.IndexAny(part.Text, "?[{"); part.Name == nil && i >= 0 {
			b.report(diag.New(diag.GlobSign, e.Place(), part.Text[i:i+1]))
			return
		}
	}
}

func (b *body) textAction(a *syntax.Action, verb string, st state) Type {
	subject := b.value(a.Subject, st, unknownType)
	b.expect(a.Subject, subject, verb+" takes a text")
	if a.Pattern != nil {
		b.pattern(a, verb, st)
	}
	isPad := a.Form == lang.TextPadLeft || a.Form == lang.TextPadRight
	read := subject
	if isPad {
		b.number(a.Argument, st, "pad takes the size of the text")
	} else if a.Argument != nil {
		read = read.hiddenLike(b.oneValue(a.Argument, st, string(a.Form)))
		b.reportEmptySearch(a)
	}
	if a.With != nil {
		read = read.hiddenLike(b.oneValue(a.With, st, "with"))
	}
	if isPad && a.With != nil {
		b.reportPadText(a.With)
	}
	switch a.Form {
	case lang.TextContains, lang.TextMatches:
		return yesNoType
	case lang.TextLines, lang.TextSplit, lang.TextFind:
		return listOf(textType).hiddenLike(subject)
	case lang.TextFloor:
		return numberType.hiddenLike(subject)
	case lang.TextExtract:
		found := textType.hiddenLike(subject)
		found.List = a.Pattern != nil && strings.Contains(a.Pattern.Letters, "g")
		return found
	}
	return textType.hiddenLike(read)
}

func (b *body) reportEmptySearch(a *syntax.Action) {
	if text, constant := constantText(a.Argument); !constant || text != "" {
		return
	}
	d := diag.New(diag.EmptySearch, a.Argument.Place())
	if a.Form != lang.TextSplit {
		d.Message = "the text to find is empty"
		d = d.Because("")
	}
	b.report(d)
}

func (b *body) reportPadText(with syntax.Expr) {
	text, constant := constantText(with)
	count := utf8.RuneCountInString(text)
	if !constant || count == 1 {
		return
	}
	has := fmt.Sprintf("%d characters", count)
	if count == 0 {
		has = "no character"
	}
	b.report(diag.New(diag.OneCharacter, with.Place(), text, has))
}

func (b *body) pattern(a *syntax.Action, verb string, st state) {
	p := a.Pattern
	b.parts(p.Parts, st)
	source := ""
	for _, part := range p.Parts {
		if part.Name != nil {
			// The run escapes the value, so any letter has the same effect here.
			source += "x"
			continue
		}
		source += part.Text
	}
	compiled, err := value.CompilePattern(value.NewText(source), p.Letters)
	if wrong, bad := errors.AsType[*value.Error](err); bad {
		b.report(diag.New(wrong.ID, p.At, strings.TrimPrefix(wrong.Detail, "error parsing regexp: ")))
		return
	}
	if a.Form == lang.TextExtract && compiled.Groups() > 1 {
		b.report(diag.New(diag.TwoGroups, p.At))
	}
	if (a.Form == lang.TextFind || a.Form == lang.TextMatches) && compiled.All() {
		b.report(diag.New(diag.WarnG, p.At, verb))
	}
}

func (b *body) listAction(a *syntax.Action, verb string, st state) Type {
	list := b.value(a.Subject, st, unknownType)
	if !list.unknown() && !list.List {
		b.reportWrong(a.Subject, list, verb+" needs a list")
		list = unknownType
	}
	switch a.Form {
	case lang.ListSize:
		return numberType
	case lang.ListItem:
		b.number(a.Argument, st, "item takes a position")
		return itemOf(list)
	case lang.ListJoin:
		separator := b.oneValue(a.Argument, st, verb)
		return textType.hiddenLike(list).hiddenLike(separator)
	case lang.ListContains:
		b.checkItem(a, itemOf(list), st)
		return yesNoType
	case lang.ListSort:
		if list.Kind == syntax.YesNoType {
			b.report(diag.New(diag.NoSort, a.Subject.Place()))
		}
	}
	return list
}

// checkItem checks the value that contains looks for, or that add puts at the end of a list.
func (b *body) checkItem(a *syntax.Action, item Type, st state) Type {
	got := b.value(a.Argument, st, item)
	if !b.expect(a.Argument, got, string(a.Form)+" takes one item") {
		return item
	}
	joined, same := unify(item, got)
	if !same {
		b.reportTwoTypes(b.raw(a.Subject.Place()), listOf(item), a.Argument, got, "all items of a list have the same type")
		return item
	}
	return joined
}

// changing gives what a name holds before an action changes it. It is false if the action cannot change it.
func (b *body) changing(e syntax.Expr, st state) (*syntax.Name, holding, bool) {
	name, ok := e.(*syntax.Name)
	if !ok {
		b.value(e, st, unknownType)
		return nil, holding{}, false
	}
	// To change a value is not a use of it.
	used := b.used[name.Name]
	b.read(name, st, reading{})
	h, exists := st[name.Name]
	if !exists {
		if ready, exists := readyValues[name.Name]; exists {
			b.report(diag.New(diag.CannotChange, name.At, name.Name).Because("dale gives " + name.Name + " " + ready.holds))
		}
		return name, h, false
	}
	b.used[name.Name] = used
	return name, h, b.canChange(name, h.value)
}

func (b *body) listAdd(a *syntax.Action, st state) {
	name, h, ok := b.changing(a.Subject, st)
	if !ok {
		b.value(a.Argument, st, unknownType)
		return
	}
	v := h.value
	if !v.typ.unknown() && !v.typ.List {
		b.reportWrong(a.Subject, v.typ, "add needs a list")
		b.value(a.Argument, st, unknownType)
		return
	}
	item := b.checkItem(a, itemOf(v.typ), st)
	if v.typ.List && v.typ.Kind == syntax.UnknownType && item.Kind != syntax.UnknownType {
		v.typ = listOf(item)
	}
	if item.Secret {
		b.hide(v)
	}
	h.known = h.known && b.known(a.Argument)
	b.put(st, name.Name, h)
}

func (b *body) versionAction(a *syntax.Action, st state) Type {
	if a.Form == lang.VersionLatest {
		return b.latest(a, st)
	}
	verb := a.Part
	if a.Form == lang.VersionBump {
		verb = "bump"
	}
	subject := b.value(a.Subject, st, versionType)
	b.expect(a.Subject, subject, verb+" needs a version", syntax.VersionType)
	if a.Form == lang.VersionBump {
		b.bump(a, st)
		return versionType.hiddenLike(subject)
	}
	if a.Part == "prerelease" {
		typ := textType.hiddenLike(subject)
		typ.CanBeNil = true
		return typ
	}
	return numberType.hiddenLike(subject)
}

func (b *body) latest(a *syntax.Action, st state) Type {
	list := b.value(a.Subject, st, listOf(versionType))
	if !list.unknown() && (!list.List || list.Kind != syntax.VersionType && list.Kind != syntax.UnknownType) {
		at := a.Subject.Place()
		b.report(diag.New(diag.WrongType, at, b.raw(at), list.String(), "latest needs a list of version"))
	}
	return b.otherwise(a.Else, versionType.hiddenLike(list), st)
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

func (b *body) programAction(a *syntax.Action, st state) Type {
	b.expect(a.Subject, b.value(a.Subject, st, textType), "program needs one name")
	if a.Form == lang.ProgramExists {
		return yesNoType
	}
	typ := textType
	if a.Else != nil {
		typ.CanBeNil = b.valueOrNil(a.Else, st, textType).CanBeNil
	}
	return typ
}

func (b *body) nowAction(a *syntax.Action, st state) Type {
	b.value(a.Argument, st, textType)
	form, constant := constantText(a.Argument)
	if constant && (form == "utc" || form == "file") {
		return textType
	}
	if constant && form == "seconds" {
		if lang.Current < lang.V02 {
			b.report(diag.New(diag.TooEarly, a.At, `now "seconds"`, lang.V02.String()))
		}
		return numberType
	}
	b.report(diag.New(diag.UnknownForm, a.Argument.Place(), strings.Trim(b.raw(a.Argument.Place()), `"`)).Because(syntax.NowForms()))
	return unknownType
}
