package syntax

import (
	"slices"
	"strconv"
	"strings"

	"github.com/is-equal/dale/internal/diagnostic"
)

// otherWords has the values of other languages. The key has only small letters.
var otherWords = map[string]string{"true": "yes", "false": "no", "null": "nil", "none": "nil", "undefined": "nil"}

// otherWord gives the word of dale for True or null. A name such as none is free, but None is no name.
func otherWord(text string) string {
	if text == "none" || text == "undefined" {
		return ""
	}
	return otherWords[strings.ToLower(text)]
}

// readAtom reads a written value or a name. before is the word that the value comes after, for the messages.
func (p *parser) readAtom(before string) Expr {
	t := p.peek()
	cause := "a value comes after " + before
	switch t.kind {
	case quoted:
		return p.readText()
	case number:
		return p.readNumber()
	case version:
		if !isSum(t.text) {
			p.next()
			p.arrivesInText(FormVersionType, t)
			return &Version{Node: p.nodeOf(t), Raw: t.text}
		}
		cause = spacesInMath
	case badNumber:
		p.failNumber(t)
	case wildcard:
		cause = t.text + " goes only after is"
	case duration:
		cause = "a time goes only after timeout and interval"
	case word:
		return p.readWordAtom(cause)
	case sign:
		return p.readSignAtom(before, cause)
	}
	p.unexpectedOrMissing("the value", cause)
	return nil
}

var spacesInMath = Advice("a calculation has a space on each side of its sign", FormMath)

// arrivesInText reports a number or a version, which a text can replace in this version if nothing calculates with it.
func (p *parser) arrivesInText(form Form, t token) {
	known := len(p.diagnostics)
	p.arrives(form, p.placeOf(t))
	next := p.peek()
	if len(p.diagnostics) == known || !(next.kind == end || next.is("{", "if", "else", "default", "and", "or")) {
		return
	}
	p.diagnostics[known] = p.diagnostics[known].Suggest(`"` + t.text + `"`)
}

// isSum tells whether a text such as 1+2 is a calculation, although it also has the form of a version.
func isSum(text string) bool {
	return !strings.ContainsFunc(text, func(r rune) bool { return !isDigit(r) && r != '+' && r != '-' })
}

func (p *parser) readNumber() *Number {
	t := p.next()
	p.arrivesInText(FormNumber, t)
	value, err := strconv.ParseInt(t.text, 10, 64)
	if err != nil {
		p.report(diagnostic.New(diagnostic.TooBig, p.placeOf(t)))
	}
	return &Number{Node: p.nodeOf(t), Value: value, Raw: t.text}
}

var byteUnits = map[string]string{"KB": "000", "MB": "000000", "GB": "000000000", "TB": "000000000000"}

func (p *parser) failNumber(t token) {
	d := diagnostic.New(diagnostic.NotANumberHere, p.placeOf(t), p.piece(t.from, t.to)).Because("")
	digits := strings.TrimRight(t.text, "KMGTB")
	if zeros, ok := byteUnits[strings.TrimPrefix(t.text, digits)]; ok && !strings.Contains(digits, ".") {
		d = d.Because("size counts bytes").Suggest(digits + zeros)
	}
	if strings.Contains(t.text, "..") {
		d = d.Because(Advice("a count has the word to, as in 1 to 5", FormRange))
	}
	p.fail(d)
}

// readWordAtom reads a word as a value. cause says what goes here, for a word that is not one.
func (p *parser) readWordAtom(cause string) Expr {
	t := p.peek()
	if p.isGlued(t.to) {
		p.failLoose(t)
		return nil
	}
	name, correct := p.nameOf(t), otherWord(t.text)
	switch {
	case p.isOption(t) && !t.is("yes", "no", "nil"): // these stay values, because a question about another name can have them
		p.next()
		return &name
	case correct != "":
		p.next()
		d := diagnostic.New(diagnostic.OtherWord, name.At, t.text, correct)
		if correct == "nil" && !Arrived(FormNil) {
			d = d.Because(Advice("a value that can be missing is nil", FormNil)).Suggest("")
		}
		p.report(d)
		return &name
	case t.is("yes", "no"):
		p.next()
		return &YesNo{name.Node, t.text == "yes"}
	case t.is("nil"):
		p.next()
		p.arrives(FormNil, name.At)
		return &Nil{name.Node}
	case t.is(joints...):
		p.unexpected(t, cause)
		return nil
	}
	p.next()
	return &name
}

// isOption tells whether a choice that this line can use has the word, which can also be a word of dale, such as run.
// Only the types know whether the place takes the option.
func (p *parser) isOption(t token) bool {
	return t.kind == word && (p.options[0][t.text] || p.options[p.scope][t.text])
}

// isWholeOption tells whether an option is all of the value, so that it does not start a command or an action.
func (p *parser) isWholeOption() bool {
	after := p.look(1)
	return p.isOption(p.peek()) && (after.kind == end || after.is("if"))
}

// failLoose reports a piece with no quotes, such as notes.txt or my-app:latest.
func (p *parser) failLoose(t token) {
	to := p.looseEnd(t.to)
	piece := p.piece(t.from, to)
	d := diagnostic.New(diagnostic.NotAValue, p.place(t.from, to), piece)
	name, isEnv := strings.CutPrefix(piece, "env.")
	switch {
	case strings.ContainsRune("+*%^", p.at(t.to)):
		d = diagnostic.New(diagnostic.NotExpected, d.Place, piece).Because(spacesInMath)
	case p.at(t.to) == ':':
		d = diagnostic.New(diagnostic.TextNeedsQuotes, d.Place, t.text, `"`+piece+`"`)
	case t.text[0] == '@':
		d = d.Suggest(`"${` + t.text + "}" + strings.TrimPrefix(piece, t.text) + `"`)
	case isEnv:
		d = d.Because("the line env " + name + ": text reads the variable, and then its value is " + name).Suggest("")
	}
	p.fail(d)
}

func (p *parser) readSignAtom(before, cause string) Expr {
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
		p.fail(diagnostic.New(diagnostic.NotAValue, p.place(t.from, to), p.piece(t.from, to)))
	case "`":
		to := t.to
		for !p.isEnd(to) && p.at(to) != '`' {
			to++
		}
		p.failCapture(p.placeOf(t), t.text, p.piece(t.to, to))
	case "-":
		cause = "the smallest number is 0"
	}
	p.unexpected(t, cause)
	return nil
}

// failCapture reports $(ls) or `ls` in the place of a value.
func (p *parser) failCapture(at diagnostic.Place, sign, command string) {
	p.fail(diagnostic.New(diagnostic.ShellSign, at, sign).
		Because("name = run … keeps the output of a program").Suggest("run " + strings.TrimSpace(command)))
}

// readDollarAtom reads ${name} where a plain name goes.
func (p *parser) readDollarAtom(before string) Expr {
	p.cross()
	at, names := p.pos, len(p.shellNames)
	if before == "=" && p.at(at+1) == '(' {
		length := closing(p.text[at:], '(', ')')
		p.failCapture(p.place(at, at+length), "$( )", strings.TrimSuffix(p.piece(at+2, at+length), ")"))
		return nil
	}
	d := p.dollar(p.text[at:], at, asPlainValue)
	if len(p.shellNames) > names {
		p.shellNames[names].plain = true
	}
	if d.length == 0 {
		p.unexpected(p.peek(), "a value comes after "+before)
		return nil
	}
	p.pos += d.length
	if d.name == nil {
		p.broken = true
		return nil
	}
	p.failBraces(d.name, before)
	return d.name
}

func (p *parser) failBraces(name *Name, before string) {
	switch {
	case before == "for":
		p.report(diagnostic.New(diagnostic.NoBracesHere, name.At, "name", before, name.Name))
	case isAnyName(before):
		p.report(diagnostic.New(diagnostic.NoBracesHere, name.At, "value", before, name.Name))
	default:
		p.report(diagnostic.New(diagnostic.NotExpected, name.At, "${ }").Because("a value has its plain name here").Suggest(name.Name))
	}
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
	if t.kind != quoted && t.kind != word && t.kind != end && !t.is("'", "$", "/", ".", "~") {
		p.unexpected(t, "a text or the name of a value comes after "+before)
	}
	return p.readAtom(before)
}

// readTerm reads a number or the name of one.
func (p *parser) readTerm(before string) Expr {
	t := p.peek()
	if t.kind != number && t.kind != badNumber && t.kind != word && t.kind != end && !t.is("$") {
		p.unexpected(t, "a number comes after "+before)
	}
	return p.readAtom(before)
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
		p.fail(diagnostic.New(diagnostic.NoText, p.place(max(p.pos-len(before), 0), p.pos), before).Because(cause))
	case t.kind == word:
		p.failUnquoted(t, p.looseEnd(t.to))
	default:
		p.unexpected(t, "a text goes in quotes after "+before)
	}
	return nil
}

func (p *parser) failUnquoted(first token, to int) {
	if first.to == to && p.kindOf(first.text) != 0 {
		p.fail(diagnostic.New(diagnostic.TextNeedsQuotes, p.place(first.from, to)).
			Because(first.text + " is a value, and in a text a value is ${" + first.text + "}").
			Suggest(`"${` + first.text + `}"`))
		return
	}
	p.fail(diagnostic.New(diagnostic.TextNeedsQuotes, p.place(first.from, to), first.text, `"`+p.piece(first.from, to)+`"`))
}

var mathSigns = []string{"+", "-", "*", "/", "%", "^"}

// readMath reads the sign and the second term of a calculation, if the next piece is a sign.
func (p *parser) readMath(left Expr, from int) Expr {
	t := p.peek()
	if !t.is(mathSigns...) {
		return left
	}
	if !p.isGap(t.to) {
		p.unexpected(t, spacesInMath)
		return left
	}
	if t.is("+") && p.failJoinedTexts(left, from) {
		return left
	}
	p.next()
	form := FormMath
	if t.is("%", "^") {
		form = FormMathRest
	}
	p.arrives(form, p.placeOf(t))
	right := p.readAtom(t.text)
	if next := p.peek(); next.is(mathSigns...) {
		p.unexpected(next, Advice("a line has one calculation", FormMath))
	}
	return &Math{Node: p.node(from, p.pos), Left: left, Op: t.text, OpAt: p.placeOf(t), Right: right}
}

// failJoinedTexts reports "a" + b or "a", b. A text has its values inside. It gives false if no side is a text or a
// list.
func (p *parser) failJoinedTexts(left Expr, from int) bool {
	sign, to := p.peek(), 0
	first, second := p.kindIn(left), valueKind(0)
	joined, whole := insideText(left)
	p.lookAhead(func() {
		next := p.next()
		right := p.readAtom(next.text)
		second = p.kindIn(right)
		for whole && right != nil {
			between := ""
			if next.is(",") {
				between = " "
			}
			piece, ok := insideText(right)
			joined, whole = joined+between+piece, ok
			if next = p.peek(); !next.is("+", ",") {
				break
			}
			p.next()
			right = p.readAtom(next.text)
		}
		whole = whole && right != nil && p.peek().kind == end
		to = p.pos
	})
	if first == listValue || second == listValue {
		p.fail(diagnostic.New(diagnostic.NotExpected, p.placeOf(sign), sign.text).
			Because("a + does not join lists. A list gets an item with list name add"))
		return true
	}
	if first != textValue || second != textValue && second != someValue {
		return false
	}
	d := diagnostic.New(diagnostic.NotExpected, p.place(from, to), sign.text).
		Because("one text has all the pieces, and a value goes inside it with ${ }")
	if whole {
		d = d.Suggest(`"` + joined + `"`)
	}
	p.fail(d)
	return true
}

func insideText(e Expr) (text string, ok bool) {
	// Any other value needs a name before it goes inside a text.
	//exhaustive:ignore
	switch e := e.(type) {
	case *Text:
		if !e.Long && len(e.Raw) > 1 {
			return e.Raw[1 : len(e.Raw)-1], true
		}
	case *Name:
		return "${" + e.Name + "}", true
	}
	return "", false
}

// readValueOf reads the right side of an =. name is the value that the line gives.
func (p *parser) readValueOf(name string) Expr {
	t, second := p.peek(), p.look(1)
	if p.isUnreadValue() {
		p.leaveOut(t)
		return nil
	}
	if t.is("run", "in") && !p.isWholeOption() {
		return p.readCapture()
	}
	if t.is("quiet") && second.is("run") {
		p.unexpected(t, "the output goes to "+name+", so nothing of it appears")
	}
	if t.is("json") && second.is("{") {
		p.next()
		p.arrives(FormNewJSON, p.placeOf(t))
		return p.readNewJSON(t.from)
	}
	if p.isTemporaryFolder() {
		return p.readTemporaryFolder()
	}
	if p.isAction() {
		return p.onlyAnswer(p.readAction(asValue))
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
	if !p.broken && Changes(action.Form) {
		_, verb, _ := strings.Cut(string(action.Form), " ")
		p.fail(diagnostic.New(diagnostic.NotExpected, action.Verb, verb).Because(verb + " gives back no value"))
	}
	return action
}

func (p *parser) isTemporaryFolder() bool {
	return p.peek().is("folder") && p.look(1).is("temporary") && p.look(2).kind == end
}

func (p *parser) readTemporaryFolder() *TemporaryFolder {
	folder := p.next()
	p.next()
	p.arrives(FormTemporaryFolder, p.place(folder.from, p.pos))
	p.refuseAtTop(folder)
	return &TemporaryFolder{p.node(folder.from, p.pos)}
}

// refuseAtTop reports a word that uses the computer outside a task or a function.
func (p *parser) refuseAtTop(t token) {
	if p.atTop {
		p.report(diagnostic.New(diagnostic.RunAtTop, p.placeOf(t), t.text))
	}
}

// checkLeftover explains a word that comes after a whole value.
func (p *parser) checkLeftover(value Expr, first token) {
	t := p.peek()
	if _, isName := value.(*Name); !isName || t.kind == end || t.kind == sign || p.missesFamily(first) {
		return
	}
	if first.is("now") {
		p.fail(diagnostic.New(diagnostic.NowForm, p.placeOf(first)).Because(NowForms()))
		return
	}
	if verbFamily[first.text] != "" && t.is("file", "folder", "text", "list", "json") {
		p.fail(diagnostic.New(diagnostic.NotExpected, p.placeOf(first), first.text).
			Because(`an action comes after what it works on, as in file "…" read`))
		return
	}
	if p.kindOf(first.text) != 0 {
		p.unexpected(t, first.text+" is already a whole value")
		return
	}
	if first.is("env") {
		p.unexpected(t, "a variable has its line, as in env "+t.text+": text, and then only its name")
		return
	}
	p.fail(diagnostic.New(diagnostic.ProgramAsValue, p.placeOf(first), first.text))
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
	if verb.is("exists") && name.kind == word && family == "file" && p.kindOf(name.text) == 0 {
		family = "program"
	}
	if verb.is("contains") && p.kindOf(name.text) != listValue && p.kindOf(name.text) != 0 {
		family = "text"
	}
	to := verb.to
	if !slices.Contains(verbsAlone, verb.text) {
		to = p.scan(verb.to).to
	}
	d := diagnostic.New(diagnostic.NeedsFamily, p.placeOf(name), verb.text, family, name.text).
		Suggest(family + " " + p.piece(name.from, to))
	if form := FormOf(family, verb.text); !Arrived(form) {
		d = d.Because(form.Name() + " comes in version " + Since(form).String()).Suggest("")
	}
	p.fail(d)
	return true
}

func (p *parser) readConditional(name string, then Expr, from int) Expr {
	at := p.next()
	question := questions{parser: p, place: asQuestionOfValue}.read()
	if !p.accept("else") {
		if t := p.peek(); t.kind != end {
			p.unexpected(t, "else and the other value come after the question")
		}
		p.fail(diagnostic.New(diagnostic.NoElse, p.placeOf(at), name))
	}
	return &Conditional{Then: then, Question: question, Else: p.readAtom("else"), Node: p.node(from, p.pos)}
}

// captureOwner is the name of a Capture in the messages.
const captureOwner = "a run after ="

// readCapture reads a run that gives a value.
func (p *parser) readCapture() Expr {
	from := p.peek().from
	node, command := p.readInRun()
	return &Capture{node, command, p.readSettings(from, captureOwner, false, "timeout").timeout}
}

func (p *parser) readNewJSON(from int) *NewJSON {
	object := &NewJSON{Node: p.node(from, p.pos)}
	object.End = p.readLines(p.openBlock(from), func() {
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
		if key.text[0] == '@' {
			p.unexpected(key, "a field of json is name = value")
		}
		p.next()
		node := p.nodeOf(key)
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
		p.fail(diagnostic.New(diagnostic.JSONColon, p.placeOf(t)))
	}
	p.expect("=", "a field of json is name = value")
	if at := p.peek(); p.isAction() || at.is("run") {
		p.unexpected(at, "a field takes a value, so give the answer a name before json")
	}
	field.Value = p.readAtom("=")
	return field, p.endLine()
}

var baseTypes = map[string]Kind{
	"text": TextType, "number": NumberType, "version": VersionType, "secret": SecretType, "json": JSONType,
}

var typeForms = map[Kind]Form{NumberType: FormNumber, VersionType: FormVersionType, JSONType: FormJSONType}

// readType reads the type of a name.
func (p *parser) readType(name string) Type {
	t := p.peek()
	switch {
	case t.kind == end:
		p.fail(diagnostic.New(diagnostic.NoType, p.place(p.pos-1, p.pos), name))
	case t.is("="):
		p.fail(diagnostic.New(diagnostic.NoType, p.placeOf(t), name))
	case t.is("list") && !p.look(1).is("or"):
		return p.readListType()
	case t.is("yes"):
		return p.readYesNoType()
	case t.kind == quoted:
		p.failQuotedType(t, name)
	case t.kind == number || t.kind == version || t.kind == badNumber:
		p.unexpected(t, choiceForm)
	case t.kind != word:
		p.unexpected(t, "a type or a choice comes after :")
	}
	p.next()
	node, options := p.nodeOf(t), []Name{p.nameOf(t)}
	next := p.peek()
	if next.is("or") {
		return p.readChoice(options)
	}
	if next.is("[") {
		p.unexpected(next, "a list is written as list of TYPE")
	}
	if next.is(",", "|", "/") && p.look(1).kind == word {
		p.failChoiceSigns(t.from, next)
	}
	kind, known := baseTypes[t.text]
	if !known {
		return Type{Node: node, Kind: UnknownType, Options: options}
	}
	p.arrives(typeForms[kind], node.At)
	return Type{Node: node, Kind: kind}
}

// failChoiceSigns reports a, b or a | b as a type. from is where the first choice starts.
func (p *parser) failChoiceSigns(from int, sign token) {
	to := sign.from
	for next := sign; next.is(sign.text) && p.scan(next.to).kind == word; next = p.scan(to) {
		to = p.scan(next.to).to
	}
	all := strings.Join(strings.Fields(strings.ReplaceAll(p.piece(from, to), sign.text, " or ")), " ")
	p.fail(diagnostic.New(diagnostic.ChoiceComma, p.place(from, to)).Suggest(all))
}

const choiceForm = "a choice is a word that starts with a letter, such as v18"

// failQuotedType reports "a" or "b" as a type, or a value that comes right after the :.
func (p *parser) failQuotedType(t token, name string) {
	option := strings.Trim(t.text, `"`)
	if !p.look(1).is("or", ",") {
		cause := "a type comes after :, and a value after =, as in " + name + ": text = " + t.text
		if name == "help" {
			cause = "help has no :, as in help " + t.text
		}
		p.fail(diagnostic.New(diagnostic.NotExpected, p.placeOf(t), t.text).Because(cause))
		return
	}
	var options []string
	to := t.to
	for next := t; next.kind == quoted || next.kind == word || next.is(","); next = p.scan(to) {
		if !next.is("or", ",") {
			options = append(options, strings.Trim(next.text, `"`))
		}
		to = next.to
	}
	d := diagnostic.New(diagnostic.ChoiceQuotes, p.place(t.from, to), option)
	if slices.ContainsFunc(options, func(option string) bool { return !isAnyName(option) }) {
		p.fail(d.Because(choiceForm).Suggest(""))
		return
	}
	p.fail(d.Suggest(strings.Join(options, " or ")))
}

func (p *parser) readListType() Type {
	list := p.next()
	hasOf := p.accept("of")
	if t := p.peek(); !hasOf || t.kind == end || t.is("=") {
		p.fail(diagnostic.New(diagnostic.ListNoType, p.placeOf(list)))
	}
	if t := p.peek(); t.is("list") {
		p.unexpected(t, "a list does not have another list")
	}
	item := p.readType("list")
	if item.Kind == ChoiceType {
		p.fail(diagnostic.New(diagnostic.NotExpected, item.At, "a choice").Because("the items of a list have a type, such as text"))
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
		if t.kind != word || t.text[0] == '@' {
			p.unexpectedOrMissing("a choice", choiceForm)
		}
		p.next()
		options = append(options, p.nameOf(t))
	}
	if p.options[p.scope] == nil {
		p.options[p.scope] = map[string]bool{}
	}
	for _, option := range options {
		p.options[p.scope][option.Name] = true
	}
	at := upTo(options[0].At, options[len(options)-1].At)
	return Type{Node: Node{at}, Kind: ChoiceType, Options: options}
}
