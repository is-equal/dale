package syntax

import (
	"cmp"
	"maps"
	"slices"
	"strings"

	"github.com/is-equal/dale/internal/diagnostic"
)

// Parse reads the text of a file. The diagnostics are in the order of the file, and a file with one of them
// must not run. path is the name that the errors show, such as tasks.dale.
//
// The tree always exists. A step with an error is not in it, except for diagnostic.TooEarly: a form of a later version
// has its whole node, unless isUnread knows it.
func Parse(path, source string) (*File, []diagnostic.Problem) {
	p := newParser(path, source)
	file := &File{Path: path, Source: source}
	for p.skipEmptyLines(); p.pos < len(p.text); p.skipEmptyLines() {
		p.closed, p.unclosed, p.misplaced = false, false, nil
		p.readStatement(func() { p.readTop(file) })
	}
	p.reportShellNames()
	p.suggestFreeNames()
	p.dropLaterForms()
	p.reportLostLine()
	file.Comments = p.comments
	slices.SortStableFunc(p.diagnostics, func(a, b diagnostic.Problem) int {
		return cmp.Or(a.Place.Line-b.Place.Line, a.Place.Column-b.Place.Column)
	})
	return file, p.diagnostics
}

// reportLostLine keeps dale from running a file without one of its lines, if a defect of the parser gave no error for it.
func (p *parser) reportLostLine() {
	if p.lostLine == 0 || len(p.diagnostics) > 0 {
		return
	}
	from := p.skipBlanks(p.lineStarts[p.lostLine-1])
	p.diagnostics = append(p.diagnostics, diagnostic.New(diagnostic.UnknownStep, p.place(from, p.lineEnd(from))))
}

// dropLaterForms leaves only the mistake in a line that also has a form of a later version.
func (p *parser) dropLaterForms() {
	wrong := map[int]bool{}
	for _, d := range p.diagnostics {
		wrong[d.Place.Line] = wrong[d.Place.Line] || d.ID != diagnostic.TooEarly
	}
	p.diagnostics = slices.DeleteFunc(p.diagnostics, func(d diagnostic.Problem) bool {
		return d.ID == diagnostic.TooEarly && wrong[d.Place.Line]
	})
}

// suggestFreeNames completes the errors of reserved words, because only the end of the file tells which names it has.
func (p *parser) suggestFreeNames() {
	isTaken := func(name string) bool {
		for _, names := range p.names {
			if names[name] != 0 {
				return true
			}
		}
		return false
	}
	for i, d := range p.diagnostics {
		if d.ID != diagnostic.Reserved {
			continue
		}
		from := p.posOf(d.Place)
		// The error of a task called parallel is about the name of a task, and not of a value.
		if word := p.raw(from, from+d.Place.Width); IsReserved(word) {
			p.diagnostics[i] = d.Suggest(FreeName(word, isTaken))
		}
	}
}

func (p *parser) reportShellNames() {
	common := slices.AppendSeq(ReadyValues(CurrentVersion), maps.Keys(p.names[0]))
	slices.Sort(common)
	for _, s := range p.shellNames {
		known := slices.AppendSeq(slices.Clone(common), maps.Keys(p.names[s.scope]))
		slices.Sort(known)
		p.diagnostics = append(p.diagnostics, p.explain(s, known))
	}
}

// explain tells $image, which only needs braces, from $API_URL, which no line declares. known has the names that the
// task or the function can use, in order.
func (p *parser) explain(s shellName, known []string) diagnostic.Problem {
	d := diagnostic.New(diagnostic.ShellVariable, s.at, s.name)
	if s.plain {
		d = d.Because("here a value has only its name, without $").Suggest("")
		for _, name := range []string{s.name, "@" + s.name} {
			if slices.Contains(known, name) {
				return d.Suggest(name)
			}
		}
		return d
	}
	if p.names[0][s.name] != 0 || p.names[s.scope][s.name] != 0 {
		return diagnostic.New(diagnostic.NeedsBraces, s.at, s.name)
	}
	ready := "@" + strings.TrimPrefix(s.name, "@")
	if _, isReady := ReadyValue(ready); isReady {
		d = diagnostic.New(diagnostic.NeedsBraces, s.at, ready)
		d.Message = "$" + s.name + " needs braces"
		return d
	}
	if near := diagnostic.Nearest(s.name, known); near != "" {
		return d.Suggest("${" + near + "}")
	}
	if strings.ToUpper(s.name) == s.name {
		return d.Because("dale reads a variable only after a line such as env " + s.name + ": text, and then it is ${" + s.name + "}")
	}
	return d
}

// readTop reads a line of the top of the file, with the whole block of a task or of a function.
func (p *parser) readTop(file *File) {
	p.atTop, p.part = true, stepPart
	t := p.peek()
	hasTasks := len(file.Tasks)+len(file.Functions) > 0
	switch {
	case p.isAssignment() || t.is("env"):
		if hasTasks {
			p.reportLateValue(t)
		}
		file.Top = appendRight(p, file.Top, p.readStep)
	case t.is("include"):
		if hasTasks {
			p.report(diagnostic.New(diagnostic.IncludeLate, p.placeOf(t), "a task"))
		} else if len(file.Top) > 0 {
			p.report(diagnostic.New(diagnostic.IncludeLate, p.placeOf(t), "a value"))
		}
		p.readInclude(file)
	case t.is("task", "function"):
		p.atTop = false
		p.scope++
		around := p.reported
		p.reported = false
		p.readDefinition(file)
		p.reported = around
	case t.is("}") && p.owed > 0:
		p.owed--
		p.next()
		p.endLine()
	case t.is("}"):
		p.unexpected(t, "no block is open here")
		p.closed = false
		p.endLine()
	case isStepWord(t.text):
		p.fail(diagnostic.New(diagnostic.RunAtTop, p.placeOf(t), t.text))
		p.skipStatement()
	default:
		p.failTop(t)
	}
}

func (p *parser) reportLateValue(first token) {
	name := first.text
	if !p.isAssignment() {
		name = p.look(1).text
	}
	p.report(diagnostic.New(diagnostic.ValueLate, p.placeOf(first), name))
}

func (p *parser) readInclude(file *File) {
	node := p.nodeOf(p.next())
	p.arrives(FormInclude, node.At)
	include := &Include{node, p.readOnlyText("include", "the path of the file goes in quotes")}
	if p.endLine() {
		file.Includes = append(file.Includes, include)
	}
}

func isStepWord(text string) bool {
	return slices.Contains(stepWords, text)
}

func (p *parser) failTop(t token) {
	cause := "the top of a file has values, env, task and function"
	if Arrived(FormInclude) {
		cause = "the top of a file has include, values, env, task and function"
	}
	if t.kind == word {
		near := diagnostic.Nearest(t.text, WordsNow([]string{"task", "function", "include", "env"}))
		p.fail(diagnostic.New(diagnostic.NotExpected, p.placeOf(t), t.text).Because(cause).Suggest(near))
	}
	p.unexpected(t, cause)
	p.skipStatement()
}

// taskPart is a part of a task. The parts go in this order.
type taskPart int

const (
	helpPart taskPart = iota
	headPart          // param, env NAME: type and needs, in any order
	openPart          // the lines that can come before needs, see Prepares
	stepPart
)

// readDefinition reads a task or a function.
func (p *parser) readDefinition(file *File) {
	keyword := p.next()
	isTask := keyword.is("task")
	task := &Task{Name: p.readDefinedName(keyword)}
	task.Node = p.node(keyword.from, p.pos)
	if lock := p.peek(); isTask && p.accept("lock") {
		p.arrives(FormLock, p.placeOf(lock))
		task.Lock = p.readLockName()
	}
	p.part = helpPart
	body := p.readBlock(p.openBlock(keyword.from), p.piece(keyword.from, p.scan(keyword.to).to), func() {
		p.part = max(p.part, p.readTaskLine(task, isTask))
	})
	task.Body.Node, task.Body.End = body.Node, body.End
	p.endLine()
	if isTask {
		file.Tasks = append(file.Tasks, task)
		return
	}
	file.Functions = append(file.Functions, &Function{
		Node: task.Node, Name: task.Name, Params: task.Params, Env: task.Env, Body: task.Body,
	})
}

func (p *parser) readDefinedName(keyword token) Name {
	t := p.peek()
	if t.is("parallel") {
		p.report(diagnostic.New(diagnostic.Reserved, p.placeOf(t), t.text).Because("needs parallel opens a block"))
	}
	if t.kind == word && t.text[0] == '_' {
		p.unexpected(t, "a name starts with a letter")
		return p.nameOf(t)
	}
	return p.readName("the name", "a name with no quotes comes after "+keyword.text)
}

func (p *parser) readLockName() *Name {
	t := p.peek()
	if t.kind == quoted {
		p.fail(diagnostic.New(diagnostic.LockQuotes, p.placeOf(t)))
	}
	name := p.readName("the name of the lock", "a name with no quotes comes after lock")
	if name.Name == "" {
		return nil
	}
	return &name
}

// readTaskLine reads one line of the body, and gives the part of the task that the line belongs to.
func (p *parser) readTaskLine(task *Task, isTask bool) taskPart {
	t := p.peek()
	switch {
	case p.isAssignment():
	case t.is("help", "needs") && !isTask:
		p.unexpected(t, "only a task has "+t.text)
		p.skipStatement()
		return p.part
	case t.is("help"):
		switch d := diagnostic.New(diagnostic.HelpLate, p.placeOf(t)); {
		case task.Help != nil:
			p.report(d.WithMessage(diagnostic.Say("another help is not expected here")).Because("a task has only one"))
		case p.part == stepPart:
			p.report(d)
		case p.part > helpPart:
			p.report(d.WithMessage(diagnostic.Say("help comes first in a task")).Because(""))
		}
		p.next()
		task.Help = p.readSentence(t, "dale --help shows the text of help")
		p.endLine()
		return helpPart
	case t.is("param"):
		task.Params = appendRight(p, task.Params, p.readParam)
		return headPart
	case p.isEnvDecl():
		task.Env = appendRight(p, task.Env, p.readEnvDecl)
		return headPart
	case t.is("needs"):
		task.Body.Steps = appendRight(p, task.Body.Steps, func() Step { return p.readNeeds() })
		return headPart
	}
	before := len(task.Body.Steps)
	task.Body.Steps = appendRight(p, task.Body.Steps, p.readStep)
	if len(task.Body.Steps) == before {
		return p.part // the line has an error, so nobody knows what it is
	}
	if Prepares(task.Body.Steps[before]) {
		return openPart
	}
	return stepPart
}

func (p *parser) isEnvDecl() bool {
	return p.peek().is("env") && p.look(1).kind == word && p.look(2).is(":")
}

func (p *parser) checkOrder(own taskPart) {
	t := p.peek()
	if p.part <= own {
		return
	}
	if t.is("needs") {
		p.report(diagnostic.New(diagnostic.NeedsLate, p.placeOf(t)))
		return
	}
	p.report(diagnostic.New(diagnostic.ParamLate, p.placeOf(t), t.text))
}

func (p *parser) readParam() *Param {
	p.checkOrder(headPart)
	keyword, t := p.next(), p.peek()
	defer p.endLine()
	if t.kind != word || t.text[0] == '_' {
		p.unexpectedOrMissing("the name of the param", "a param is written param name: text")
		return nil
	}
	p.next()
	param := &Param{Node: p.node(keyword.from, t.to), Name: p.nameOf(t)}
	p.refuseReserved(t)
	param.Type, param.Default = p.readDeclaration(t, "a type or the choices come after :, as in param "+t.text+": text")
	return param
}

func (p *parser) readEnvDecl() *EnvDecl {
	p.checkOrder(headPart)
	defer p.endLine()
	decl, _ := p.readEnv().(*EnvDecl)
	return decl
}

func (p *parser) readNeeds() *Needs {
	p.checkOrder(openPart)
	keyword := p.next()
	defer p.endLine()
	if !p.accept("parallel") {
		return &Needs{Node: p.nodeOf(keyword), Calls: []*Call{p.readCall()}}
	}
	needs := &Needs{Node: p.node(keyword.from, p.pos), Parallel: true}
	p.readBlock(p.openBlock(keyword.from), "needs parallel", func() {
		needs.Calls = append(needs.Calls, p.readCall())
		p.endLine()
	})
	return needs
}

func (p *parser) readCall() *Call {
	t := p.peek()
	if t.kind != word || p.isGlued(t.to) {
		p.unexpectedOrMissing("the name of a task", "needs takes the name of a task, with no quotes")
		return nil
	}
	p.next()
	call := &Call{Node: p.nodeOf(t), Task: p.nameOf(t)}
	if comma := p.peek(); comma.is(",") {
		p.fail(diagnostic.New(diagnostic.Comma, p.placeOf(comma)))
	}
	for _, w := range p.readWords() {
		if strings.HasSuffix(w.Raw, ",") {
			p.fail(diagnostic.New(diagnostic.Comma, after(w.At, len([]rune(w.Raw))-1)))
		}
		argument, ok := w.Argument()
		if !ok {
			p.fail(diagnostic.New(diagnostic.NotExpected, w.At, w.Raw).
				Because("a line has one task, and a value comes after its name, as in env=staging"))
		}
		call.Args = append(call.Args, argument)
	}
	return call
}

// foreignSteps has words of other languages, with what does the same here.
var foreignSteps = map[string]string{
	"while":    "check repeats a command until it works, and for goes over a list",
	"try":      "on error, in the block of a command, says what to do if it fails",
	"until":    "check repeats a command until it works",
	"foreach":  "for goes over a list, as in for app in apps {",
	"switch":   "if, else if and else choose between cases",
	"exit":     "fail \"…\" stops the task",
	"throw":    "fail \"…\" stops the task",
	"raise":    "fail \"…\" stops the task",
	"error":    "fail \"…\" stops the task",
	"depends":  "needs runs another task first",
	"continue": Advice("skip goes to the next item", FormSkip),
	"export":   "env NAME = value changes a variable for the programs of the task",
	"source":   "source changes a shell, and dale has none. env NAME = value changes a variable for the programs of the task",
}

// failStep reports a line that is not a step, and goes over it.
func (p *parser) failStep(t token) {
	defer p.skipStatement()
	at, second := p.placeOf(t), p.look(1)
	cause, isForeign := foreignSteps[t.text]
	setting := p.nextSetting()
	_, last := p.restOfLine()
	switch {
	case t.is("/") && p.at(t.to) == '/':
		comment := strings.TrimSpace(p.piece(t.to+1, p.lineEnd(t.to)))
		p.fail(diagnostic.New(diagnostic.NotInLanguage, p.place(t.from, t.to+1), "//").Because("a comment starts with #").Suggest("# " + comment))
	case t.is("/") && p.at(t.to) == '*':
		p.fail(diagnostic.New(diagnostic.NotInLanguage, p.place(t.from, t.to+1), "/*").Because("a comment starts with # and goes to the end of its line"))
	case t.is("cd"):
		folder := p.piece(second.from, max(second.from, p.trimmed(t.to, p.lineEnd(t.to))))
		p.fail(diagnostic.New(diagnostic.CdNoEffect, at, strings.Trim(folder, `"'`)))
	case p.kindOf(t.text) != 0 && p.missesFamily(t):
	case t.is("let", "var", "const", "local", "set", "declare", "readonly") && p.scan(second.to).is("=", ":"):
		p.fail(diagnostic.New(diagnostic.NotInLanguage, at, t.text).Because("a line that gives a value starts with its name").
			Suggest(p.piece(second.from, p.trimmed(t.from, p.lineEnd(t.from)))))
	case t.is("else"):
		p.unexpected(t, "else goes in the line of the } of an if, as in } else {")
	case t.is("stdin", "stdout"):
		p.fail(diagnostic.New(diagnostic.NoStdinHere, at, t.text, t.text+" goes inside the { } of a run"))
	case setting != "":
		p.unexpected(t, t.text+" goes inside the { } of a command")
	case t.is("needs"):
		p.unexpected(t, "needs is a line of the task itself, and not of a block inside it")
	case t.is("param", "help"):
		p.unexpected(t, t.text+" goes at the start of a task")
	case t.is("$") && !p.isGap(t.to):
		p.readDollarAtom("=")
	case t.is("/", ".", "~") && !p.isGap(t.to):
		to := p.looseEnd(t.from)
		piece := p.piece(t.from, to)
		p.fail(diagnostic.New(diagnostic.NotAStep, p.place(t.from, to), piece, "run "+piece))
	case t.kind != word:
		p.unexpected(t, "a step starts with a word, such as run")
	case isForeign:
		p.fail(diagnostic.New(diagnostic.NotInLanguage, at, t.text).Because(cause))
	case t.is("always", "finally", "trap", "defer"):
		p.failUnknownBlock(t, "")
	case second.kind == sign && p.isGap(second.to) && shellSigns[second.text] != "" && !second.is("{"):
		if second.is("|") {
			p.fail(diagnostic.New(diagnostic.ShellSign, p.placeOf(second), "|").Because("a program reads a value with stdin, in its block"))
		}
		p.failShell(p.placeOf(second), second.text, "")
	case second.kind == sign && foreignPieces[second.text].cause != "":
		p.unexpected(second, "")
	case last == '{' && second.is("{"):
		p.failUnknownBlock(t, t.text)
	default:
		p.failNotAStep(t)
	}
}

func (p *parser) failNotAStep(t token) {
	to := t.to
	if p.isGlued(to) {
		to = p.looseEnd(to)
	}
	if p.at(to) == '(' && p.at(to+1) == ')' {
		to += 2
	}
	name := p.piece(t.from, to)
	d := diagnostic.New(diagnostic.NotAStep, p.place(t.from, to), name, "run "+name)
	if called, ok := strings.CutSuffix(name, "()"); ok {
		p.fail(d.Because("run calls a function, without ( )").Suggest("run " + called))
		return
	}
	known := WordsNow(stepWords)
	if p.part < stepPart {
		known = append(known, "help", "param", "needs")
	}
	if near := diagnostic.Nearest(name, known); near != "" && len(name) > 2 {
		d = d.Suggest(near)
	}
	p.fail(d)
}
