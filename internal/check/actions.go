package check

import (
	"fmt"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/is-equal/dale/internal/diag"
	"github.com/is-equal/dale/internal/lang"
	"github.com/is-equal/dale/internal/syntax"
)

func (b *body) action(a *syntax.Action, st state, want Type) Type {
	family, _, _ := strings.Cut(string(a.Form), " ")
	switch family {
	case "file", "folder":
		return b.record(a, b.fileAction(a, st), false)
	case "text":
		typ := b.textAction(a, st)
		return b.record(a, typ, b.allKnown(a))
	case "list":
		if a.Form == lang.ListAdd {
			b.listAdd(a, st)
			return b.record(a, unknownType, false)
		}
		typ := b.listAction(a, st)
		return b.record(a, typ, b.allKnown(a))
	case "json":
		return b.record(a, b.jsonAction(a, st, want), false)
	case "version":
		return b.record(a, b.versionAction(a, st), false)
	case "program":
		return b.record(a, b.programAction(a, st), false)
	case "env":
		if a.Argument != nil {
			b.path(a.Argument, st, string(a.Form))
		}
		return b.record(a, yesNoType, false)
	case "now":
		return b.record(a, b.nowAction(a, st), false)
	}
	return b.record(a, unknownType, false)
}

func (b *body) allKnown(a *syntax.Action) bool {
	for _, e := range []syntax.Expr{a.Subject, a.Argument, a.With} {
		if e != nil && !b.known(e) {
			return false
		}
	}
	if a.Pattern == nil {
		return true
	}
	for _, part := range a.Pattern.Parts {
		if part.Name != nil && !b.known(part.Name) {
			return false
		}
	}
	return true
}

// oneValue checks an argument that is not a list.
func (b *body) oneValue(e syntax.Expr, st state, action string) Type {
	typ := b.value(e, st, textType)
	if typ.List {
		b.reportWrong(e, typ, action+" takes one text")
	}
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
		typ := b.value(a.Argument, st, textType)
		if typ.List {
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

func (b *body) textAction(a *syntax.Action, st state) Type {
	subject := b.value(a.Subject, st, unknownType)
	if subject.List {
		b.reportWrong(a.Subject, subject, strings.TrimPrefix(string(a.Form), "text ")+" takes a text")
	}
	hidden := subject
	if a.Pattern != nil {
		b.pattern(a, st)
	}
	if a.Form == lang.TextPadLeft || a.Form == lang.TextPadRight {
		b.number(a.Argument, st, "pad takes the size of the text")
	} else if a.Argument != nil {
		hidden = hidden.hiddenLike(b.oneValue(a.Argument, st, string(a.Form)))
		b.reportEmptySearch(a)
	}
	if a.With != nil {
		hidden = hidden.hiddenLike(b.oneValue(a.With, st, "with"))
		b.reportPadText(a)
	}
	switch a.Form {
	case lang.TextContains, lang.TextMatches:
		return yesNoType
	case lang.TextLines, lang.TextSplit, lang.TextFind:
		return listOf(textType).hiddenLike(subject)
	case lang.TextFloor:
		return numberType.hiddenLike(subject)
	case lang.TextExtract:
		if a.Pattern != nil && strings.Contains(a.Pattern.Letters, "g") {
			return listOf(textType).hiddenLike(subject)
		}
		return textType.hiddenLike(subject)
	}
	return textType.hiddenLike(hidden)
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

func (b *body) reportPadText(a *syntax.Action) {
	if a.Form != lang.TextPadLeft && a.Form != lang.TextPadRight {
		return
	}
	text, constant := constantText(a.With)
	count := utf8.RuneCountInString(text)
	if !constant || count == 1 {
		return
	}
	has := fmt.Sprintf("%d characters", count)
	if count == 0 {
		has = "no character"
	}
	b.report(diag.New(diag.OneCharacter, a.With.Place(), text, has))
}

func (b *body) pattern(a *syntax.Action, st state) {
	p := a.Pattern
	b.parts(p.Parts, st)
	expression := ""
	for _, part := range p.Parts {
		if part.Name != nil {
			// The run escapes the value, so any letter has the same effect here.
			expression += "x"
			continue
		}
		expression += part.Text
	}
	if flags := strings.ReplaceAll(p.Letters, "g", ""); flags != "" {
		expression = "(?" + flags + ")" + expression
	}
	compiled, err := regexp.Compile(expression)
	if err != nil {
		b.report(diag.New(diag.BadPattern, p.At, strings.TrimPrefix(err.Error(), "error parsing regexp: ")))
		return
	}
	if a.Form == lang.TextExtract && compiled.NumSubexp() > 1 {
		b.report(diag.New(diag.TwoGroups, p.At))
	}
	if (a.Form == lang.TextFind || a.Form == lang.TextMatches) && strings.Contains(p.Letters, "g") {
		b.report(diag.New(diag.WarnG, p.At, strings.TrimPrefix(string(a.Form), "text ")))
	}
}

func (b *body) listAction(a *syntax.Action, st state) Type {
	verb := strings.TrimPrefix(string(a.Form), "list ")
	list := b.value(a.Subject, st, unknownType)
	if !list.unknown() && !list.List {
		b.reportWrong(a.Subject, list, verb+" needs a list")
		list = unknownType
	}
	item := itemOf(list)
	switch a.Form {
	case lang.ListSize:
		return numberType
	case lang.ListItem:
		b.number(a.Argument, st, "item takes a position")
		return item
	case lang.ListJoin:
		separator := b.oneValue(a.Argument, st, verb)
		return textType.hiddenLike(list).hiddenLike(separator)
	case lang.ListContains:
		b.checkItem(a, item, st)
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
	if got.List {
		b.reportWrong(a.Argument, got, string(a.Form)+" takes one item")
		return item
	}
	joined, same := unify(item, got)
	if !same {
		at := a.Argument.Place()
		b.report(diag.New(diag.TwoTypes, at, b.raw(a.Subject.Place()), listOf(item).String(), b.raw(at), got.String()).
			Because("all items of a list have the same type"))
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
		if description, ready := readyValues[name.Name]; ready {
			b.report(diag.New(diag.CannotChange, name.At, name.Name).Because("dale gives " + name.Name + " " + description))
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
	b.changed(name, h, h.known && b.known(a.Argument), st)
}

func (b *body) changed(name *syntax.Name, h holding, known bool, st state) {
	b.changes++
	h.change, h.known = b.changes, known
	st[name.Name] = h
}

func (b *body) versionAction(a *syntax.Action, st state) Type {
	if a.Form == lang.VersionLatest {
		return b.latest(a, st)
	}
	subject := b.value(a.Subject, st, versionType)
	if !subject.unknown() && (subject.List || subject.Kind != syntax.VersionType) {
		verb := a.Part
		if a.Form == lang.VersionBump {
			verb = "bump"
		}
		b.reportWrong(a.Subject, subject, verb+" needs a version")
	}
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

func (b *body) programAction(a *syntax.Action, st state) Type {
	if typ := b.value(a.Subject, st, textType); typ.List {
		b.reportWrong(a.Subject, typ, "program needs one name")
	}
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
