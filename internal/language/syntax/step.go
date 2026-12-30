package syntax

import (
	"cmp"
	"slices"
	"strings"
	"unicode"

	"github.com/is-equal/dale/internal/diagnostic"
)

// isAssignment tells whether the line gives a value to a name, also to a word that cannot be one.
func (p *parser) isAssignment() bool {
	return p.peek().kind == word && p.look(1).is("=", ":")
}

var stepWords = []string{
	"run", "quiet", "in", "check", "spawn", "wait", "if", "for", "on", "print", "confirm", "fail", "skip", "return",
	"download", "request", "response",
	"file", "folder", "text", "list", "json", "version", "program", "now", "env",
}

// readStep reads a step and ends its line. It gives nil if it did not understand the step.
func (p *parser) readStep() Step {
	t := p.peek()
	var step Step
	switch {
	case p.isAssignment():
		if p.failColon(t) || p.failVariableOfCommand(t) {
			p.skipStatement()
			return nil
		}
		return p.readAssign()
	case p.failAccent(t, "=", ":"):
		p.skipStatement()
		return nil
	case p.isUnread(t):
		p.leaveOut(t)
		p.skipStatement()
		return nil
	case t.is("check") && p.look(1).is("request") && !p.isGlued(p.look(1).to):
		p.leaveOut(p.look(1))
		p.skipStatement()
		return nil
	case t.is("env"):
		step = p.readEnv()
		p.endStep()
		return step
	case p.isTemporaryFolder():
		step = p.readTemporaryFolder()
	case p.isAction():
		step = p.readAction(asValue)
		p.endStep()
		return step
	case t.is("run", "quiet", "in"):
		step = p.readRun()
	case t.is("check"):
		step = p.readCheck()
	case t.is("spawn") && !Arrived(FormSpawn) && !p.look(1).is("{"):
		// spawn sleep 5 has no {, but each spawn is of the later version, so the version is the error that helps.
		p.leaveOut(t)
		p.skipStatement()
		return nil
	case t.is("spawn"):
		step = p.readSpawn()
	case t.is("if"):
		step = p.readIf()
	case t.is("for"):
		step = p.readFor()
	case t.is("on") && p.look(1).is("exit"):
		step = p.readOnExit()
	case t.is("print", "confirm", "fail", "skip", "return", "wait"):
		step = p.readShortStep()
		p.endStep()
		return step
	case t.is("on"):
		p.failOn()
		return nil
	default:
		p.failStep(t)
		return nil
	}
	p.endLine()
	return step
}

// isUnread tells whether t starts a download, a request or a response, whose grammar the parser does not have yet.
func (p *parser) isUnread(t token) bool {
	return t.is("download", "request", "response") && !p.isGlued(t.to)
}

// isUnreadValue is isUnread where a value goes. There, a variable can also have the name request.
func (p *parser) isUnreadValue() bool {
	t, second := p.peek(), p.look(1)
	return p.isUnread(t) && second.kind == word && !second.is(joints...)
}

// leaveOut reports the version of a form that the parser does not read, and leaves its step out of the tree.
func (p *parser) leaveOut(t token) {
	p.arrives(Form(t.text), p.placeOf(t))
	p.countMistake(p.lineOf(t.from))
	p.broken = true
}

// endStep ends a step that has no block, and goes over the block that a wrong { opens.
func (p *parser) endStep() {
	if _, last := p.restOfLine(); last != '{' && !p.peek().is("{") || p.lineEnded {
		p.endLine()
		return
	}
	p.unexpected(p.peek(), "only a command, an if, a for and on exit have a block")
	p.skipStatement()
}

func (p *parser) readShortStep() Step {
	t := p.next()
	node := p.nodeOf(t)
	switch t.text {
	case "print":
		return &Print{node, p.readPrinted()}
	case "confirm":
		return &Confirm{node, p.readFullSentence(t, "the person needs to know what will happen")}
	case "fail":
		return &Fail{node, p.readFullSentence(t, "the person needs to know what went wrong")}
	case "skip":
		p.arrives(FormSkip, node.At)
		return &Skip{node}
	case "wait":
		if value := p.peek(); value.kind != end {
			p.fail(diagnostic.New(diagnostic.WaitValue, p.placeOf(value)))
		}
		p.arrives(FormWait, node.At)
		return &Wait{node}
	}
	if p.peek().kind == end {
		return &Return{Node: node}
	}
	if !p.inFunction {
		p.fail(diagnostic.New(diagnostic.ReturnInTask, node.At))
	}
	return &Return{node, p.readPlainValue("return")}
}

// readFullSentence is readSentence for a text that cannot be empty.
func (p *parser) readFullSentence(before token, cause string) *Text {
	text := p.readSentence(before, cause)
	if text != nil && strings.TrimSpace(strings.Trim(text.Raw, `"`)) == "" {
		p.fail(diagnostic.New(diagnostic.NoText, text.At, before.text, cause))
	}
	return text
}

// readSentence reads the text of confirm, fail or help. Without quotes, the error marks the whole sentence.
func (p *parser) readSentence(before token, cause string) *Text {
	if t := p.peek(); t.kind == word {
		p.failSentence(t)
	}
	from := p.peek().from
	text := p.readOnlyText(before.text, cause)
	if p.peek().is("+", ",") && text != nil {
		p.failJoinedTexts(text, from)
	}
	return text
}

// trimmed gives the end of a piece without the spaces at its end.
func (p *parser) trimmed(from, to int) int {
	to = min(to, p.lineEnd(from))
	for to > from+1 && isBlank(p.at(to-1)) {
		to--
	}
	return to
}

func (p *parser) readPrinted() Expr {
	t := p.peek()
	if t.is("list") && p.isAction() && p.look(2).is("join") {
		return p.readAction(asValue)
	}
	if t.kind == end {
		p.fail(diagnostic.New(diagnostic.NoText, p.place(p.pos-len("print"), p.pos), "print", "a text or the name of a value comes after print"))
		return nil
	}
	return p.readPlainValue("print")
}

// readPlainValue reads a value where an action does not go.
func (p *parser) readPlainValue(before string) Expr {
	t := p.peek()
	if (t.is("run") || p.isAction() || p.isTemporaryFolder()) && !p.isWholeOption() {
		p.unexpected(t, before+" takes a value, so give the answer a name in the line before")
	}
	value := p.readAtom(before)
	if value != nil && p.peek().is("+", ",") && p.failJoinedTexts(value, t.from) {
		return nil
	}
	if sign := p.peek(); value != nil && sign.is(mathSigns...) {
		p.unexpected(sign, before+" takes one value, and "+Advice("a calculation goes in the line before, with a name", FormMath))
	}
	if value != nil && p.peek().is("if") && p.failChoice(before, t.from) {
		return nil
	}
	if next := p.peek(); t.kind == word && next.kind == word && !p.missesFamily(t) {
		p.failSentence(t)
	}
	return value
}

// failChoice reports print a if b else c, which needs a name first. It gives false if the rest of the line, from its if,
// is not a choice between two values.
func (p *parser) failChoice(before string, from int) bool {
	to := 0
	p.lookAhead(func() {
		p.readConditional(before, nil, from, p.readAtom)
		if !p.broken && p.peek().kind == end {
			to = p.pos
		}
	})
	if to == 0 {
		return false
	}
	name := p.newName("result")
	p.fail(diagnostic.Unexpected(p.placeOf(p.peek()), "if").
		WithCause(diagnostic.Concat(diagnostic.Outside(before), diagnostic.Say(" takes one value, so give the choice a name in the line before"))).
		WithNext(diagnostic.FromFile("write these two lines:\n" + name + " = " + p.code(from, to) + "\n" + p.code(p.statement, from) + " " + name)))
	return true
}

// newName gives a name that no value has yet, for a line that the person adds.
func (p *parser) newName(name string) string {
	for p.kindOf(name) != 0 {
		name = "my_" + name
	}
	return name
}

// failColon reports run: npm test, the form of a YAML file. A line with " = " declares a name, whose own error says that
// the word is taken. A list or a text of YAML after the : has no suggestion, because dale writes it in another way. A sentence without quotes and a
// sign of a shell have none either, because the line would give another error.
func (p *parser) failColon(t token) bool {
	to, _ := p.restOfLine()
	colon, value := p.look(1), p.look(2)
	if !colon.is(":") || !t.is("run", "print", "needs", "confirm", "check", "fail", "help") || strings.Contains(p.raw(t.from, to), " = ") {
		return false
	}
	suggestion := t.text + " " + p.code(colon.to, to)
	takesText := !t.is("run", "check", "needs")
	if takesText != (value.kind == quoted) || value.kind == end || value.is("|", ">", "[", "'") || !takesText && strings.ContainsAny(suggestion, "&|;<>") {
		suggestion = ""
	}
	p.fail(diagnostic.Unexpected(p.placeOf(colon), ":").Because("a word of dale has no : after it").Suggest(suggestion))
	return true
}

// failVariableOfCommand reports NAME=value program, the form of a shell for a variable of one program. Only a name in
// capitals is one, because port=run ls gives a value to a name. A value that a shell would read, as $(date), has no error
// here.
func (p *parser) failVariableOfCommand(t token) bool {
	equals, value := p.look(1), p.look(2)
	if IsValueName(t.text) || !equals.is("=") || p.isGap(t.to) || p.isGap(equals.to) || p.isEnd(equals.to) {
		return false
	}
	to := p.looseEnd(equals.to)
	if value.kind == quoted {
		to = value.to
	}
	raw, program := p.raw(equals.to, to), p.scan(to)
	if strings.ContainsAny(raw, "$'`") || value.kind == word && (isLanguageWord(value.text) || p.kindOf(value.text) != 0) ||
		program.kind != word || isLanguageWord(program.text) || !p.isGap(to) {
		return false
	}
	p.failAssign(p.place(t.from, to), p.piece(t.from, to), t.text, raw)
	return true
}

// failAssign reports NAME=value in front of a program. The line of the variable is no suggestion, because in the place of
// the whole line the program does not run and the task still ends well. The whole cause is from outside, so it goes away if dale
// hides the value, because the line would have *** in its place.
func (p *parser) failAssign(at diagnostic.Place, piece, name, value string) {
	d := diagnostic.New(diagnostic.AssignInRun, at, piece)
	if line := envLine(name, value); line != "" {
		d = d.WithCause(diagnostic.Outside("a variable of a program has its own line. Write " + line + " above, and then run with the program"))
	}
	p.fail(d)
}

// envLine gives the line of dale for NAME=value of a shell. It gives none for a value with signs that a shell reads in
// another way than dale, such as a \ or a ~, because the same signs would give another value.
func envLine(name, value string) string {
	inside, isQuoted := strings.CutPrefix(value, `"`)
	if isQuoted {
		inside = strings.TrimSuffix(inside, `"`)
	}
	if strings.ContainsAny(inside, `\"'`) || !isQuoted && strings.Contains(inside, "~") {
		return ""
	}
	return "env " + name + ` = "` + inside + `"`
}

// failSentence reports a text without quotes that goes from a word to the end of the line.
func (p *parser) failSentence(first token) {
	to, _ := p.restOfLine()
	p.failUnquoted(first, p.trimmed(first.from, to))
}

func (p *parser) readAssign() Step {
	t := p.next()
	p.assignStart = t.from
	step := &Assign{Node: p.nodeOf(t), Name: p.nameOf(t)}
	// The first value of a name gives its type, so only a value from above or a variable, also of another file, is a choice.
	isNew := p.kindOf(t.text) == 0
	takesOption := !isNew || !IsValueName(t.text)
	p.know(t)
	if p.accept(":") {
		if next := p.peek(); next.is("=") || next.kind == end && p.scope == 0 {
			cause := "a value comes after = alone, as in " + t.text + " = 1"
			if next.kind == end {
				cause = "a task is written task " + t.text + " { }, and a value " + t.text + ": text = \"…\""
			}
			p.fail(diagnostic.New(diagnostic.NoType, p.place(t.to, t.to+1), t.text).WithCause(diagnostic.FromFile(cause)))
		}
		kind := p.readType(t.text)
		if kind.Kind == ChoiceType {
			p.fail(diagnostic.Unexpected(kind.At, "a choice").
				Because("only a param and an env have choices"))
		}
		step.Type = &kind
		p.declareName(t.text, kind, t.from, isNew)
	}
	p.refuseReserved(t)
	afterName := "the value comes after ="
	if step.Type != nil {
		afterName = "after a : comes the type of a value, as in name: text = \"a\". A step has no : after its word"
	}
	p.expect("=", afterName)
	value := p.openValue(target{
		name: t.text, scope: p.scope, secret: step.Type != nil && step.Type.HoldsSecret(), variable: !IsValueName(t.text),
	}, p.gap(p.pos))
	step.Value = p.readValueOf(t.text, isNew, takesOption)
	p.closeValue(value, step.Value)
	p.learn(t.text, step.Type, step.Value)
	if math, ok := step.Value.(*Math); ok && step.Type != nil {
		p.fail(diagnostic.New(diagnostic.NotExpected, math.OpAt, math.Op).WithCause(diagnostic.Outside(Advice("a calculation already gives a number, so the line has no type", FormMath))))
	}
	if capture, ok := step.Value.(*Capture); ok {
		step.At = upTo(step.At, capture.At)
	}
	p.endStep()
	return step
}

// refuseReserved reports a word of the language where a line creates a name.
func (p *parser) refuseReserved(t token) {
	if IsReserved(t.text) {
		p.report(diagnostic.New(diagnostic.Reserved, p.placeOf(t), t.text))
	}
}

// know keeps the name of a value.
func (p *parser) know(t token) {
	if p.names[p.scope] == nil {
		p.names[p.scope] = map[string]valueKind{}
	}
	if p.names[p.scope][t.text] == 0 {
		p.names[p.scope][t.text] = someValue
	}
}

// kindOf gives 0 for a name that has no value yet.
func (p *parser) kindOf(name string) valueKind {
	if name == "@args" {
		return listValue
	}
	if _, isReady := ReadyValue(name); isReady {
		return textValue
	}
	return cmp.Or(p.names[p.scope][name], p.names[0][name])
}

// learn keeps whether a name is a text or a list, from its type or from its first value.
func (p *parser) learn(name string, typ *Type, value Expr) {
	kind := p.kindIn(value)
	if typ != nil {
		kind = kindOfType(*typ)
	}
	if kind != 0 {
		p.names[p.scope][name] = kind
	}
}

func kindOfType(typ Type) valueKind {
	switch {
	case typ.List:
		return listValue
	case typ.Kind == TextType || typ.Kind == ChoiceType || typ.Kind == SecretType:
		return textValue
	}
	return someValue
}

// kindIn gives 0 for a value that the parser does not know.
func (p *parser) kindIn(value Expr) valueKind {
	// Any other value gives 0, and the parser then says less in an error.
	//exhaustive:ignore
	switch e := value.(type) {
	case *Text, *Capture:
		return textValue
	case *List:
		return listValue
	case *Name:
		return p.kindOf(e.Name)
	case *Action:
		return actionKinds[e.Form]
	}
	return 0
}

var actionKinds = map[Form]valueKind{
	TextLines: listValue, TextSplit: listValue, TextFind: listValue, FolderList: listValue,
	FolderGlob: listValue, ListSort: listValue, JSONKeys: listValue,
	FileRead: textValue, TextReplace: textValue, TextUpper: textValue, TextLower: textValue,
	TextTrim: textValue,
}

func (p *parser) readEnv() Step {
	isAction := p.isAction()
	env, t := p.next(), p.peek()
	if p.failAccent(t) {
		return nil
	}
	if t.kind != word || strings.ContainsAny(t.text, "@-") {
		p.unexpectedOrMissing("the name of the variable", "the name of a variable has letters, digits and _")
		return nil
	}
	p.next()
	name, node, verb := p.nameOf(t), p.node(env.from, t.to), p.peek()
	var step Step
	switch {
	case verb.is(":"):
		typ, value := p.readDeclaration(t, false, "")
		step = &EnvDecl{node, name, typ, value}
	case verb.is("="):
		isNew := p.kindOf(t.text) == 0
		p.know(t)
		p.next()
		p.assignStart = env.from
		opened := p.openValue(target{name: t.text, scope: p.scope, variable: true}, p.gap(p.pos))
		value := p.readValueOf(t.text, isNew, !isNew)
		p.closeValue(opened, value)
		if math, ok := value.(*Math); ok {
			p.fail(diagnostic.New(diagnostic.NotExpected, math.OpAt, math.Op).Because("give the result a name in the line before env"))
		}
		step = &EnvSet{node, name, value}
	case verb.is("prepend", "append", "remove"):
		step = p.readEnvPath(node, t.text)
	case isAction:
		p.pos = env.from
		step = p.readAction(asValue)
	default:
		p.unexpectedOrMissing(": or =", "env NAME: text reads a variable, and env NAME = value changes it")
	}
	return step
}

func (p *parser) readEnvPath(node Node, name string) *EnvPath {
	verb := p.next()
	if name != "PATH" {
		p.fail(diagnostic.New(diagnostic.OnlyPath, p.placeOf(verb), verb.text))
	}
	form := Form("env PATH " + verb.text)
	p.arrives(form, p.placeOf(verb))
	return &EnvPath{Node: node, Form: form, Folder: p.readOperand(verb.text)}
}

// readDeclaration reads what comes after the name of a param or of a variable: its type and its default. noType is
// the cause of the error if the : is missing.
func (p *parser) readDeclaration(name token, isParam bool, noType string) (Type, Expr) {
	p.know(name)
	if !p.accept(":") && !p.peek().is("=") {
		p.unexpectedOrMissing(":", noType)
	}
	typ := p.readType(name.text)
	p.learn(name.text, &typ, nil)
	p.declare(name.text, typ, isParam)
	from := p.peek().from
	if p.peek().is("=") {
		from = p.look(1).from
	}
	// A variable can also be one that a called function declares secret, which wins over its own type.
	to := target{secret: typ.HoldsSecret(), isDefault: true, scope: p.scope}
	if !isParam {
		to.name, to.variable = name.text, true
	}
	opened := p.openValue(to, from)
	value := p.readDefault()
	p.closeValue(opened, value)
	return typ, value
}

func (p *parser) readDefault() Expr {
	word := p.peek()
	if word.is(",") {
		word = p.look(1)
	}
	if word.is("default") {
		p.fail(diagnostic.Unexpected(p.placeOf(word), "default").Because("here, a default value comes after ="))
	}
	if !p.accept("=") {
		return nil
	}
	if t := p.peek(); (t.is("run") || p.isAction()) && !p.isWholeOption() {
		p.unexpected(t, "a default is a written value or the name of a value")
	}
	return p.orOption(func() Expr { return p.readAtom("=") })
}

// readRun reads "in folder {", and run with or without in and quiet.
func (p *parser) readRun() Step {
	from := p.peek().from
	folder := p.readInFolder()
	if folder != nil && p.hasBlock() {
		return &In{Node: p.node(from, p.pos), Folder: folder, Body: p.readSteps(from, "in")}
	}
	if folder != nil && p.isAssignment() {
		p.failFolderFirst(from)
	}
	quiet := p.accept("quiet")
	if !p.peek().is("run") {
		cause := "run comes after quiet, and then the program"
		if quiet && p.peek().is("in") {
			cause = "in and its folder come before quiet, as in in \"web\" quiet run ls"
		}
		if !quiet {
			cause = "run or a block comes after in and its folder"
		}
		p.missing("run", cause)
	}
	node, command := p.readRunWords(from, folder)
	s := p.readSettings(from, "run", true, "stdin", "stdout", "timeout", "on error")
	return &Run{
		Node: node, Command: command, Quiet: quiet,
		Stdin: s.stdin, Stdout: s.stdout, Timeout: s.timeout, OnError: s.onError, Then: s.block,
	}
}

// failFolderFirst reports in "web" sha = run git …, whose name goes first.
func (p *parser) failFolderFirst(from int) {
	name, sign := p.peek(), p.look(1)
	value := p.scan(sign.to)
	d := diagnostic.New(diagnostic.NotExpected, p.place(name.from, sign.to), p.piece(name.from, sign.to)).
		Because("the name comes first, and then in, its folder and run")
	if value.is("run") {
		to, _ := p.restOfLine()
		folder, run := p.code(from, name.from), p.code(value.from, to)
		d = d.Suggest(p.code(name.from, sign.to) + " " + strings.TrimSpace(folder) + " " + strings.TrimSpace(run))
	}
	p.fail(d)
}

func (p *parser) readCheck() Step {
	t := p.next()
	node, words, mistakes := p.nodeOf(t), p.readCommand(t), p.mistakes
	s := p.readSettings(t.from, "check", false, "stdin", "interval", "timeout", "on error")
	isEmpty := s.block != nil && s.stdin == nil && s.interval == nil && s.onError == nil // it has its own error
	if s.timeout == nil && !isEmpty && mistakes == p.mistakes {
		p.report(diagnostic.New(diagnostic.NoTimeout, node.At))
	}
	return &Check{
		Node: node, Words: words,
		Stdin: s.stdin, Interval: s.interval, Timeout: s.timeout, OnError: s.onError,
	}
}

func (p *parser) readSpawn() Step {
	t := p.next()
	step := &Spawn{Node: p.nodeOf(t)}
	p.arrives(FormSpawn, step.At)
	p.readBlock(p.openBlock(t.from), t.text, func() { step.Programs = append(step.Programs, p.readSpawned()) })
	return step
}

func (p *parser) readSpawned() *Spawned {
	t := p.peek()
	if t.kind == word && !isStepWord(t.text) {
		p.failStep(t)
		return nil
	}
	if !t.is("run", "in") {
		p.unexpected(t, "spawn has only lines with run, or in and run")
		p.skipStatement()
		return nil
	}
	node, command := p.readInRun()
	s := p.readSettings(t.from, "a run of spawn", false, "name")
	p.endLine()
	return &Spawned{node, command, s.name}
}

func (p *parser) readIf() Step {
	t := p.next()
	step := &If{Node: p.nodeOf(t)}
	for {
		question := questions{parser: p, place: asQuestionOfStep}.read()
		step.Branches = append(step.Branches, Branch{p.nodeOf(t), question, p.readSteps(t.from, "if")})
		p.goToElse()
		if t = p.peek(); p.acceptElseIf() {
			continue
		}
		if !p.accept("else") {
			break
		}
		if t = p.peek(); !p.accept("if") {
			block := p.readSteps(p.pos-len("else"), "else")
			step.Else = &block
			break
		}
	}
	return step
}

// acceptElseIf reads the else if of other languages, so that the rest of the if still has its sense.
func (p *parser) acceptElseIf() bool {
	t := p.peek()
	if !t.is("elif", "elsif", "elseif") {
		return false
	}
	p.next()
	p.report(diagnostic.New(diagnostic.NotInLanguage, p.placeOf(t), t.text).Because("another question comes after else if").Suggest("else if"))
	return true
}

// goToElse goes to an else in a line below the } of an if. Empty lines and comments can be between them, because an else
// belongs only to that if.
func (p *parser) goToElse() {
	if p.lineEnded || p.inline > 0 || !p.isLineOver(p.pos) {
		return
	}
	pos := p.pos
	for pos < len(p.text) && p.isEnd(p.skipBlanks(pos)) {
		pos = p.nextLine(pos)
	}
	if t := p.scan(pos); t.is("else", "elif", "elsif", "elseif") && !p.scan(t.to).is("=", ":") {
		p.endLine()
		p.skipEmptyLines()
	}
}

func (p *parser) readFor() Step {
	t := p.next()
	step := &For{Node: p.nodeOf(t), Name: p.readForName()}
	p.expect("in", "the list comes after in")
	step.Items = p.readItems()
	declared := len(p.secretNames[p.scope])
	step.Body = p.readSteps(t.from, t.text)
	p.keepItem(step.Name.Name, step.Items, t.from)
	// A name that the block creates does not exist after it.
	for i := declared; i < len(p.secretNames[p.scope]); i++ {
		if name := &p.secretNames[p.scope][i]; name.isNew && name.end == 0 {
			name.end = p.pos
		}
	}
	return step
}

func (p *parser) readForName() Name {
	t := p.peek()
	if t.is("$") {
		p.readDollarAtom("for")
		return Name{}
	}
	name := p.readName("a name", "each item gets the name that comes after for")
	if name.Name != "" {
		p.refuseReserved(t)
		p.know(t)
	}
	return name
}

// readName reads a name with no quotes. part and cause are for the error if there is none.
func (p *parser) readName(part, cause string) Name {
	t := p.peek()
	if p.failAccent(t) {
		return Name{}
	}
	if t.kind != word {
		p.unexpectedOrMissing(part, cause)
		return Name{}
	}
	p.next()
	return p.nameOf(t)
}

// failAccent reports a name with a letter that no name has, such as café. With signs, the name counts only in front of one
// of them, because without a = it can be a program.
func (p *parser) failAccent(t token, signs ...string) bool {
	return p.failAccentBecause(t, "a name has only the letters a to z, digits and _, without accents", signs...)
}

// failAccentBecause is failAccent with the cause that says which signs the name takes.
func (p *parser) failAccentBecause(t token, cause string, signs ...string) bool {
	to := t.from
	for r := p.at(to); isNamed(r) || isOtherLetter(r); r = p.at(to) {
		to++
	}
	name := p.piece(t.from, to)
	if !strings.ContainsFunc(name, isOtherLetter) || len(signs) > 0 && !p.scan(to).is(signs...) {
		return false
	}
	p.fail(diagnostic.New(diagnostic.BadName, p.place(t.from, to), name).WithMessage(diagnostic.Say("<name> cannot be a name", diagnostic.FromFile(name))).
		WithCause(diagnostic.Outside(cause)))
	return true
}

// isOtherLetter is also for an accent that is a character of its own, after its letter.
func isOtherLetter(r rune) bool {
	return r > unicode.MaxASCII && (unicode.IsLetter(r) || unicode.IsMark(r))
}

func (p *parser) readItems() Expr {
	t := p.peek()
	if t.is("run", "quiet") {
		p.fail(diagnostic.New(diagnostic.RunInIf, p.placeOf(t), "for").
			Because("the output of a program is one text. Give it a name first, and then use text name lines"))
	}
	if p.isAction() {
		return p.onlyAnswer(p.readAction(asValue))
	}
	items := p.readAtom("for")
	if to := p.peek(); to.is("to") {
		p.next()
		p.arrives(FormRange, p.placeOf(to))
		return &Range{From: items, To: p.readTerm("to"), Node: p.node(t.from, p.pos)}
	}
	if next := p.peek(); next.kind == word && !p.missesFamily(t) {
		p.unexpected(next, "the line ends with { after the list")
	}
	// Any other value gives the error below.
	//exhaustive:ignore
	switch items.(type) {
	case nil, *List, *Name:
		return items
	}
	cause := "for takes a list"
	if Arrived(FormRange) {
		cause += ", or a count such as 1 to 5"
	}
	p.unexpected(t, cause)
	return nil
}

func (p *parser) readOnExit() Step {
	on, exit := p.next(), p.next()
	return &OnExit{Node: p.node(on.from, exit.to), Body: p.readSteps(on.from, "on exit")}
}

// failOn reports an on that is not on exit.
func (p *parser) failOn() {
	defer p.skipStatement()
	on, what := p.next(), p.peek()
	if what.is("error") {
		p.fail(diagnostic.New(diagnostic.OnErrorOutside, p.place(on.from, what.to)))
		return
	}
	p.failUnknownBlock(on, what.text)
}

// blocksOnError and blocksOnExit have the words of other languages for a block that runs after a failure, and always at the
// end. Any other word can mean something else, so it gets no suggestion.
var (
	blocksOnError = []string{"failure", "fail", "failed", "err", "errors", "onerror", "catch", "except", "rescue"}
	blocksOnExit  = []string{"finish", "end", "done", "onexit", "atexit", "cleanup", "ensure", "after", "always", "finally", "trap", "defer"}
)

func (p *parser) failUnknownBlock(t token, name string) {
	to := p.trimmed(t.from, p.lineEnd(t.from))
	for next := p.scan(t.to); next.kind != end; next = p.scan(next.to) {
		if next.is("{") {
			to = p.trimmed(t.from, next.from)
			if !p.isLineOver(next.to) { // the suggestion takes only this part of the line
				to = next.to
			}
			break
		}
	}
	d := diagnostic.New(diagnostic.UnknownBlock, p.place(t.from, to), "")
	plain := strings.ToLower(strings.TrimLeft(strings.TrimPrefix(name, "on"), "_-"))
	isOneOf := func(words []string, right string) bool {
		return slices.Contains(words, strings.ToLower(name)) || slices.Contains(words, plain) || plain == right || diagnostic.Nearest(plain, []string{right}) != ""
	}
	switch {
	case isOneOf(blocksOnError, "error"):
		d = d.Because("the block for a failure is on error, inside the { } of one command")
		if p.inCommand {
			d = d.Suggest("on error {")
		}
	case isOneOf(blocksOnExit, "exit"):
		if !p.inCommand && p.depth == 1 {
			d = d.Suggest("on exit {")
		}
	case name == "parallel":
		d = d.Because("needs parallel { } runs tasks at the same time")
	default:
		d = d.Because("the words with a block of steps are if, else, for, in, on error and on exit")
	}
	p.fail(d)
}
