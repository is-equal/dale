package check

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/is-equal/dale/internal/diagnostic"
	"github.com/is-equal/dale/internal/language/syntax"
	"github.com/is-equal/dale/internal/language/value"
	"github.com/is-equal/dale/internal/language/version"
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
		if a.Form == syntax.ListAdd {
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
	path := b.path(a.Subject, st, string(a.Form))
	isFile := strings.HasPrefix(string(a.Form), "file")
	if isFile {
		b.reportFolder(a.Subject, "a path that ends in / is a folder")
	}
	switch a.Form {
	case syntax.FileExists, syntax.FolderExists:
		b.warnPattern(a)
		return yesNoType
	case syntax.FileSize:
		return numberType
	case syntax.FileRead, syntax.FileSHA256:
		return textType
	case syntax.FolderList:
		return listOf(textType)
	case syntax.FolderGlob:
		// Each path that it finds has the folder and the fixed parts of the pattern in it.
		return listOf(textType).hiddenLike(path).hiddenLike(b.glob(a.Argument, st))
	case syntax.FileWrite, syntax.FileAppend:
		if typ := b.value(a.Argument, st, textType); typ.List {
			verb := strings.TrimPrefix(string(a.Form), "file ")
			b.report(diagnostic.New(diagnostic.WriteList, a.Argument.Place(), b.raw(a.Argument.Place()), verb))
		}
	case syntax.FileCopy, syntax.FileMove, syntax.FolderCopy, syntax.FolderMove:
		b.path(a.Argument, st, "to")
		if isFile {
			b.reportFolder(a.Argument, "the path after to is the full path of the file")
		}
	}
	return unknownType
}

// warnPattern looks only at a * that the file writes. A name with a * is rare and right, so it is no error.
func (b *body) warnPattern(a *syntax.Action) {
	text, ok := a.Subject.(*syntax.Text)
	if !ok || !slices.ContainsFunc(text.Parts, func(part syntax.Part) bool { return strings.Contains(part.Text, "*") }) {
		return
	}
	b.report(diagnostic.New(diagnostic.WarnPattern, text.At, string(a.Form), GlobOf(strings.Trim(text.Raw, `"`))))
}

// GlobOf writes the search of a path with a *, such as folder "dist" glob "*.js" for dist/*.js.
func GlobOf(path string) string {
	folder, pattern := ".", path
	if at := strings.LastIndex(path[:strings.Index(path, "*")], "/"); at >= 0 {
		folder, pattern = path[:max(at, 1)], path[at+1:]
	}
	return fmt.Sprintf(`folder "%s" glob "%s"`, folder, pattern)
}

func (b *body) reportFolder(e syntax.Expr, cause string) {
	text, ok := e.(*syntax.Text)
	if !ok || len(text.Parts) == 0 {
		return
	}
	if last := text.Parts[len(text.Parts)-1]; last.Name == nil && strings.HasSuffix(last.Text, "/") {
		b.report(diagnostic.New(diagnostic.IsFolder, e.Place(), strings.Trim(text.Raw, `"`)).WithCause(diagnostic.Outside(cause)).Suggest(""))
	}
}

func (b *body) glob(e syntax.Expr, st state) Type {
	typ := b.oneValue(e, st, "glob")
	text, ok := e.(*syntax.Text)
	if !ok {
		return typ
	}
	for _, part := range text.Parts {
		if i := strings.IndexAny(part.Text, "?[{"); part.Name == nil && i >= 0 {
			b.report(diagnostic.New(diagnostic.GlobSign, e.Place(), part.Text[i:i+1]))
			return typ
		}
	}
	pattern := strings.Trim(text.Raw, `"`)
	if constant, ok := constantText(text); ok && constant == "" {
		b.report(diagnostic.New(diagnostic.EmptyPath, e.Place()).WithMessage(diagnostic.Say("the pattern is empty")).Because(""))
	} else if inside := strings.TrimLeft(pattern, "/"); inside != pattern && inside != "" {
		b.report(diagnostic.New(diagnostic.WarnGlobStart, e.Place(), inside))
	}
	return typ
}

// textAction gives a secret if one of the values that it reads is one, as derive of the package value does.
func (b *body) textAction(a *syntax.Action, verb string, st state) Type {
	subject := b.valueOfName(a.Subject, st, unknownType)
	b.expect(a.Subject, subject, verb+" takes a text")
	read := subject
	if a.Pattern != nil {
		read = read.hiddenLike(b.pattern(a, verb, st))
	}
	isPad := a.Form == syntax.TextPadLeft || a.Form == syntax.TextPadRight
	if isPad {
		read = read.hiddenLike(b.number(a.Argument, st, "pad takes the size of the text"))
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
	case syntax.TextContains, syntax.TextMatches:
		return yesNoType.hiddenLike(read)
	case syntax.TextLines, syntax.TextSplit, syntax.TextFind:
		return listOf(textType).hiddenLike(read)
	case syntax.TextFloor:
		return numberType.hiddenLike(read)
	case syntax.TextExtract:
		found := textType.hiddenLike(read)
		found.List = a.Pattern != nil && strings.Contains(a.Pattern.Letters, "g")
		return found
	}
	return textType.hiddenLike(read)
}

func (b *body) reportEmptySearch(a *syntax.Action) {
	if text, constant := constantText(a.Argument); !constant || text != "" {
		return
	}
	d := diagnostic.New(diagnostic.EmptySearch, a.Argument.Place())
	if a.Form != syntax.TextSplit {
		d = d.WithMessage(diagnostic.Say("the text to find is empty")).Because("")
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
	b.report(diagnostic.New(diagnostic.OneCharacter, with.Place(), text, has))
}

// firstMark begins the letters for private use, so none of them is in a pattern.
const firstMark = '\ue000'

// patternWith gives the source of a pattern with a text in the place of each value.
func patternWith(p *syntax.Pattern, valueAt func(part int) string) string {
	var source strings.Builder
	for i, part := range p.Parts {
		if part.Name != nil {
			source.WriteString(valueAt(i))
		}
		source.WriteString(part.Text)
	}
	return source.String()
}

func (b *body) pattern(a *syntax.Action, verb string, st state) Type {
	p := a.Pattern
	typ, _ := b.parts(p.Parts, st)
	// The run escapes the value, so almost any letter has the same effect here. In a range such as [a-${z}], only one of
	// the two can fit. Each value has its own mark, so that an error about a piece of the pattern shows the right ${name}.
	mark := func(part int) string { return string(rune(firstMark + part)) }
	compiled, err := value.CompilePattern(value.NewWritten(patternWith(p, func(int) string { return "x" })), p.Letters)
	if err != nil {
		compiled, err = value.CompilePattern(value.NewWritten(patternWith(p, mark)), p.Letters)
	}
	if wrong, bad := errors.AsType[*value.Error](err); bad {
		for i, part := range p.Parts {
			if part.Name != nil {
				wrong.Detail = strings.ReplaceAll(wrong.Detail, mark(i), "${"+part.Name.Name+"}")
			}
		}
		b.report(diagnostic.New(wrong.ID, p.At, wrong.Detail))
		return typ
	}
	if a.Form == syntax.TextExtract && compiled.Groups() > 1 {
		b.report(diagnostic.New(diagnostic.TwoGroups, p.At))
	}
	if (a.Form == syntax.TextFind || a.Form == syntax.TextMatches) && compiled.All() {
		b.report(diagnostic.New(diagnostic.WarnG, p.At, verb))
	}
	return typ
}

func (b *body) listAction(a *syntax.Action, verb string, st state) Type {
	list := b.valueOfName(a.Subject, st, unknownType)
	if !list.unknown() && !list.List {
		b.reportWrong(a.Subject, list, verb+" needs a list")
		list = unknownType
	}
	switch a.Form {
	case syntax.ListSize:
		return numberType
	case syntax.ListItem:
		b.number(a.Argument, st, "item takes a position")
		return itemOf(list)
	case syntax.ListJoin:
		separator := b.oneValue(a.Argument, st, verb)
		return textType.hiddenLike(list).hiddenLike(separator)
	case syntax.ListContains:
		b.checkItem(a, itemOf(list), st)
		return yesNoType
	case syntax.ListSort:
		if list.Kind == syntax.YesNoType {
			b.report(diagnostic.New(diagnostic.NoSort, a.Subject.Place()))
		}
	}
	return list
}

// checkItem checks the value that contains looks for, or that add puts at the end of a list.
func (b *body) checkItem(a *syntax.Action, item Type, st state) Type {
	want := item
	if _, isText := a.Argument.(*syntax.Text); isText && item.Kind == syntax.ChoiceType {
		want = textType // so that the list can get any other text too
	}
	got := b.value(a.Argument, st, want)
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
	h, exists := st.get(name.Name)
	if !exists {
		if ready, exists := readyValues[name.Name]; exists {
			b.report(diagnostic.New(diagnostic.CannotChange, name.At, name.Name).WithCause(diagnostic.Concat(diagnostic.Say("dale gives "), diagnostic.Outside(name.Name), diagnostic.Say(" "), diagnostic.Outside(ready.holds))))
		}
		return name, h, false
	}
	b.used[name.Name] = used
	return name, h, b.canChange(name, h.value, st)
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
	before := itemOf(v.typ)
	item := b.checkItem(a, before, st)
	b.noteItems(name.Name, a.Argument)
	if before.Kind == syntax.ChoiceType && item.Kind == syntax.TextType {
		item.Options = before.Options
	}
	if v.typ.List && item.Kind != syntax.UnknownType {
		v.typ = listOf(item)
	}
	if item.Secret {
		b.hide(v)
	}
	h.known = h.known && b.known(a.Argument)
	b.put(st, name.Name, h)
}

func (b *body) versionAction(a *syntax.Action, st state) Type {
	if a.Form == syntax.VersionLatest {
		return b.latest(a, st)
	}
	verb := a.Part
	if a.Form == syntax.VersionBump {
		verb = "bump"
	}
	subject := b.valueOfName(a.Subject, st, versionType)
	b.expect(a.Subject, subject, verb+" needs a version", syntax.VersionType)
	if a.Form == syntax.VersionBump {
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
	list := b.valueOfName(a.Subject, st, listOf(versionType))
	if !list.unknown() && (!list.List || list.Kind != syntax.VersionType && list.Kind != syntax.UnknownType) {
		at := a.Subject.Place()
		b.report(diagnostic.New(diagnostic.WrongType, at, b.raw(at), list.String(), "latest needs a list of version"))
	}
	return b.withDefault(a.Default, versionType.hiddenLike(list), st)
}

func (b *body) bump(a *syntax.Action, st state) {
	if a.With != nil {
		b.oneValue(a.With, st, "with")
	}
	if a.With != nil && a.Part == "release" {
		b.report(diagnostic.Unexpected(b.wordIn(a.With.Place(), "with"), "with").Because("release takes the pre-release out"))
	}
	name, ok := a.Subject.(*syntax.Name)
	if !ok {
		return
	}
	h, _ := st.get(name.Name)
	constant := h.constant
	parsed, err := version.Parse(constant)
	if err != nil {
		return
	}
	_, err = parsed.Bump(version.Patch)
	if failure, bad := errors.AsType[*version.Error](err); bad && failure.Kind == version.ThreeNumbers {
		d := diagnostic.New(diagnostic.BumpThree, a.Verb, name.Name, constant)
		if failure.Zero != "" {
			d = d.WithCause(diagnostic.Concat(diagnostic.Outside(failure.Zero), diagnostic.Say(" starts with a zero")))
		}
		b.report(d)
	}
}

func (b *body) programAction(a *syntax.Action, st state) Type {
	b.expect(a.Subject, b.value(a.Subject, st, textType), "program needs one name")
	if name, constant := constantText(a.Subject); constant && name == "" {
		b.report(diagnostic.New(diagnostic.EmptyPath, a.Subject.Place()).
			WithMessage(diagnostic.Say("the name of the program is empty")).Because("no program has this name"))
	}
	if a.Form == syntax.ProgramExists {
		return yesNoType
	}
	typ := textType
	if a.Default != nil {
		typ.CanBeNil = b.valueOrNil(a.Default, st, textType).CanBeNil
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
		if syntax.CurrentVersion < syntax.V02 {
			b.report(diagnostic.Early(a.At, `now "seconds"`, syntax.V02.String()))
		}
		return numberType
	}
	b.report(diagnostic.New(diagnostic.UnknownForm, a.Argument.Place(), strings.Trim(b.raw(a.Argument.Place()), `"`)).WithCause(diagnostic.Outside(syntax.NowForms())))
	return unknownType
}
