package syntax

import (
	"slices"
	"strings"

	"github.com/is-equal/dale/internal/diag"
	"github.com/is-equal/dale/internal/lang"
)

// elseRule says who takes an else after an action.
type elseRule int

const (
	elseOfAction elseRule = iota
	// elseOfValue is for the question of "value if question else value".
	elseOfValue
	// elseOfNobody is for an if, where an else has no place.
	elseOfNobody
)

// isAction tells whether an action comes next. A family word, such as file, can also be the name of a value.
func (p *parser) isAction() bool {
	family, second, third := p.peek(), p.look(1), p.look(2)
	if family.kind != word {
		return false
	}
	isName := second.kind == word && !lang.IsReserved(second.text) && !second.is("to")
	switch family.text {
	case "now":
		return second.kind == quoted || second.kind == end && p.names[p.scope]["now"] == 0
	case "env":
		return isName && (third.is("exists") || second.is("PATH") && third.is("contains"))
	case "file", "folder", "program":
		return isName || second.kind == quoted || second.is("/", ".", "~", "$") && !p.isGap(second.to)
	case "text", "list", "json", "version":
		return isName || second.kind == quoted || second.is("$") && !p.isGap(second.to)
	}
	return false
}

// readAction reads an action. isAction must be true.
func (p *parser) readAction(rule elseRule) *Action {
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
		p.readRest(a, verb, rule)
	}
	if a.FromFile || first.is("now", "program", "file", "folder") {
		p.refuseAtTop(first)
	}
	a.Node = p.node(first.from, p.pos)
	p.arrives(a.Form, a.At)
	return a
}

func (p *parser) readNow(a *Action, now token) {
	a.Form, a.Verb = lang.Now, p.placeOf(now)
	if p.peek().kind == end {
		p.fail(diag.New(diag.NowForm, a.Verb).Because(NowForms()))
		return
	}
	a.Argument = p.readText()
}

// NowForms says the forms of now that this version has.
func NowForms() string {
	if !lang.Arrived(lang.Number) {
		return `the forms are "utc", "file"`
	}
	return `the forms are "utc", "seconds", "file"`
}

func (p *parser) readEnvAction(a *Action) {
	name, verb := p.next(), p.next()
	a.Verb = p.placeOf(verb)
	if verb.is("contains") {
		a.Form, a.Argument = lang.EnvPathContains, p.readOperand("contains")
		return
	}
	subject := p.nameOf(name)
	a.Form, a.Subject = lang.EnvExists, &subject
}

// readSubject reads what an action works on.
func (p *parser) readSubject(a *Action, family string) {
	switch family {
	case "file", "folder":
		if t := p.peek(); slices.Contains(lang.Verbs(family), t.text) && p.look(1).kind == quoted {
			p.fail(diag.New(diag.PathFirst, p.placeOf(t), t.text, family))
		}
		a.Subject = p.readOperand(family)
	case "program":
		a.Subject = p.readProgramName()
	case "json":
		if a.FromFile = p.isJSONFile(); a.FromFile {
			p.next()
			a.Subject = p.readOperand("file")
			return
		}
		a.Subject = p.readSubjectName(family)
	default:
		a.Subject = p.readSubjectName(family)
	}
}

func (p *parser) readProgramName() Expr {
	p.cross()
	if t := p.peek(); t.kind == quoted {
		p.fail(diag.New(diag.ProgramQuotes, p.placeOf(t), strings.Trim(p.piece(t.from, t.to), `"`), p.look(1).text))
		return nil
	}
	program := p.readWord()
	if len(program.Parts) == 1 && program.Parts[0].Name != nil {
		return program.Parts[0].Name
	}
	return &Text{Node: program.Node, Parts: program.Parts, Raw: program.Raw}
}

// isJSONFile tells json file "a.json" get from json file get, where file is the name of a value.
func (p *parser) isJSONFile() bool {
	path := p.look(1)
	isPath := path.kind == word && (p.isGlued(path.to) || slices.Contains(lang.Verbs("json"), p.look(2).text))
	return p.peek().is("file") && (path.kind == quoted || isPath)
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
		p.fail(diag.New(diag.NotAValue, p.place(t.from, to), p.piece(t.from, to)).
			Because(family + " works on a value, and this is not its name. To read a file, use file read first").Suggest(""))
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
	verbs, now := lang.Verbs(family), lang.VerbsNow(family)
	t := p.peek()
	isVerb := slices.Contains(verbs, t.text)
	has := family + " has " + strings.Join(now, ", ")
	switch {
	case len(now) == 0 && !isVerb:
		p.arrives(lang.FormOf(family, verbs[0]), p.placeOf(t))
		p.broken = true
	case t.kind == end || t.is("{"):
		p.missing("the action", has)
	case t.kind != word:
		p.unexpected(t, "the action comes here. "+has)
	case !isVerb:
		p.failVerb(t, family, has)
	default:
		p.next()
		a.Form, a.Verb = lang.FormOf(family, t.text), p.placeOf(t)
		return t.text
	}
	return ""
}

func (p *parser) failVerb(t token, family, has string) {
	suggestion := diag.Nearest(t.text, lang.Verbs(family))
	if other := otherVerbs[t.text]; slices.Contains(lang.Verbs(family), other) {
		suggestion = other
	}
	d := diag.New(diag.UnknownAction, p.placeOf(t), t.text, family).Suggest(suggestion)
	if suggestion == "" || !lang.Arrived(lang.FormOf(family, suggestion)) {
		d = d.Because(has).Suggest("")
	}
	p.fail(d)
}

// readRest reads what comes after the verb.
func (p *parser) readRest(a *Action, verb string, rule elseRule) {
	switch a.Form {
	case lang.TemporaryFolder:
		p.unexpected(p.peek(), "folder temporary has no path, because dale chooses one")
	case lang.FolderGlob:
		a.Argument = p.readOperand(verb)
	case lang.FileWrite, lang.FileAppend, lang.ListContains, lang.ListAdd:
		a.Argument = p.readAtom(verb)
	case lang.FileCopy, lang.FileMove, lang.FolderCopy, lang.FolderMove:
		p.readJoint("to", "the new path comes after to")
		a.Argument = p.readOperand("to")
	case lang.TextContains, lang.TextSplit:
		p.refusePattern(verb)
		a.Argument = p.readOperand(verb)
	case lang.TextFind:
		p.readTextOrPattern(a, verb)
	case lang.TextReplace:
		p.readTextOrPattern(a, verb)
		p.readJoint("with", "the new text comes after with")
		a.With = p.readOperand("with")
	case lang.TextExtract, lang.TextMatches:
		p.readOnlyPattern(a, verb)
	case lang.TextPadLeft:
		p.readPad(a)
	case lang.ListItem:
		a.Argument = p.readTerm(verb)
	case lang.ListJoin:
		if t := p.peek(); t.kind == end || t.is("{") {
			p.fail(diag.New(diag.NoSeparator, a.Verb))
		}
		a.Argument = p.readOperand(verb)
	case lang.JSONGet, lang.JSONKeys:
		if a.Form == lang.JSONGet || p.peek().kind == quoted {
			a.Path = p.readPath(verb)
		}
		p.readWhere(a, rule)
		p.readElse(a, rule)
	case lang.JSONSet:
		a.Path = p.readPath(verb)
		p.readJoint("to", "the new value comes after to")
		a.Argument = p.readAtom("to")
	case lang.JSONAdd:
		a.Argument = p.readAtom(verb)
		p.readJoint("to", "the path of the list comes after to")
		a.Path = p.readPath("to")
	case lang.JSONRemove:
		a.Path = p.readPath(verb)
	case lang.VersionPart:
		a.Part = verb
	case lang.VersionBump:
		p.readBump(a)
	case lang.VersionLatest:
		if p.accept("with") {
			p.readJoint("prerelease", "the only form is with prerelease")
			a.Prerelease = true
		}
		p.readElse(a, rule)
	case lang.ProgramPath:
		p.readElse(a, rule)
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
	d := diag.New(diag.PatternInContains, p.place(t.from, max(t.to, p.patternEnd(t.from)+1)), verb)
	if !lang.Arrived(lang.TextMatches) {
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
	d := diag.New(diag.PatternNeeded, p.placeOf(t), verb).Because("a pattern goes between / and /")
	switch {
	case t.is("/"):
		a.Pattern = p.readPattern()
		return
	case t.is("'"):
		p.readSingleQuotes(true)
		return
	case t.kind == quoted:
		inside := strings.ReplaceAll(strings.Trim(p.piece(t.from, t.to), `"`), `\\`, `\`)
		d = diag.New(diag.PatternNeeded, d.Place, verb, inOtherQuotes(inside, true))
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
		p.fail(diag.New(diag.PadSide, at))
		return
	}
	p.next()
	a.Form = lang.Form("text pad " + side.text)
	a.Argument = p.readTerm(side.text)
	p.readJoint("with", "the character that fills the space comes after with")
	a.With = p.readOnlyText("with", "")
}

func (p *parser) readWhere(a *Action, rule elseRule) {
	t := p.peek()
	if !t.is("where") {
		return
	}
	if rule != elseOfAction {
		p.fail(diag.New(diag.NameFirst, p.placeOf(t), t.text))
	}
	p.next()
	a.Where = questions{parser: p, inWhere: true}.read()
}

func (p *parser) readElse(a *Action, rule elseRule) {
	t := p.peek()
	if !t.is("else") || rule == elseOfValue {
		return
	}
	if rule == elseOfNobody {
		p.fail(diag.New(diag.NameFirst, p.placeOf(t), t.text))
	}
	p.next()
	a.Else = p.readAtom("else")
}

var versionParts = []string{"major", "minor", "patch", "prerelease", "release"}

func (p *parser) readBump(a *Action) {
	if t := p.peek(); !t.is(versionParts...) {
		p.unexpectedOrMissing("the part of the version", "bump has "+strings.Join(versionParts, ", "))
	}
	a.Part = p.next().text
	if p.accept("with") {
		a.With = p.readOnlyText("with", "")
	}
}
