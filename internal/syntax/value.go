package syntax

import (
	"slices"
	"strconv"
	"strings"

	"github.com/is-equal/dale/internal/diag"
	"github.com/is-equal/dale/internal/lang"
)

var otherWords = map[string]string{"true": "yes", "false": "no", "null": "nil"}

// readAtom reads a written value or a name. before is the word that the value comes after, for the messages.
func (p *parser) readAtom(before string) Expr {
	t := p.peek()
	switch t.kind {
	case quoted:
		return p.readText()
	case number:
		return p.readNumber()
	case version:
		if isSum(t.text) {
			p.unexpected(t, "a calculation has a space on each side of its sign")
			return nil
		}
		p.next()
		p.arrives(lang.VersionType, t.from, t.to)
		return &Version{Node: p.node(t.from, t.to), Raw: t.text}
	case badNumber:
		p.failNumber(t)
		return nil
	case wildcard:
		p.unexpected(t, t.text+" goes only after is")
		return nil
	case duration:
		p.unexpected(t, "a time goes only after timeout and interval")
		return nil
	case word:
		return p.readWordAtom(before)
	case end:
		p.missing("the value", "a value comes after "+before)
		return nil
	}
	return p.readSignAtom(before)
}

// isSum tells whether a text such as 1+2 is a calculation, although it also has the form of a version.
func isSum(text string) bool {
	return !strings.ContainsFunc(text, func(r rune) bool { return !isDigit(r) && r != '+' && r != '-' })
}

func (p *parser) readNumber() *Number {
	t := p.next()
	p.arrives(lang.Number, t.from, t.to)
	value, err := strconv.ParseInt(t.text, 10, 64)
	if err != nil {
		p.report(diag.New(diag.TooBig, p.place(t.from, t.to)))
	}
	return &Number{Node: p.node(t.from, t.to), Value: value, Raw: t.text}
}

var byteUnits = map[string]string{"KB": "000", "MB": "000000", "GB": "000000000", "TB": "000000000000"}

func (p *parser) failNumber(t token) {
	d := diag.New(diag.NotANumberHere, p.place(t.from, t.to), p.piece(t.from, t.to)).Because("")
	digits := strings.TrimRight(t.text, "KMGTB")
	if zeros, ok := byteUnits[strings.TrimPrefix(t.text, digits)]; ok && !strings.Contains(digits, ".") {
		d = d.Because("size counts bytes").Suggest(digits + zeros)
	}
	if strings.Contains(t.text, "..") {
		d = d.Because("a count has the word to, as in 1 to 5")
	}
	p.fail(d)
}

func (p *parser) readWordAtom(before string) Expr {
	t := p.peek()
	if p.isGlued(t.to) {
		p.failLoose(t)
		return nil
	}
	node := p.node(t.from, t.to)
	if correct, ok := otherWords[t.text]; ok {
		p.next()
		p.report(diag.New(diag.OtherWord, node.At, t.text, correct))
		return &Name{Node: node, Name: t.text}
	}
	if t.is("yes", "no") {
		p.next()
		return &YesNo{Node: node, Value: t.text == "yes"}
	}
	if t.is("nil") {
		p.next()
		p.arrives(lang.Nil, t.from, t.to)
		return &Nil{node}
	}
	if lang.IsReserved(t.text) {
		p.unexpected(t, "a value comes after "+before)
		return nil
	}
	p.next()
	return &Name{Node: node, Name: t.text}
}

// failLoose reports a piece with no quotes, such as notes.txt or my-app:latest.
func (p *parser) failLoose(t token) {
	to := p.looseEnd(t.to)
	at, piece := p.place(t.from, to), p.piece(t.from, to)
	if strings.ContainsRune("+*%^", p.at(t.to)) {
		p.fail(diag.New(diag.NotExpected, at, piece).Because("a calculation has a space on each side of its sign"))
		return
	}
	if p.at(t.to) == ':' {
		p.fail(diag.New(diag.TextNeedsQuotes, at, t.text, `"`+piece+`"`))
		return
	}
	p.fail(diag.New(diag.NotAValue, at, piece))
}

func (p *parser) readSignAtom(before string) Expr {
	t := p.peek()
	switch t.text {
	case "[":
		return p.readList()
	case "'":
		return p.readSingleQuotes(false)
	case "$":
		return p.readDollarAtom(before)
	case "/", ".", "~":
		to := p.looseEnd(t.from)
		p.fail(diag.New(diag.NotAValue, p.place(t.from, to), p.piece(t.from, to)))
		return nil
	case "`":
		p.fail(diag.New(diag.ShellSign, p.place(t.from, t.to), t.text).
			Because("there is no shell here, and run calls the program").Suggest(shellSigns[t.text]))
		return nil
	case "-":
		p.unexpected(t, "the smallest number is 0")
		return nil
	}
	p.unexpected(t, "a value comes after "+before)
	return nil
}

// readDollarAtom reads ${name} where a plain name goes.
func (p *parser) readDollarAtom(before string) Expr {
	p.cross()
	at := p.pos
	d := p.dollar(p.text[at:p.lineEnd(at)], at)
	if d.length == 0 {
		p.unexpected(p.peek(), "a value comes after "+before)
		return nil
	}
	p.pos += d.length
	if d.name == nil {
		p.broken = true
		return nil
	}
	if !isAnyName(before) {
		p.report(diag.New(diag.NotExpected, d.name.At, "${ }").Because("a value has its plain name here").Suggest(d.name.Name))
		return d.name
	}
	p.report(diag.New(diag.NoBracesHere, d.name.At, before, d.name.Name))
	return d.name
}

func (p *parser) readList() *List {
	open := p.next()
	var items []Expr
	for !p.broken && !p.accept("]") {
		if t := p.peek(); t.is("[") {
			p.unexpected(t, "a list does not have another list")
		}
		if t := p.peek(); t.kind == end {
			p.missing("]", `a list is one line. A \ at the end of a line joins the next one`)
		}
		items = append(items, p.readAtom("["))
		t := p.peek()
		if t.kind == end || t.is("]") {
			continue
		}
		if !p.accept(",") {
			p.unexpected(t, "a comma separates two items")
		}
		if t := p.peek(); t.is("]") {
			p.unexpected(t, "no comma comes after the last item")
		}
	}
	return &List{Node: p.node(open.from, p.pos), Items: items}
}

// readOperand reads a text or the name of a value, such as a path or the piece to look for.
func (p *parser) readOperand(before string) Expr {
	t := p.peek()
	if t.kind == quoted || t.kind == word || t.kind == end || t.is("'", "$", "/", ".", "~") {
		return p.readAtom(before)
	}
	p.unexpected(t, "a text or the name of a value comes after "+before)
	return nil
}

// readTerm reads a number or the name of one.
func (p *parser) readTerm(before string) Expr {
	t := p.peek()
	if t.kind == number || t.kind == badNumber || t.kind == word || t.kind == end || t.is("$") {
		return p.readAtom(before)
	}
	p.unexpected(t, "a number comes after "+before)
	return nil
}

// readOnlyText reads a text, where not even the name of a value goes.
func (p *parser) readOnlyText(before, cause string) *Text {
	t := p.peek()
	switch {
	case t.kind == quoted:
		return p.readText()
	case t.is("'"):
		return p.readSingleQuotes(false)
	case t.kind == end:
		p.fail(diag.New(diag.NoText, p.place(max(p.pos-len(before), 0), p.pos), before).Because(cause))
		return nil
	case t.kind != word:
		p.unexpected(t, "a text goes in quotes after "+before)
		return nil
	}
	p.failUnquoted(t, p.looseEnd(t.to))
	return nil
}

func (p *parser) failUnquoted(first token, to int) {
	p.fail(diag.New(diag.TextNeedsQuotes, p.place(first.from, to), first.text, `"`+p.piece(first.from, to)+`"`))
}

var mathSigns = []string{"+", "-", "*", "/", "%", "^"}

// readMath reads the sign and the second term of a calculation, if the next piece is a sign.
func (p *parser) readMath(left Expr, from int) Expr {
	t := p.peek()
	if !t.is(mathSigns...) {
		return left
	}
	if !p.isGap(t.to) {
		p.unexpected(t, "a calculation has a space on each side of its sign")
		return left
	}
	p.next()
	form := lang.Math
	if t.is("%", "^") {
		form = lang.MathRest
	}
	p.arrives(form, t.from, t.to)
	right := p.readAtom(t.text)
	if next := p.peek(); next.is(mathSigns...) {
		p.unexpected(next, "a line has one calculation")
	}
	return &Math{Node: p.node(from, p.pos), Left: left, Op: t.text, OpAt: p.place(t.from, t.to), Right: right}
}

// readValueOf reads the right side of an =. name is the value that the line gives.
func (p *parser) readValueOf(name string) Expr {
	t, second := p.peek(), p.look(1)
	if t.is("run", "in") {
		return p.readCapture()
	}
	if t.is("quiet") && second.is("run") {
		p.unexpected(t, "the output goes to "+name+", so nothing of it appears")
		return nil
	}
	if t.is("json") && second.is("{") {
		p.next()
		p.arrives(lang.NewJSON, t.from, t.to)
		return p.readNewJSON(t.from)
	}
	if p.isTemporaryFolder() {
		return p.readTemporaryFolder()
	}
	if p.isAction() {
		return p.onlyAnswer(p.readAction(elseOfAction))
	}
	value := p.readAtom("=")
	if p.peek().is("if") {
		return p.readConditional(name, value, t.from)
	}
	value = p.readMath(value, t.from)
	p.checkLeftover(value, t)
	return value
}

// onlyAnswer refuses an action that changes something where a value goes.
func (p *parser) onlyAnswer(action *Action) *Action {
	if !p.broken && lang.Changes(action.Form) {
		_, verb, _ := strings.Cut(string(action.Form), " ")
		p.fail(diag.New(diag.NotExpected, action.Verb, verb).Because(verb + " gives back no value"))
	}
	return action
}

func (p *parser) isTemporaryFolder() bool {
	return p.peek().is("folder") && p.look(1).is("temporary") && p.look(2).kind == end
}

func (p *parser) readTemporaryFolder() *TemporaryFolder {
	folder := p.next()
	p.next()
	p.arrives(lang.TemporaryFolder, folder.from, p.pos)
	p.refuseAtTop(folder)
	return &TemporaryFolder{p.node(folder.from, p.pos)}
}

// refuseAtTop reports a word that uses the computer outside a task or a function.
func (p *parser) refuseAtTop(t token) {
	if p.atTop {
		p.report(diag.New(diag.RunAtTop, p.place(t.from, t.to), t.text))
	}
}

// checkLeftover explains a word that comes after a whole value.
func (p *parser) checkLeftover(value Expr, first token) {
	t := p.peek()
	if _, isName := value.(*Name); !isName || t.kind == end || t.kind == sign || p.missesFamily(first) {
		return
	}
	if first.is("env") {
		p.unexpected(t, "a variable has its line, as in env "+t.text+": text, and then only its name")
		return
	}
	p.fail(diag.New(diag.ProgramAsValue, p.place(first.from, first.to), first.text))
}

// verbFamily has the family of a verb that a person writes right after the name of a value.
var verbFamily = map[string]string{
	"size": "list", "item": "list", "join": "list", "contains": "list", "sort": "list", "add": "list",
	"lines": "text", "split": "text", "find": "text", "extract": "text", "matches": "text", "replace": "text",
	"upper": "text", "lower": "text", "trim": "text", "floor": "text", "pad": "text",
	"get": "json", "keys": "json", "bump": "version", "latest": "version", "read": "file", "sha256": "file",
	"exists": "file",
}

var verbsAlone = []string{"size", "sort", "lines", "upper", "lower", "trim", "floor", "keys", "latest", "read", "sha256", "exists"}

// missesFamily reports a verb after a plain name, such as files size.
func (p *parser) missesFamily(name token) bool {
	verb := p.scan(name.to)
	family := verbFamily[verb.text]
	if p.broken || verb.kind != word || family == "" {
		return false
	}
	if verb.is("exists") && strings.ToUpper(name.text) == name.text {
		family = "env"
	}
	to := verb.to
	if !slices.Contains(verbsAlone, verb.text) {
		to = p.scan(verb.to).to
	}
	p.fail(diag.New(diag.NeedsFamily, p.place(name.from, name.to), verb.text, family, name.text).
		Suggest(family + " " + p.piece(name.from, to)))
	return true
}

func (p *parser) readConditional(name string, then Expr, from int) Expr {
	at := p.next()
	question := p.readQuestion(elseOfValue)
	if !p.accept("else") {
		if t := p.peek(); t.kind != end {
			p.unexpected(t, "else and the other value come after the question")
		}
		p.fail(diag.New(diag.NoElse, p.place(at.from, at.to), name))
	}
	return &Conditional{Then: then, Question: question, Else: p.readAtom("else"), Node: p.node(from, p.pos)}
}

// readCapture reads a run that gives a value.
func (p *parser) readCapture() Expr {
	from := p.peek().from
	folder := p.readInFolder()
	run := p.peek()
	if !p.accept("run") {
		p.unexpectedOrMissing("run", "run comes after in and its folder")
	}
	p.refuseAtTop(run)
	capture := &Capture{Command: Command{Folder: folder, Words: p.readCommand(run)}}
	capture.Node = p.commandNode(from, capture.Words)
	if p.hasBlock() {
		o := p.openBlock(from, "")
		capture.Timeout = p.readSettings(o, "a run after =", []string{"timeout"}, false).timeout
	}
	return capture
}

func (p *parser) readInFolder() Expr {
	if !p.accept("in") {
		return nil
	}
	return p.readOperand("in")
}

func (p *parser) readNewJSON(from int) *NewJSON {
	object := &NewJSON{Node: p.node(from, p.pos)}
	o := p.openBlock(from, "")
	object.End = p.readLines(o, func() {
		if field, ok := p.readField(); ok {
			object.Fields = append(object.Fields, field)
		}
	})
	return object
}

func (p *parser) readField() (field Field, ok bool) {
	key := p.peek()
	switch key.kind {
	case quoted:
		field.Key = *p.readText()
	case word:
		p.next()
		node := p.node(key.from, key.to)
		field.Key = Text{Node: node, Parts: []Part{{Node: node, Text: key.text}}, Raw: key.text}
	default:
		p.unexpected(key, "a field of json is name = value")
	}
	field.Node = field.Key.Node
	if p.hasBlock() {
		field.Object = p.readNewJSON(key.from)
		return field, p.endLine()
	}
	if t := p.peek(); t.is(":") {
		p.fail(diag.New(diag.JSONColon, p.place(t.from, t.to)))
	}
	if !p.accept("=") {
		p.unexpectedOrMissing("=", "a field of json is name = value")
	}
	if at := p.peek(); p.isAction() || at.is("run") {
		p.unexpected(at, "a field takes a value, so give the answer a name before json")
	}
	field.Value = p.readAtom("=")
	return field, p.endLine()
}

var baseTypes = map[string]Kind{
	"text": TextType, "number": NumberType, "version": VersionType, "secret": SecretType, "json": JSONType,
}

var typeForms = map[Kind]lang.Form{NumberType: lang.Number, VersionType: lang.VersionType, JSONType: lang.JSONType}

func (p *parser) readType(name string) Type {
	t := p.peek()
	if t.kind == end {
		p.fail(diag.New(diag.NoType, p.place(p.pos-1, p.pos), name))
	}
	if t.is("=") {
		p.fail(diag.New(diag.NoType, p.place(t.from, t.to), name))
	}
	if t.is("list") && !p.look(1).is("or") {
		return p.readListType()
	}
	if t.is("yes") {
		return p.readYesNoType()
	}
	if t.kind == quoted {
		option := strings.Trim(p.piece(t.from, t.to), `"`)
		p.fail(diag.New(diag.ChoiceQuotes, p.place(t.from, t.to), option).Suggest(option))
	}
	if t.kind != word {
		p.unexpected(t, "a type or a choice comes after :")
		return Type{Kind: UnknownType}
	}
	p.next()
	options := []Name{{p.node(t.from, t.to), t.text}}
	if p.peek().is("or") {
		return p.readChoice(options)
	}
	if next := p.look(1); p.peek().is(",") && next.kind == word {
		p.fail(diag.New(diag.NotExpected, p.place(next.from, next.to), next.text).Because("choices are separated by or"))
	}
	kind, known := baseTypes[t.text]
	if !known {
		return Type{Node: p.node(t.from, t.to), Kind: UnknownType, Options: options}
	}
	p.arrives(typeForms[kind], t.from, t.to)
	return Type{Node: p.node(t.from, t.to), Kind: kind}
}

func (p *parser) readListType() Type {
	list := p.next()
	hasOf := p.accept("of")
	if t := p.peek(); !hasOf || t.kind == end || t.is("=") {
		p.fail(diag.New(diag.ListNoType, p.place(list.from, list.to)))
	}
	if t := p.peek(); t.is("list") {
		p.unexpected(t, "a list does not have another list")
	}
	item := p.readType("list")
	if item.Kind == ChoiceType {
		p.fail(diag.New(diag.NotExpected, item.At, "a choice").Because("the items of a list have a type, such as text"))
	}
	item.Node, item.List = p.node(list.from, p.pos), true
	return item
}

func (p *parser) readYesNoType() Type {
	from := p.next().from
	if !p.accept("or") || !p.accept("no") {
		p.unexpectedOrMissing("or no", "the type is written yes or no")
	}
	return Type{Node: p.node(from, p.pos), Kind: YesNoType}
}

func (p *parser) readChoice(options []Name) Type {
	for p.accept("or") {
		t := p.peek()
		if t.kind != word {
			p.unexpectedOrMissing("a choice", "a choice is a word that starts with a letter, with no quotes")
		}
		p.next()
		options = append(options, Name{p.node(t.from, t.to), t.text})
	}
	at := options[0].At
	if last := options[len(options)-1].At; last.Line == at.Line {
		at.Width = last.Column + last.Width - at.Column
	}
	return Type{Node: Node{at}, Kind: ChoiceType, Options: options}
}
