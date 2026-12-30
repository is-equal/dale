package syntax

import (
	"fmt"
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

// optionAt gives the option of a choice that starts after the gap at pos: letters, digits, - and _, and a dot between them.
// ok is false if another sign touches it.
func (p *parser) optionAt(pos int) (option token, ok bool) {
	from := p.gap(pos)
	to := from
	for isNamed(p.at(to)) || to > from && p.at(to) == '.' && isNamed(p.at(to+1)) {
		to++
	}
	return p.token(word, from, to), to > from && p.at(from) != '-' && !p.isGlued(to)
}

// choiceAt is optionAt for the place of a type, where the quotes of an option change nothing.
func (p *parser) choiceAt(pos int) (option token, ok bool) {
	t := p.scan(pos)
	if t.kind != quoted {
		return p.optionAt(pos)
	}
	inside := newParser("", strings.Trim(t.text, `"`))
	option, ok = inside.optionAt(0)
	if ok = ok && `"`+option.text+`"` == t.text; ok {
		t.kind, t.text = word, option.text
	}
	return t, ok
}

// signedChoiceAt is choiceAt for a|b too, whose sign touches the option.
func (p *parser) signedChoiceAt(pos int) (option token, ok bool) {
	option, ok = p.choiceAt(pos)
	return option, ok || option.to > option.from && p.scan(option.to).is(",", "|", "/")
}

// orOption reads a value where an option of a choice can also be. A word that read refuses, such as 3.10 or t3.micro, stays
// in the tree with its error.
func (p *parser) orOption(read func() Expr) Expr {
	option, ok := p.optionAt(p.pos)
	next := p.scan(option.to)
	ends := next.kind == end || next.is("{", "if", "else", "and", "or", ")")
	if !ok || !ends || p.broken || !isDigit(p.at(option.from)) && !strings.Contains(option.text, ".") {
		return read()
	}
	var wrong []diagnostic.Problem
	p.lookAhead(func() {
		before := len(p.diagnostics)
		read()
		wrong = slices.Clone(p.diagnostics[before:])
	})
	if len(wrong) == 0 {
		return read()
	}
	p.cross()
	p.pos = option.to
	return &OptionWord{Node: p.nodeOf(option), Raw: option.text, Wrong: wrong[0]}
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
		d = d.WithCause(diagnostic.Outside(Advice("a count has the word to, as in 1 to 5", FormRange)))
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
	if p.at(t.to) == '[' {
		p.fail(diagnostic.Unexpected(p.place(t.to, t.to+1), "[").
			WithCause(diagnostic.Outside(Advice("list "+t.text+" item 0 gives the first item of a list", ListItem))))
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
			d = d.WithCause(diagnostic.Outside(Advice("a value that can be missing is nil", FormNil))).Suggest("")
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

const filesCause = `the files of a folder are folder "src" glob "*.ts"`

// failLoose reports a piece with no quotes, such as notes.txt or my-app:latest.
func (p *parser) failLoose(t token) {
	to := p.looseEnd(t.to)
	piece := p.piece(t.from, to)
	d := diagnostic.New(diagnostic.NotAValue, p.place(t.from, to), piece)
	if strings.Contains(piece, "*") {
		p.fail(d.WithCause(diagnostic.Outside(filesCause)).Suggest(""))
		return
	}
	if strings.HasPrefix(piece, "@") && strings.HasSuffix(piece, "...") {
		p.fail(d.WithCause(diagnostic.Concat(diagnostic.Say("the ... gives the items of a list to a program, as in run ls ${"), diagnostic.Outside(piece), diagnostic.Say("}"))).Suggest(""))
		return
	}
	name, isEnv := strings.CutPrefix(piece, "env.")
	switch {
	case strings.ContainsRune("+*%^", p.at(t.to)):
		d = diagnostic.New(diagnostic.NotExpected, d.Place, piece).WithCause(diagnostic.Outside(spacesInMath))
	case p.at(t.to) == ':':
		d = diagnostic.New(diagnostic.TextNeedsQuotes, d.Place, t.text, `"`+piece+`"`)
	case t.text[0] == '@':
		d = d.Suggest(`"${` + t.text + "}" + strings.TrimPrefix(piece, t.text) + `"`)
	case isEnv:
		d = d.WithCause(diagnostic.Concat(diagnostic.Say("the line env "), diagnostic.Outside(name), diagnostic.Say(": text reads the variable, and then its value is "), diagnostic.Outside(name))).Suggest("")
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
		p.failCapture(p.placeOf(t), t.text, p.piece(t.to, to), "")
	case "-":
		cause = "the smallest number is 0"
	}
	p.unexpected(t, cause)
	return nil
}

// failCapture reports $(ls) or `ls` in the place of a value. more goes on with its cause.
func (p *parser) failCapture(at diagnostic.Place, sign, command, more string) {
	// $(shell date) is the form of a Makefile.
	suggestion := "run " + strings.TrimPrefix(strings.TrimPrefix(strings.TrimSpace(command), "run "), "shell ")
	if isMakeVariable(command) || strings.HasPrefix(command, "wildcard ") {
		suggestion = ""
	}
	p.fail(diagnostic.New(diagnostic.ShellSign, at, sign).
		WithCause(diagnostic.Concat(diagnostic.Say("name = run … keeps the output of a program"), diagnostic.Outside(more))).Suggest(suggestion))
}

// isMakeVariable tells whether the text in $( ) is a name in capitals, as in $(MAKE) of a Makefile, and so no program.
func isMakeVariable(command string) bool {
	return isAnyName(command) && command == strings.ToUpper(command)
}

// readDollarAtom reads ${name} where a plain name goes.
func (p *parser) readDollarAtom(before string) Expr {
	p.cross()
	at, names := p.pos, len(p.shellNames)
	if before == "=" && p.at(at+1) == '(' {
		length := closing(p.text[at:], '(', ')')
		if p.at(at+2) == '(' {
			p.fail(shellMath(p.place(at, at+length), asPlainValue))
			return nil
		}
		p.failCapture(p.place(at, at+length), "$( )", strings.TrimSuffix(p.piece(at+2, at+length), ")"), plainDollar(asPlainValue))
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
	switch word := grammarWord(before); {
	case word == "for":
		p.report(diagnostic.New(diagnostic.NoBracesHere, name.At, "name", word, name.Name))
	case isAnyName(word):
		p.report(diagnostic.New(diagnostic.NoBracesHere, name.At, "value", word, name.Name))
	default:
		p.report(diagnostic.Unexpected(name.At, "${ }").Because("a value has its plain name here").Suggest(name.Name))
	}
}

// grammarWord gives a word of the tables of the grammar, or "" for another text, because a statement that names a secret
// shows the words of dale and no word of the file.
func grammarWord(text string) string {
	for word, verbs := range starters {
		if word == text {
			return word
		}
		if at := slices.Index(verbs, text); at >= 0 {
			return verbs[at]
		}
	}
	return map[string]string{"to": "to", "with": "with", "left": "left", "right": "right"}[text]
}

// readList reads a list, whose items can be on several lines. The last item can have a comma after it, so that each line is
// the same and a new item changes only its own.
func (p *parser) readList() *List {
	open := p.next()
	var items []Expr
	for p.goInside(open); !p.broken && !p.accept("]"); p.goInside(open) {
		if t := p.peek(); t.is("[") {
			p.unexpected(t, "a list does not have another list")
		}
		items = append(items, p.readAtom("["))
		p.goInside(open)
		if t := p.peek(); t.is("]") {
			continue
		}
		if t := p.peek(); !p.accept(",") {
			p.unexpected(t, "a comma separates two items")
		}
	}
	return &List{Node: p.node(open.from, p.pos), Items: items}
}

// goInside goes to the next line that has something, if this one is over and the [ or the ( of open is not closed yet. It
// reports one that no line closes.
func (p *parser) goInside(open token) {
	if p.broken || p.peek().kind != end {
		return
	}
	if p.cross(); p.broken {
		return
	}
	next := p.pos
	for next < len(p.text) && p.isEnd(p.skipBlanks(next)) {
		next = p.nextLine(next)
	}
	if p.isLineOver(p.pos) && !p.isOutside(open, next) {
		p.skipEmptyLines()
		return
	}
	p.missing(map[string]string{"[": "]", "(": ")"}[open.text], fmt.Sprintf("the %s of line %d is still open", open.text, p.lineOf(open.from)))
}

// isOutside tells whether a line cannot be inside the [ ] of a list or the ( ) of a question, because it ends the block or
// starts a step.
func (p *parser) isOutside(open token, pos int) bool {
	first := p.scan(pos)
	if pos >= len(p.text) || p.at(first.from) == '}' {
		return true
	}
	second := p.scan(first.to)
	if first.kind != word || second.kind == end || second.is(",", "]", ")") {
		return false
	}
	isStep := IsReserved(first.text)
	if open.is("(") { // an action, such as text name contains, starts a question and also a step
		isStep = isStep && !first.is("not", "and", "or") && len(Verbs(first.text)) == 0 || first.is("env") && p.scan(second.to).is("=", ":")
	}
	return isStep || second.is("=", ":") || first.is("task", "function")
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

// readOnlyTextValue is readOnlyText where a value goes. A text with an error is a nil Expr, and not a nil *Text inside one.
func (p *parser) readOnlyTextValue(before, cause string) Expr {
	if text := p.readOnlyText(before, cause); text != nil {
		return text
	}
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
		p.fail(diagnostic.New(diagnostic.NoText, p.place(max(p.pos-len(before), 0), p.pos), before).WithCause(diagnostic.Outside(cause)))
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
			WithCause(diagnostic.Concat(diagnostic.Outside(first.text), diagnostic.Say(" is a value, and in a text a value is ${"), diagnostic.Outside(first.text), diagnostic.Say("}"))).
			Suggest(`"${` + first.text + `}"`))
		return
	}
	p.fail(diagnostic.New(diagnostic.TextNeedsQuotes, p.place(first.from, to), first.text, p.inQuotes(first.from, to)))
}

// inQuotes gives a sentence as a text, or "" if it has a sign that a text writes in another way.
func (p *parser) inQuotes(from, to int) string {
	if strings.ContainsAny(p.raw(from, to), "\"\\") {
		return ""
	}
	return `"` + p.code(from, to) + `"`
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

// readValueOf reads the right side of an =. name is the value that the line gives, isNew tells whether it is its first one,
// and takesOption whether it can be a choice.
func (p *parser) readValueOf(name string, isNew, takesOption bool) Expr {
	defer func(before string) { p.making = before }(p.making)
	if p.making = ""; isNew {
		p.making = name
	}
	t := p.peek()
	if p.isUnreadValue() {
		p.leaveOut(t)
		return nil
	}
	value, isAtom := p.readRight(name, takesOption)
	if isAtom {
		p.checkLeftover(value, t)
	}
	return value
}

// readRight is readValueOf without the check of what comes after the value. isAtom tells whether the value is a written one
// or a name, which can have a word after it.
func (p *parser) readRight(name string, takesOption bool) (value Expr, isAtom bool) {
	t, second := p.peek(), p.look(1)
	if t.is("run", "in") && !p.isWholeOption() {
		return p.readCapture(), false
	}
	if t.is("quiet") && second.is("run", "in") {
		p.failQuietValue(t, name)
	}
	if t.is("json") && second.is("{") {
		p.next()
		p.arrives(FormNewJSON, p.placeOf(t))
		return p.readNewJSON(t.from), false
	}
	if p.isTemporaryFolder() {
		return p.readTemporaryFolder(), false
	}
	if p.isAction() {
		return p.onlyAnswer(p.readAction(asValue)), false
	}
	read := func(before string) Expr {
		if takesOption {
			return p.orOption(func() Expr { return p.readAtom(before) })
		}
		return p.readAtom(before)
	}
	value = read("=")
	if p.peek().is("if") {
		return p.readConditional(name, value, t.from, read), false
	}
	return p.readMath(value, t.from), true
}

// failQuietValue gives the line without the quiet, if the rest of it is a command.
func (p *parser) failQuietValue(quiet token, name string) {
	d := diagnostic.New(diagnostic.NotExpected, p.placeOf(quiet), quiet.text).WithCause(diagnostic.Concat(diagnostic.Say("the output goes to "), diagnostic.Outside(name), diagnostic.Say(", so nothing of it appears")))
	command := p.look(1)
	if command.is("in") {
		command = p.look(3) // after the folder
	}
	if command.is("run") {
		start := p.lineStarts[p.lineOf(quiet.from)-1]
		end, _ := p.restOfLine()
		d = d.Suggest(p.code(start, quiet.from) + " " + p.code(quiet.to, end))
	}
	p.fail(d)
}

// onlyAnswer refuses an action that changes something where a value goes.
func (p *parser) onlyAnswer(action *Action) *Action {
	if !p.broken && Changes(action.Form) {
		_, verb, _ := strings.Cut(string(action.Form), " ")
		p.fail(diagnostic.New(diagnostic.NotExpected, action.Verb, verb).WithCause(diagnostic.Concat(diagnostic.Outside(verb), diagnostic.Say(" gives back no value"))))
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
		p.fail(diagnostic.New(diagnostic.NowForm, p.placeOf(first)).WithCause(diagnostic.Outside(NowForms())))
		return
	}
	if verbFamily[first.text] != "" && t.is("file", "folder", "text", "list", "json") {
		p.fail(diagnostic.New(diagnostic.NotExpected, p.placeOf(first), first.text).
			Because(`an action comes after what it works on, as in file "…" read`))
		return
	}
	if family := p.familyOf(first, t); family != "" && (p.kindOf(t.text) != 0 || t.kind == quoted && family == "file") {
		p.failVerbFirst(first, t, family)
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
	d := diagnostic.New(diagnostic.ProgramAsValue, p.placeOf(first), first.text)
	if first.is("glob") {
		p.fail(d.WithCause(diagnostic.Outside(filesCause)).Suggest(""))
		return
	}
	if cause, isForeign := foreignSteps[first.text]; isForeign {
		d = d.WithCause(diagnostic.Outside(cause)).Suggest("")
	} else if IsReserved(first.text) {
		d = d.WithCause(diagnostic.Concat(diagnostic.Outside(first.text), diagnostic.Say(" is a word of dale, and it gives back no value"))).Suggest("")
	}
	p.fail(d)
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

// familyOf gives the family of a verb such as contains for the value that it works on, or "" if the word is no verb.
func (p *parser) familyOf(verb, on token) string {
	family := verbFamily[verb.text]
	switch kind := p.kindOf(on.text); {
	case verb.kind != word:
		return ""
	case verb.is("exists") && strings.ToUpper(on.text) == on.text && on.kind == word:
		return "env"
	case verb.is("exists") && on.kind == word && kind == 0:
		return "program"
	case verb.is("contains") && kind != listValue && kind != 0:
		return "text"
	}
	return family
}

// actionEnd gives where an action ends, so that a suggestion has all of it. verb is its verb, and next is what comes after
// the verb and what it works on.
func (p *parser) actionEnd(verb, next token) int {
	switch {
	case slices.Contains(verbsAlone, verb.text) || next.kind == end:
		return next.from
	case verb.is("replace"):
		to, _ := p.restOfLine()
		return to
	case next.is("/") && p.patternEnd(next.from) > 0:
		to := p.patternEnd(next.from) + 1
		return to + len(p.patternLetters(to))
	}
	return next.to
}

// missesFamily reports a verb after a plain name, such as files size.
func (p *parser) missesFamily(name token) bool {
	verb := p.scan(name.to)
	family := p.familyOf(verb, name)
	if p.broken || family == "" {
		return false
	}
	to := p.actionEnd(verb, p.scan(verb.to))
	d := diagnostic.New(diagnostic.NeedsFamily, p.place(name.from, p.trimmed(name.from, to)), verb.text, family, name.text).
		Suggest(family + " " + p.code(name.from, to))
	if form := FormOf(family, verb.text); !Arrived(form) {
		d = d.WithCause(diagnostic.Concat(diagnostic.Outside(form.Name()), diagnostic.Say(" comes in version "), diagnostic.Outside(Since(form).String()))).Suggest("")
	}
	p.fail(d)
	return true
}

// failVerbFirst reports a verb before what it works on, as in lines name.
func (p *parser) failVerbFirst(verb, on token, family string) {
	next := p.scan(on.to)
	to := p.actionEnd(verb, next)
	d := diagnostic.New(diagnostic.NotExpected, p.place(verb.from, p.trimmed(verb.from, to)), verb.text)
	form := FormOf(family, verb.text)
	if !Arrived(form) {
		p.fail(d.WithCause(diagnostic.Outside(Advice("the action comes after what it works on, as in "+family+" "+on.text+" "+verb.text, form))))
		return
	}
	right := strings.TrimSpace(family + " " + on.text + " " + verb.text + " " + p.code(next.from, to))
	p.fail(d.Because("the action comes after what it works on").Suggest(right))
}

func (p *parser) readConditional(name string, then Expr, from int, read func(before string) Expr) Expr {
	at := p.next()
	question := questions{parser: p, place: asQuestionOfValue}.read()
	if !p.accept("else") {
		if t := p.peek(); t.kind != end {
			p.unexpected(t, "else and the other value come after the question")
		}
		p.fail(diagnostic.New(diagnostic.NoElse, p.placeOf(at), name))
	}
	return &Conditional{Then: then, Question: question, Else: read("else"), Node: p.node(from, p.pos)}
}

// captureOwner is the name of a Capture in the messages.
const captureOwner = "a run after ="

// readCapture reads a run that gives a value.
func (p *parser) readCapture() Expr {
	from := p.peek().from
	node, command := p.readInRun()
	s := p.readSettings(from, captureOwner, false, "timeout", "on error")
	return &Capture{Node: node, Command: command, Timeout: s.timeout, OnError: s.onError}
}

func (p *parser) readNewJSON(from int) *NewJSON {
	object := &NewJSON{Node: p.node(from, p.pos)}
	defer func(around bool) { p.inJSON = around }(p.inJSON)
	p.inJSON = true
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

// NearestType gives the type that dale suggests for a word that is no type, as text for string, with the form of its
// version.
func NearestType(name string) (string, Form) {
	known := map[string]string{
		"string": "text", "str": "text", "int": "number", "integer": "number", "float": "number", "num": "number",
		"bool": "yes or no", "boolean": "yes or no", "password": "secret", "object": "json", "semver": "version",
	}[strings.ToLower(name)]
	if known == "" {
		known = diagnostic.Nearest(name, []string{"text", "number", "version", "secret", "json", "yes or no"})
	}
	return known, map[string]Form{"number": FormNumber, "version": FormVersionType, "json": FormJSONType}[known]
}

// isSecretWord tells whether a word of a type is secret, or a word for which dale suggests secret, as secrets. Its value
// is then hidden as the value of a secret, because the person meant one.
func isSecretWord(word string) bool {
	near, _ := NearestType(word)
	return word == "secret" || near == "secret"
}

// HoldsSecret tells whether a type is secret, or a word that dale corrects to secret.
func (t Type) HoldsSecret() bool {
	return t.Kind == SecretType || t.Kind == UnknownType && len(t.Options) == 1 && isSecretWord(t.Options[0].Name)
}

// withoutQuotes gives an option of a choice as its word, because its quotes change nothing. Any other text stays a text.
func withoutQuotes(t token) token {
	if inside := strings.Trim(t.text, `"`); t.kind == quoted && len(inside) == len(t.text)-2 && isAnyName(inside) {
		t.kind, t.text = word, inside
	}
	return t
}

// readType reads the type of a name.
func (p *parser) readType(name string) Type {
	t := p.peek()
	if p.look(1).is("or", ",", "|", "/") {
		t = withoutQuotes(t)
	}
	switch {
	case t.kind == end:
		p.fail(diagnostic.New(diagnostic.NoType, p.place(p.pos-1, p.pos), name))
	case t.is("="):
		p.fail(diagnostic.New(diagnostic.NoType, p.placeOf(t), name))
	case t.is("list") && !p.look(1).is("or"):
		return p.readListType()
	case t.is("yes"):
		return p.readYesNoType()
	case t.kind == quoted && !p.look(1).is("or", ",", "|", "/"):
		cause := "a type comes after :, and a value after =, as in " + name + ": text = " + t.text
		if name == "help" {
			cause = "help has no :, as in help " + t.text
		}
		p.unexpected(t, cause)
	}
	if option, ok := p.signedChoiceAt(p.pos); ok {
		next := p.scan(option.to)
		if next.is("or") {
			return p.readChoice()
		}
		if _, another := p.signedChoiceAt(next.to); another && next.is(",", "|", "/") {
			p.failChoiceSigns(option.from, next)
		}
	}
	switch {
	case t.kind == quoted || isDigit(p.at(t.from)) || t.kind == version:
		p.unexpected(t, choiceForm)
	case t.kind != word:
		p.unexpected(t, "a type or a choice comes after :")
	}
	p.next()
	node, options := p.nodeOf(t), []Name{p.nameOf(t)}
	if next := p.peek(); next.is("[") {
		p.unexpected(next, "a list is written as list of TYPE")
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
	for next := sign; next.is(sign.text); next = p.scan(to) {
		option, ok := p.signedChoiceAt(next.to)
		if !ok {
			break
		}
		to = option.to
	}
	all := strings.Join(strings.Fields(strings.NewReplacer(sign.text, " or ", `"`, "").Replace(p.code(from, to))), " ")
	if looksLikeSecret(strings.Split(all, " or ")) {
		all = ""
	}
	p.fail(diagnostic.New(diagnostic.ChoiceComma, p.place(from, to)).Suggest(all))
}

const choiceForm = "a choice has two options or more, such as 18 or 20. An option has letters, digits, dots, - and _"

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
		p.fail(diagnostic.Unexpected(item.At, "a choice").Because("the items of a list have a type, such as text"))
	}
	item.Node, item.List = p.node(list.from, p.pos), true
	return item
}

func (p *parser) readYesNoType() Type {
	from, cause := p.next().from, "the type is written yes or no"
	if other := withoutQuotes(p.look(1)); p.peek().is("or") && other.kind == word && !other.is("yes", "no") {
		cause += yesLater(other, "yes")
	}
	if p.accept("or") && withoutQuotes(p.peek()).is("no") {
		p.next()
	} else {
		p.unexpectedOrMissing("or no", cause)
	}
	if third := withoutQuotes(p.look(1)); p.peek().is("or") && third.kind == word && !third.is("yes", "no") {
		p.unexpected(p.peek(), cause+yesLater(third, "yes or no"))
	}
	return Type{Node: p.node(from, p.pos), Kind: YesNoType}
}

// yesLater says how to write a choice that starts with yes, which is always the type.
func yesLater(other token, options string) string {
	return ". In a choice, another option goes before yes, as in " + other.text + " or " + options
}

// looksLikeSecret tells whether the options are secret and nil, or secret and text, which a person writes for a secret that
// can be missing. As a choice of two words, dale would show the value.
func looksLikeSecret(options []string) bool {
	return len(options) == 2 && slices.Contains(options, "secret") && (slices.Contains(options, "nil") || slices.Contains(options, "text"))
}

func (p *parser) readChoice() Type {
	var options []Name
	var plain []string
	for len(options) == 0 || p.accept("or") {
		option, ok := p.choiceAt(p.pos)
		if !ok {
			p.unexpectedOrMissing("a choice", choiceForm)
			break
		}
		p.cross()
		p.pos = option.to
		options = append(options, p.nameOf(option))
		plain = append(plain, p.raw(option.from, option.to)) // with its quotes, which say that it is an option
	}
	if looksLikeSecret(plain) {
		at := upTo(options[0].At, options[1].At)
		p.fail(diagnostic.Unexpected(at, "or").
			Because(`the type secret goes alone. A secret that can be missing has the default "", as in TOKEN: secret = ""`))
		return Type{Node: Node{at}, Kind: SecretType} // so each other error hides the value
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
