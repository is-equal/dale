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
	family := p.next()
	a := &Action{}
	switch family.text {
	case "now":
		p.readNow(a, family)
	case "env":
		p.readEnvAction(a)
	case "program":
		p.readProgramAction(a, rule)
	case "file", "folder":
		p.readPathAction(a, family.text)
	case "text":
		p.readTextAction(a)
	case "list":
		p.readListAction(a)
	case "json":
		p.readJSONAction(a, rule)
	case "version":
		p.readVersionAction(a, rule)
	}
	if a.FromFile || family.is("now", "program", "file", "folder") {
		p.refuseAtTop(family)
	}
	p.arrives(a.Form, family.from, p.pos)
	a.Node = p.node(family.from, p.pos)
	return a
}

func (p *parser) readNow(a *Action, now token) {
	a.Form, a.Verb = lang.Now, p.place(now.from, now.to)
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
	name := p.next()
	verb := p.next()
	a.Verb = p.place(verb.from, verb.to)
	if verb.is("contains") {
		a.Form, a.Argument = lang.EnvPathContains, p.readOperand("contains")
		return
	}
	a.Form, a.Subject = lang.EnvExists, &Name{p.node(name.from, name.to), name.text}
}

func (p *parser) readProgramAction(a *Action, rule elseRule) {
	p.cross()
	if t := p.peek(); t.kind == quoted {
		p.fail(diag.New(diag.ProgramQuotes, p.place(t.from, t.to), strings.Trim(p.piece(t.from, t.to), `"`), p.look(1).text))
		return
	}
	program := p.readWord()
	if len(program.Parts) == 1 && program.Parts[0].Name != nil {
		a.Subject = program.Parts[0].Name
	} else {
		a.Subject = &Text{Node: program.Node, Parts: program.Parts, Raw: program.Raw}
	}
	if p.readVerb(a, "program") == "path" {
		p.readElse(a, rule)
	}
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
	if len(now) == 0 && !slices.Contains(verbs, t.text) {
		p.arrives(lang.FormOf(family, verbs[0]), t.from, t.to)
		p.broken = true
		return ""
	}
	has := family + " has " + strings.Join(now, ", ")
	if t.kind == end || t.is("{") {
		p.missing("the action", has)
		return ""
	}
	if t.kind != word {
		p.unexpected(t, "the action comes here. "+has)
		return ""
	}
	if !slices.Contains(verbs, t.text) {
		suggestion := diag.Nearest(t.text, verbs)
		if other := otherVerbs[t.text]; slices.Contains(verbs, other) {
			suggestion = other
		}
		d := diag.New(diag.UnknownAction, p.place(t.from, t.to), t.text, family).Suggest(suggestion)
		if form := lang.FormOf(family, suggestion); suggestion == "" || !lang.Arrived(form) {
			d = d.Because(has).Suggest("")
		}
		p.fail(d)
		return ""
	}
	p.next()
	a.Form, a.Verb = lang.Form(family+" "+t.text), p.place(t.from, t.to)
	return t.text
}

func (p *parser) readPathAction(a *Action, family string) {
	if t := p.peek(); slices.Contains(lang.Verbs(family), t.text) && p.look(1).kind == quoted {
		p.fail(diag.New(diag.PathFirst, p.place(t.from, t.to), t.text, family))
		return
	}
	a.Subject = p.readOperand(family)
	switch verb := p.readVerb(a, family); verb {
	case "temporary":
		p.unexpected(p.peek(), "folder temporary has no path, because dale chooses one")
	case "glob":
		a.Argument = p.readOperand(verb)
	case "write", "append":
		a.Argument = p.readAtom(verb)
	case "copy", "move":
		p.readJoint("to", "the new path comes after to")
		a.Argument = p.readOperand("to")
	}
}

// readJoint reads a word that joins two parts of an action, such as to and with.
func (p *parser) readJoint(joint, cause string) {
	if !p.accept(joint) {
		p.missing(joint, cause)
	}
}

// readSubjectName reads the name of the value that text, list, json and version work on.
func (p *parser) readSubjectName(a *Action, family string) {
	t := p.peek()
	if t.is("$") {
		if name, ok := p.readDollarAtom(family).(*Name); ok {
			a.Subject = name
		}
		return
	}
	if t.kind != word {
		p.unexpected(t, family+" works on the name of a value, so give this one a name in the line before")
		return
	}
	if p.isGlued(t.to) {
		to := p.looseEnd(t.to)
		p.fail(diag.New(diag.NotAValue, p.place(t.from, to), p.piece(t.from, to)).
			Because(family + " works on a value, and this is not its name. To read a file, use file read first").Suggest(""))
		return
	}
	p.next()
	a.Subject = &Name{p.node(t.from, t.to), t.text}
}

func (p *parser) readTextAction(a *Action) {
	p.readSubjectName(a, "text")
	if t := p.peek(); t.is("pad") {
		p.readPad(a)
		return
	}
	switch verb := p.readVerb(a, "text"); verb {
	case "contains", "split":
		if t := p.peek(); t.is("/") {
			d := diag.New(diag.PatternInContains, p.place(t.from, max(t.to, p.patternEnd(t.from)+1)), verb)
			if !lang.Arrived(lang.TextMatches) {
				d = d.Because("a pattern goes after text … extract").Suggest("")
			}
			p.fail(d)
		}
		a.Argument = p.readOperand(verb)
	case "find":
		p.readTextOrPattern(a, verb)
	case "replace":
		p.readTextOrPattern(a, verb)
		p.readJoint("with", "the new text comes after with")
		a.With = p.readOperand("with")
	case "extract", "matches":
		p.readOnlyPattern(a, verb)
	}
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
	if t.is("/") {
		a.Pattern = p.readPattern()
		return
	}
	if t.is("'") {
		p.readSingleQuotes(true)
		return
	}
	if t.kind == quoted {
		inside := strings.ReplaceAll(strings.Trim(p.piece(t.from, t.to), `"`), `\\`, `\`)
		p.fail(diag.New(diag.PatternNeeded, p.place(t.from, t.to), verb, inOtherQuotes(inside, true)))
		return
	}
	at := p.place(t.from, t.to)
	if t.kind == end {
		at = a.Verb
	}
	p.fail(diag.New(diag.PatternNeeded, at, verb).Because("a pattern goes between / and /"))
}

func (p *parser) readPad(a *Action) {
	pad := p.next()
	a.Verb = p.place(pad.from, pad.to)
	t := p.peek()
	if !t.is("left", "right") {
		at := p.place(t.from, t.to)
		if t.kind == end {
			at = a.Verb
		}
		p.fail(diag.New(diag.PadSide, at))
		return
	}
	p.next()
	a.Form = lang.Form("text pad " + t.text)
	a.Argument = p.readTerm(t.text)
	p.readJoint("with", "the character that fills the space comes after with")
	a.With = p.readOnlyText("with", "")
}

func (p *parser) readListAction(a *Action) {
	p.readSubjectName(a, "list")
	switch verb := p.readVerb(a, "list"); verb {
	case "item":
		a.Argument = p.readTerm(verb)
	case "join":
		if t := p.peek(); t.kind == end || t.is("{") {
			p.fail(diag.New(diag.NoSeparator, a.Verb))
		}
		a.Argument = p.readOperand(verb)
	case "contains", "add":
		a.Argument = p.readAtom(verb)
	}
}

func (p *parser) readJSONAction(a *Action, rule elseRule) {
	second := p.look(1)
	isVerb := slices.Contains(lang.Verbs("json"), p.look(2).text)
	if p.peek().is("file") && (second.kind == quoted || second.kind == word && (isVerb || p.isGlued(second.to))) {
		p.next()
		a.FromFile, a.Subject = true, p.readOperand("file")
	} else {
		p.readSubjectName(a, "json")
	}

	const pathCause = "the path of the field comes in quotes"
	switch verb := p.readVerb(a, "json"); verb {
	case "get":
		a.Path = p.readOnlyText(verb, pathCause)
		p.readWhere(a, rule)
		p.readElse(a, rule)
	case "keys":
		if p.peek().kind == quoted {
			a.Path = p.readText()
		}
		p.readWhere(a, rule)
		p.readElse(a, rule)
	case "set":
		a.Path = p.readOnlyText(verb, pathCause)
		p.readJoint("to", "the new value comes after to")
		a.Argument = p.readAtom("to")
	case "add":
		a.Argument = p.readAtom(verb)
		p.readJoint("to", "the path of the list comes after to")
		a.Path = p.readOnlyText("to", pathCause)
	case "remove":
		a.Path = p.readOnlyText(verb, pathCause)
	}
}

func (p *parser) readWhere(a *Action, rule elseRule) {
	t := p.peek()
	if !t.is("where") {
		return
	}
	if rule != elseOfAction {
		p.fail(diag.New(diag.NameFirst, p.place(t.from, t.to), t.text))
	}
	p.next()
	a.Where = p.readWhereQuestion()
}

func (p *parser) readElse(a *Action, rule elseRule) {
	t := p.peek()
	if !t.is("else") || rule == elseOfValue {
		return
	}
	if rule == elseOfNobody {
		p.fail(diag.New(diag.NameFirst, p.place(t.from, t.to), t.text))
	}
	p.next()
	a.Else = p.readAtom("else")
}

var versionParts = []string{"major", "minor", "patch", "prerelease", "release"}

func (p *parser) readVersionAction(a *Action, rule elseRule) {
	p.readSubjectName(a, "version")
	switch verb := p.readVerb(a, "version"); verb {
	case "major", "minor", "patch", "prerelease":
		a.Form, a.Part = lang.VersionPart, verb
	case "latest":
		if p.accept("with") {
			p.readJoint("prerelease", "the only form is with prerelease")
			a.Prerelease = true
		}
		p.readElse(a, rule)
	case "bump":
		t := p.peek()
		if !t.is(versionParts...) {
			p.unexpectedOrMissing("the part of the version", "bump has "+strings.Join(versionParts, ", "))
			return
		}
		p.next()
		a.Part = t.text
		if p.accept("with") {
			a.With = p.readOnlyText("with", "")
		}
	}
}
