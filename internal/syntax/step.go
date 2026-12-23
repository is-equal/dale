package syntax

import (
	"cmp"
	"slices"
	"strings"

	"github.com/is-equal/dale/internal/diag"
	"github.com/is-equal/dale/internal/lang"
)

// isAssignment tells whether the line gives a value to a name. Any word of the language can be one.
func (p *parser) isAssignment() bool {
	return p.peek().kind == word && p.look(1).is("=", ":")
}

var stepWords = []string{
	"run", "quiet", "in", "check", "spawn", "wait", "if", "for", "on", "print", "confirm", "fail", "skip", "return",
	"file", "folder", "text", "list", "json", "version", "program", "now", "env",
}

// readStep reads a step and ends its line. It gives nil if it did not understand the step.
func (p *parser) readStep() Step {
	if p.isAssignment() {
		return p.readAssign()
	}
	t := p.peek()
	if t.is("env") {
		return p.readEnv()
	}
	if p.isTemporaryFolder() {
		step := p.readTemporaryFolder()
		p.endLine()
		return step
	}
	if p.isAction() {
		step := p.readAction(elseOfAction)
		p.endStep()
		return step
	}
	if t.kind != word {
		p.failStep(t)
		return nil
	}

	switch t.text {
	case "run", "quiet", "in":
		return p.readRun()
	case "check":
		return p.readCheck()
	case "spawn":
		return p.readSpawn()
	case "if":
		return p.readIf()
	case "for":
		return p.readFor()
	case "on":
		return p.readOn()
	case "print", "confirm", "fail", "skip", "return", "wait":
		step := p.readShortStep()
		p.endStep()
		return step
	}
	p.failStep(t)
	return nil
}

// endStep ends a step that has no block, and goes over the block that a wrong { opens.
func (p *parser) endStep() {
	if _, last := p.restOfLine(); last != '{' || p.lineEnded {
		p.endLine()
		return
	}
	p.unexpected(p.peek(), "only a command, an if, a for and on exit have a block")
	p.skipStatement()
}

func (p *parser) readShortStep() Step {
	t := p.next()
	node := p.node(t.from, t.to)
	switch t.text {
	case "print":
		return &Print{node, p.readPrinted()}
	case "confirm":
		text := p.readSentence(t, "the person needs to know what will happen")
		if text != nil && strings.TrimSpace(strings.Trim(text.Raw, `"`)) == "" {
			p.fail(diag.New(diag.NoText, text.At, t.text, "the person needs to know what will happen"))
		}
		return &Confirm{node, text}
	case "fail":
		return &Fail{node, p.readSentence(t, "the person needs to know what went wrong")}
	case "skip":
		p.arrives(lang.Skip, t.from, t.to)
		return &Skip{node}
	case "wait":
		if value := p.peek(); value.kind != end {
			p.fail(diag.New(diag.WaitValue, p.place(value.from, value.to)))
		}
		p.arrives(lang.Wait, t.from, t.to)
		return &Wait{node}
	}
	if p.peek().kind == end {
		return &Return{Node: node}
	}
	return &Return{node, p.readPlainValue("return")}
}

// readSentence reads the text of confirm, fail or help. Without quotes, the error marks the whole sentence.
func (p *parser) readSentence(before token, cause string) *Text {
	if t := p.peek(); t.kind == word {
		to, _ := p.restOfLine()
		p.failUnquoted(t, p.trimmed(t.from, to))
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
		return p.readAction(elseOfAction)
	}
	if t.kind == end {
		p.fail(diag.New(diag.NoText, p.place(p.pos-len("print"), p.pos), "print", "a text or the name of a value comes after print"))
		return nil
	}
	return p.readPlainValue("print")
}

// readPlainValue reads a value where an action does not go.
func (p *parser) readPlainValue(before string) Expr {
	t := p.peek()
	if t.is("run") || p.isAction() || p.isTemporaryFolder() {
		p.unexpected(t, before+" takes a value, so give the answer a name in the line before")
		return nil
	}
	value := p.readAtom(before)
	if value != nil && p.peek().is("+", ",") && p.failJoinedTexts(value, t.from) {
		return nil
	}
	if next := p.peek(); t.kind == word && next.kind == word && !p.missesFamily(t) {
		to, _ := p.restOfLine()
		p.failUnquoted(t, p.trimmed(t.from, to))
	}
	return value
}

func (p *parser) readAssign() Step {
	t := p.next()
	step := &Assign{Name: Name{p.node(t.from, t.to), t.text}}
	step.Node = step.Name.Node
	p.know(t)
	if p.accept(":") {
		kind := p.readType(t.text)
		if kind.Kind == ChoiceType {
			p.fail(diag.New(diag.NotExpected, kind.At, "a choice").
				Because("only a param and an env have choices"))
		}
		step.Type = &kind
	}
	if !p.accept("=") {
		p.unexpectedOrMissing("=", "the value comes after =")
	}
	step.Value = p.readValueOf(t.text)
	p.learn(t.text, step.Type, step.Value)
	if math, ok := step.Value.(*Math); ok && step.Type != nil {
		p.fail(diag.New(diag.NotExpected, math.OpAt, math.Op).Because("a calculation already gives a number, so the line has no type"))
	}
	if capture, ok := step.Value.(*Capture); ok && capture.At.Line == step.At.Line {
		step.At.Width = capture.At.Column + capture.At.Width - step.At.Column
	}
	p.endStep()
	return step
}

// know keeps the name of a value, and refuses a word of the language.
func (p *parser) know(t token) {
	if lang.IsReserved(t.text) {
		p.report(diag.New(diag.Reserved, p.place(t.from, t.to), t.text))
	}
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
	if _, isReady := lang.ReadyValue(name); isReady {
		return textValue
	}
	return cmp.Or(p.names[p.scope][name], p.names[0][name])
}

// learn keeps whether a name is a text or a list, from its type or from its first value.
func (p *parser) learn(name string, typ *Type, value Expr) {
	kind := p.kindIn(value)
	switch e := value.(type) {
	case *Capture:
		kind = textValue
	case *Action:
		if slices.Contains(listForms, e.Form) {
			kind = listValue
		}
		if e.Form == lang.FileRead || e.Form == lang.TextReplace || e.Form == lang.TextUpper || e.Form == lang.TextLower || e.Form == lang.TextTrim {
			kind = textValue
		}
	}
	if typ != nil {
		kind = someValue
		if typ.Kind == TextType || typ.Kind == ChoiceType || typ.Kind == SecretType {
			kind = textValue
		}
		if typ.List {
			kind = listValue
		}
	}
	if kind != 0 && p.names[p.scope] != nil {
		p.names[p.scope][name] = kind
	}
}

var listForms = []lang.Form{lang.TextLines, lang.TextSplit, lang.TextFind, lang.FolderList, lang.FolderGlob, lang.ListSort, lang.JSONKeys}

func (p *parser) readEnv() Step {
	env, t := p.next(), p.peek()
	if t.kind != word || strings.ContainsAny(t.text, "@-") {
		p.unexpectedOrMissing("the name of the variable", "the name of a variable has letters, digits and _")
		p.endLine()
		return nil
	}
	p.next()
	name := Name{p.node(t.from, t.to), t.text}
	node := p.node(env.from, t.to)
	verb := p.peek()
	var step Step
	switch {
	case verb.is(":"):
		p.know(t)
		step = p.readEnvDecl(node, name)
	case verb.is("="):
		p.know(t)
		step = p.readEnvSet(node, name)
	case verb.is("prepend", "append", "remove"):
		step = p.readEnvPath(node, name)
	case p.isActionAt(env):
		p.pos = env.from
		step = p.readAction(elseOfAction)
	default:
		p.unexpectedOrMissing(": or =", "env NAME: text reads a variable, and env NAME = value changes it")
	}
	p.endLine()
	return step
}

func (p *parser) isActionAt(t token) bool {
	pos := p.pos
	defer func() { p.pos = pos }()
	p.pos = t.from
	return p.isAction()
}

func (p *parser) readEnvDecl(node Node, name Name) *EnvDecl {
	p.next()
	decl := &EnvDecl{Node: node, Name: name, Type: p.readType(name.Name)}
	p.learn(name.Name, &decl.Type, nil)
	decl.Default = p.readDefault()
	return decl
}

func (p *parser) readDefault() Expr {
	if t := p.peek(); t.is("default", ",") {
		if t.is(",") {
			t = p.look(1)
		}
		if t.is("default") {
			p.fail(diag.New(diag.NotInLanguage, p.place(t.from, t.to), t.text).Because("a default value comes after ="))
		}
	}
	if !p.accept("=") {
		return nil
	}
	if t := p.peek(); t.is("run") || p.isAction() {
		p.unexpected(t, "a default is a written value or the name of a value")
		return nil
	}
	return p.readAtom("=")
}

func (p *parser) readEnvSet(node Node, name Name) *EnvSet {
	p.next()
	set := &EnvSet{Node: node, Name: name, Value: p.readValueOf(name.Name)}
	if math, ok := set.Value.(*Math); ok {
		p.fail(diag.New(diag.NotExpected, math.OpAt, math.Op).Because("give the result a name in the line before env"))
	}
	return set
}

func (p *parser) readEnvPath(node Node, name Name) *EnvPath {
	verb := p.next()
	if name.Name != "PATH" {
		p.fail(diag.New(diag.OnlyPath, p.place(verb.from, verb.to), verb.text))
	}
	form := lang.Form("env PATH " + verb.text)
	p.arrives(form, verb.from, verb.to)
	return &EnvPath{Node: node, Form: form, Folder: p.readOperand(verb.text)}
}

// readRun reads "in folder {", and run with or without in and quiet.
func (p *parser) readRun() Step {
	from := p.peek().from
	folder := p.readInFolder()
	if folder != nil && p.hasBlock() {
		step := &In{Node: p.node(from, p.pos), Folder: folder, Body: p.readBlock(from, "in", "")}
		p.endLine()
		return step
	}
	quiet := p.accept("quiet")
	run := p.peek()
	if !p.accept("run") {
		cause := "run comes after quiet, and then the program"
		if !quiet {
			cause = "run or a block comes after in and its folder"
		}
		p.missing("run", cause)
	}
	step := &Run{Command: Command{folder, p.readCommand(run)}, Quiet: quiet}
	step.Node = p.commandNode(from, step.Words)
	if p.hasBlock() {
		s := p.readSettings(p.openBlock(from, ""), "run", []string{"stdin", "stdout", "timeout", "on error"}, true)
		step.Stdin, step.Stdout, step.Timeout, step.OnError, step.Then = s.stdin, s.stdout, s.timeout, s.onError, s.block
	}
	p.endLine()
	return step
}

func (p *parser) readCheck() Step {
	t := p.next()
	step := &Check{Node: p.node(t.from, t.to), Command: Command{Words: p.readCommand(t)}}
	mistakes := p.mistakes
	if p.hasBlock() {
		s := p.readSettings(p.openBlock(t.from, ""), "check", []string{"stdin", "interval", "timeout", "on error"}, false)
		step.Stdin, step.Interval, step.Timeout, step.OnError = s.stdin, s.interval, s.timeout, s.onError
	}
	if step.Timeout == nil && mistakes == p.mistakes {
		p.report(diag.New(diag.NoTimeout, step.At))
	}
	p.endLine()
	return step
}

func (p *parser) readSpawn() Step {
	t := p.next()
	p.arrives(lang.Spawn, t.from, t.to)
	step := &Spawn{Node: p.node(t.from, t.to)}
	mistakes := p.mistakes
	o := p.openBlock(t.from, "")
	p.readLines(o, func() {
		if spawned := p.readSpawned(); spawned != nil {
			step.Programs = append(step.Programs, spawned)
		}
	})
	if len(step.Programs) == 0 && mistakes == p.mistakes {
		p.reportEmpty(o, t.text, "")
	}
	p.endLine()
	return step
}

func (p *parser) readSpawned() *Spawned {
	t := p.peek()
	if !t.is("run", "in") {
		if t.kind == word && !isStepWord(t.text) {
			p.failStep(t)
			return nil
		}
		p.unexpected(t, "spawn has only lines with run, or in and run")
		p.skipStatement()
		return nil
	}
	folder := p.readInFolder()
	run := p.peek()
	if !p.accept("run") {
		p.unexpectedOrMissing("run", "run comes after in and its folder")
	}
	spawned := &Spawned{Command: Command{folder, p.readCommand(run)}}
	spawned.Node = p.commandNode(t.from, spawned.Words)
	if p.hasBlock() {
		spawned.Name = p.readSettings(p.openBlock(t.from, ""), "a run of spawn", []string{"name"}, false).name
	}
	p.endLine()
	return spawned
}

func (p *parser) readIf() Step {
	t := p.next()
	step := &If{Node: p.node(t.from, t.to)}
	for {
		question := p.readQuestion(elseOfNobody)
		branch := Branch{Node: p.node(t.from, t.to), Question: question, Body: p.readBlock(t.from, "if", "")}
		step.Branches = append(step.Branches, branch)
		if t = p.peek(); p.acceptElseIf() {
			continue
		}
		if !p.acceptElse() {
			break
		}
		if t = p.peek(); p.accept("if") {
			continue
		}
		block := p.readBlock(p.pos-len("else"), "else", "")
		step.Else = &block
		break
	}
	p.endLine()
	return step
}

// acceptElseIf reads the else if of other languages, so that the rest of the if still has its sense.
func (p *parser) acceptElseIf() bool {
	t := p.peek()
	if !t.is("elif", "elsif", "elseif") {
		return false
	}
	p.next()
	p.report(diag.New(diag.NotInLanguage, p.place(t.from, t.to), t.text).Because("another question comes after else if").Suggest("else if"))
	return true
}

// acceptElse goes over the else after a }. An else in the next line is an error, but it still belongs to the if.
func (p *parser) acceptElse() bool {
	if p.accept("else") {
		return true
	}
	if p.lineEnded || p.peek().kind != end {
		return false
	}
	pos := p.nextLine(p.gap(p.pos))
	t := p.scan(pos)
	if !t.is("else") || p.scan(t.to).is("=", ":") {
		return false
	}
	p.report(diag.New(diag.NotExpected, p.place(t.from, t.to), t.text).Because("else goes in the line of the }, as in } else {"))
	p.endLine()
	return p.accept("else")
}

func (p *parser) readFor() Step {
	t := p.next()
	step := &For{Node: p.node(t.from, t.to), Name: p.readForName()}
	if !p.accept("in") {
		p.unexpectedOrMissing("in", "the list comes after in")
	}
	step.Items = p.readItems()
	step.Body = p.readBlock(t.from, t.text, "")
	p.endLine()
	return step
}

func (p *parser) readForName() Name {
	t := p.peek()
	if t.is("$") {
		if name, ok := p.readDollarAtom("for").(*Name); ok {
			return *name
		}
	}
	if t.kind != word {
		p.unexpectedOrMissing("a name", "each item gets the name that comes after for")
		return Name{}
	}
	p.next()
	p.know(t)
	return Name{p.node(t.from, t.to), t.text}
}

func (p *parser) readItems() Expr {
	t := p.peek()
	if t.is("run", "quiet") {
		p.fail(diag.New(diag.RunInIf, p.place(t.from, t.to), "for").
			Because("the output of a program is one text. Give it a name first, and then use text name lines"))
		return nil
	}
	if p.isAction() {
		return p.onlyAnswer(p.readAction(elseOfAction))
	}
	items := p.readAtom("for")
	if to := p.peek(); to.is("to") {
		p.next()
		p.arrives(lang.Range, to.from, to.to)
		return &Range{From: items, To: p.readTerm("to"), Node: p.node(t.from, p.pos)}
	}
	if next := p.peek(); next.kind == word && !p.missesFamily(t) {
		p.unexpected(next, "the line ends with { after the list")
	}
	switch items.(type) {
	case nil, *List, *Name:
		return items
	}
	p.unexpected(t, "for takes a list, or a count such as 1 to 5")
	return nil
}

func (p *parser) readOn() Step {
	on, what := p.next(), p.peek()
	if what.is("error") {
		p.fail(diag.New(diag.OnErrorOutside, p.place(on.from, what.to)))
		p.skipStatement()
		return nil
	}
	if !what.is("exit") {
		p.failUnknownBlock(on, what.text)
		p.skipStatement()
		return nil
	}
	p.next()
	step := &OnExit{Node: p.node(on.from, what.to), Body: p.readBlock(on.from, "on exit", "")}
	p.endLine()
	return step
}

// blocksOnError has the words of other languages for a block that runs after a failure.
var blocksOnError = []string{"failure", "fail", "failed", "err", "errors", "onerror", "catch", "except", "rescue"}

func (p *parser) failUnknownBlock(t token, name string) {
	to := p.trimmed(t.from, p.lineEnd(t.from))
	if p.at(to-1) == '{' {
		to = p.trimmed(t.from, to-1)
	}
	d := diag.New(diag.UnknownBlock, p.place(t.from, to), "on exit {")
	if slices.Contains(blocksOnError, strings.ToLower(name)) || diag.Nearest(name, []string{"error"}) != "" {
		d = d.Because("the block for a failure is on error, inside the { } of one command").Suggest("on error {")
	}
	isRight := p.inCommand == (d.Suggestion == "on error {") && (p.inCommand || p.depth == 1)
	if !isRight {
		d = d.Suggest("")
	}
	p.fail(d)
}
