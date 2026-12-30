package syntax

import (
	"slices"
	"strings"

	"github.com/is-equal/dale/internal/diagnostic"
)

// actionPlace says where an action is. In a question, it takes no where and no default. An else can follow only the
// question of a value, as in x = 1 if a else 2.
type actionPlace int

const (
	asValue actionPlace = iota
	asQuestionOfValue
	asQuestionOfStep
)

// joints has the words that go between two values, so none of them is a value or a choice.
var joints = []string{"is", "not", "and", "or", "if", "else", "in", "run"}

// isAction tells whether an action comes next. A family word, such as file, can also be a choice.
func (p *parser) isAction() bool {
	family, second, third := p.peek(), p.look(1), p.look(2)
	if family.kind != word {
		return false
	}
	isName := second.kind == word && !second.is(joints...)
	switch family.text {
	case "now":
		return second.kind == quoted || second.kind == end && !p.isOption(family)
	case "env":
		return isName && (third.is("exists") || second.is("PATH") && third.is("contains"))
	case "program":
		// The name of a program can start with a digit, such as 7z.
		if slices.Contains([]kind{number, version, wildcard, duration, badNumber}, second.kind) {
			return true
		}
		fallthrough
	case "file", "folder":
		return isName || second.kind == quoted || second.is("/", ".", "~", "$") && !p.isGap(second.to)
	case "text", "list", "json", "version":
		return isName || second.kind == quoted || second.is("$") && !p.isGap(second.to)
	}
	return false
}

// readAction reads an action. isAction must be true.
func (p *parser) readAction(place actionPlace) *Action {
	first, a := p.next(), &Action{}
	family := first.text
	switch family {
	case "now":
		p.readNow(a, first)
	case "env":
		p.readEnvAction(a)
	default:
		p.readSubject(a, family)
		verb := p.readVerb(a, family)
		list, isList := a.Subject.(*Name)
		if !isList || family != "list" || verb != "" && a.Form != ListAdd {
			p.readRest(a, verb, place)
			break
		}
		// add gives the list an item, and so can a wrong verb.
		item := p.openValue(target{name: list.Name, scope: p.scope}, p.gap(p.pos))
		p.readRest(a, verb, place)
		p.closeValue(item, a.Argument)
	}
	if a.FromFile || first.is("now", "program", "file", "folder") {
		p.refuseAtTop(first)
	}
	a.Node = p.node(first.from, p.pos)
	p.arrives(a.Form, a.At)
	return a
}

func (p *parser) readNow(a *Action, now token) {
	a.Form, a.Verb = Now, p.placeOf(now)
	if p.peek().kind == end {
		p.fail(diagnostic.New(diagnostic.NowForm, a.Verb).WithCause(diagnostic.Outside(NowForms())))
		return
	}
	a.Argument = p.readText()
}

// NowForms says the forms of now that this version has.
func NowForms() string {
	if !Arrived(FormNumber) {
		return `the forms are "utc", "file"`
	}
	return `the forms are "utc", "seconds", "file"`
}

func (p *parser) readEnvAction(a *Action) {
	name, verb := p.next(), p.next()
	a.Verb = p.placeOf(verb)
	if verb.is("contains") {
		a.Form, a.Argument = EnvPathContains, p.readOperand("contains")
		return
	}
	subject := p.nameOf(name)
	a.Form, a.Subject = EnvExists, &subject
}

// readSubject reads what an action works on.
func (p *parser) readSubject(a *Action, family string) {
	switch {
	case family == "file" || family == "folder":
		if t := p.peek(); slices.Contains(Verbs(family), t.text) && p.look(1).kind == quoted {
			p.fail(diagnostic.New(diagnostic.PathFirst, p.placeOf(t), t.text, family))
		}
		a.Subject = p.readOperand(family)
	case family == "program":
		a.Subject = p.readProgramName()
	case family == "json" && p.accept("file"):
		a.FromFile, a.Subject = true, p.readOperand("file")
	default:
		a.Subject = p.readSubjectName(family)
	}
}

func (p *parser) readProgramName() Expr {
	p.cross()
	program := p.readWord()
	if len(program.Parts) == 1 && program.Parts[0].Name != nil {
		return program.Parts[0].Name
	}
	return &Text{Node: program.Node, Parts: program.Parts, Raw: program.Raw}
}

// readSubjectName reads the name of the value that text, list, json and version work on.
func (p *parser) readSubjectName(family string) Expr {
	t := p.peek()
	if t.is("$") {
		return p.readDollarAtom(family)
	}
	if t.kind != word {
		p.unexpected(t, family+" works on the name of a value, so give this one a name in the line before")
		return nil
	}
	if p.isGlued(t.to) {
		to := p.looseEnd(t.to)
		p.fail(diagnostic.New(diagnostic.NotAValue, p.place(t.from, to), p.piece(t.from, to)).
			WithCause(diagnostic.Concat(diagnostic.Outside(family), diagnostic.Say(" works on a value, and this is not its name. To read a file, use file read first"))).Suggest(""))
		return nil
	}
	p.next()
	name := p.nameOf(t)
	return &name
}

// otherVerbs has the names that other tools give to an action.
var otherVerbs = map[string]string{
	"rename": "move", "mv": "move", "cp": "copy", "rm": "delete", "remove": "delete", "mkdir": "create", "make": "create",
	"length": "size", "count": "size", "push": "add", "append": "add", "includes": "contains", "search": "find",
	"match": "matches", "substitute": "replace", "uppercase": "upper", "lowercase": "lower",
}

// readVerb reads the word that says what to do, and gives the action its form.
func (p *parser) readVerb(a *Action, family string) string {
	verbs, now := Verbs(family), VerbsNow(family)
	t := p.peek()
	isVerb := slices.Contains(verbs, t.text)
	has := family + " has " + strings.Join(now, ", ")
	switch {
	case len(now) == 0 && !isVerb:
		p.arrives(FormOf(family, verbs[0]), p.placeOf(t))
		p.broken = true
	case t.kind == end || t.is("{"):
		p.missing("the action", has)
	case t.kind != word:
		p.unexpected(t, "the action comes here. "+has)
	case !isVerb:
		p.failVerb(t, family, has)
	default:
		p.next()
		a.Form, a.Verb = FormOf(family, t.text), p.placeOf(t)
		return t.text
	}
	return ""
}

func (p *parser) failVerb(t token, family, has string) {
	suggestion := diagnostic.Nearest(t.text, Verbs(family))
	if other := otherVerbs[t.text]; slices.Contains(Verbs(family), other) {
		suggestion = other
	}
	d := diagnostic.New(diagnostic.UnknownAction, p.placeOf(t), t.text, familyWord(family)).Suggest(suggestion)
	if suggestion == "" || !Arrived(FormOf(family, suggestion)) {
		d = d.WithCause(diagnostic.Outside(has)).Suggest("")
	}
	p.fail(d)
}

// familyWord gives the family as the table of the starters writes it, and not as the file does, because a statement that
// names a secret shows only the words of dale.
func familyWord(family string) string {
	for word, verbs := range starters {
		if word == family && len(verbs) > 0 {
			return word
		}
	}
	return ""
}

// readRest reads what comes after the verb.
func (p *parser) readRest(a *Action, verb string, place actionPlace) {
	switch a.Form {
	case FormTemporaryFolder:
		p.unexpected(p.peek(), "folder temporary has no path, because dale chooses one")
	case FolderGlob:
		a.Argument = p.readOperand(verb)
	case FileWrite, FileAppend, ListAdd:
		a.Argument = p.readPlainValue(verb)
	case ListContains:
		a.Argument = p.readAtom(verb)
	case FileCopy, FileMove, FolderCopy, FolderMove:
		p.readJoint("to", "the new path comes after to")
		a.Argument = p.readOperand("to")
	case TextContains, TextSplit:
		p.refusePattern(verb)
		a.Argument = p.readOperand(verb)
	case TextFind:
		p.readTextOrPattern(a, verb)
	case TextReplace:
		p.readTextOrPattern(a, verb)
		p.readJoint("with", "the new text comes after with")
		a.With = p.readOperand("with")
	case TextExtract, TextMatches:
		p.readOnlyPattern(a, verb)
	case TextPadLeft:
		p.readPad(a)
	case ListItem:
		a.Argument = p.readTerm(verb)
	case ListJoin:
		if t := p.peek(); t.kind == end || t.is("{") {
			p.fail(diagnostic.New(diagnostic.NoSeparator, a.Verb))
		}
		a.Argument = p.readOperand(verb)
	case JSONGet, JSONKeys:
		if a.Form == JSONGet || p.peek().kind == quoted {
			a.Path = p.readPath(verb)
		}
		p.readWhere(a, place)
		p.readActionDefault(a, place)
	case JSONSet:
		a.Path = p.readPath(verb)
		p.readJoint("to", "the new value comes after to")
		a.Argument = p.readAtom("to")
	case JSONAdd:
		a.Argument = p.readAtom(verb)
		p.readJoint("to", "the path of the list comes after to")
		a.Path = p.readPath("to")
	case JSONRemove:
		a.Path = p.readPath(verb)
	case VersionPart:
		a.Part = verb
	case VersionBump:
		p.readBump(a)
	case VersionLatest:
		if p.accept("with") {
			p.readJoint("prerelease", "the only form is with prerelease")
			a.Prerelease = true
		}
		p.readActionDefault(a, place)
	case ProgramPath:
		p.readActionDefault(a, place)
	}
}

// readJoint reads a word that joins two parts of an action, such as to and with.
func (p *parser) readJoint(joint, cause string) {
	if !p.accept(joint) {
		p.missing(joint, cause)
	}
}

// readPath reads the path of a field of json.
func (p *parser) readPath(before string) *Text {
	return p.readOnlyText(before, "the path of the field comes in quotes")
}

func (p *parser) refusePattern(verb string) {
	t := p.peek()
	if !t.is("/") {
		return
	}
	d := diagnostic.New(diagnostic.PatternInContains, p.place(t.from, max(t.to, p.patternEnd(t.from)+1)), verb)
	if !Arrived(TextMatches) {
		d = d.Because("a pattern goes after text … extract").Suggest("")
	}
	p.fail(d)
}

func (p *parser) readTextOrPattern(a *Action, verb string) {
	if p.peek().is("/") {
		a.Pattern = p.readPattern()
		return
	}
	a.Argument = p.readOperand(verb)
}

func (p *parser) readOnlyPattern(a *Action, verb string) {
	t := p.peek()
	d := diagnostic.New(diagnostic.PatternNeeded, p.placeOf(t), verb).Because("a pattern goes between / and /")
	switch {
	case t.is("/"):
		a.Pattern = p.readPattern()
		return
	case t.is("'"):
		p.readSingleQuotes(true)
		return
	case t.kind == quoted:
		inside := strings.ReplaceAll(strings.Trim(p.piece(t.from, t.to), `"`), `\\`, `\`)
		d = diagnostic.New(diagnostic.PatternNeeded, d.Place, verb, inOtherQuotes(inside, true))
	case t.kind == end:
		d.Place = a.Verb
	}
	p.fail(d)
}

func (p *parser) readPad(a *Action) {
	side, at := p.peek(), a.Verb
	if side.kind != end {
		at = p.placeOf(side)
	}
	if !side.is("left", "right") {
		p.fail(diagnostic.New(diagnostic.PadSide, at))
		return
	}
	p.next()
	a.Form = Form("text pad " + side.text)
	a.Argument = p.readTerm(side.text)
	p.readJoint("with", "the character that fills the space comes after with")
	a.With = p.readOnlyTextValue("with", "")
}

func (p *parser) readWhere(a *Action, place actionPlace) {
	t := p.peek()
	if !t.is("where") {
		return
	}
	if place != asValue {
		p.fail(diagnostic.New(diagnostic.NameFirst, p.placeOf(t), t.text))
	}
	p.next()
	a.Where = questions{parser: p, inWhere: true}.read()
}

func (p *parser) readActionDefault(a *Action, place actionPlace) {
	t := p.peek()
	if t.is("else") && place != asQuestionOfValue {
		p.failElse(t, place)
		return
	}
	if !t.is("default") {
		return
	}
	if place != asValue {
		p.fail(diagnostic.New(diagnostic.NameFirst, p.placeOf(t), t.text))
	}
	p.next()
	a.Default = p.readAtom("default")
}

// failElse reports an else in the place of default, with the right line. A question takes no default, so there the
// action needs a line of its own.
func (p *parser) failElse(t token, place actionPlace) {
	suggestion := "give the action a name in the line before"
	if place == asValue {
		start := p.lineStarts[p.lineOf(t.from)-1]
		suggestion = strings.TrimSpace(p.raw(start, t.from) + "default" + p.raw(t.to, p.lineEnd(t.to)))
	}
	p.fail(diagnostic.New(diagnostic.NotExpected, p.placeOf(t), t.text).
		Because("else goes with if. The value for when something is missing comes after default").
		Suggest(suggestion))
}

var versionParts = []string{"major", "minor", "patch", "prerelease", "release"}

func (p *parser) readBump(a *Action) {
	if t := p.peek(); !t.is(versionParts...) {
		p.unexpectedOrMissing("the part of the version", "bump has "+strings.Join(versionParts, ", "))
	}
	a.Part = p.next().text
	if p.accept("with") {
		a.With = p.readOnlyTextValue("with", "")
	}
}
