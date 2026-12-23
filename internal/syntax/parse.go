package syntax

import (
	"cmp"
	"maps"
	"slices"
	"strings"

	"github.com/is-equal/dale/internal/diag"
	"github.com/is-equal/dale/internal/lang"
)

// Parse reads the text of a file. The diagnostics are in the order of the file, and a file with one of them
// must not run. path is the name that the errors show, such as tasks.dale.
//
// The tree always exists. A step with an error is not in it, except for diag.TooEarly: a form of a later version
// has its whole node.
func Parse(path, source string) (*File, []diag.Diagnostic) {
	p := newParser(path, source)
	file := &File{Path: path, Source: source}
	for p.skipEmptyLines(); p.pos < len(p.text); p.skipEmptyLines() {
		p.closed, p.unclosed, p.misplaced = false, false, nil
		start := p.pos
		p.readTop(file)
		if p.pos == start {
			p.broken = true
			p.endLine()
		}
	}
	p.reportShellNames()
	file.Comments = p.comments
	slices.SortStableFunc(p.diagnostics, func(a, b diag.Diagnostic) int {
		return cmp.Or(a.Place.Line-b.Place.Line, a.Place.Column-b.Place.Column)
	})
	return file, p.diagnostics
}

// reportShellNames tells $image, which only needs braces, from $API_URL, which no line declares.
func (p *parser) reportShellNames() {
	for _, s := range p.shellNames {
		_, isReady := lang.ReadyValue(s.name)
		if isReady || p.names[0][s.name] || p.names[s.scope][s.name] {
			p.diagnostics = append(p.diagnostics, diag.New(diag.NeedsBraces, s.at, s.name))
			continue
		}
		known := slices.AppendSeq(slices.Collect(maps.Keys(p.names[0])), maps.Keys(p.names[s.scope]))
		slices.Sort(known)
		d := diag.New(diag.ShellVariable, s.at, s.name)
		if near := diag.Nearest(s.name, known); near != "" {
			d = d.Suggest("${" + near + "}")
		}
		p.diagnostics = append(p.diagnostics, d)
	}
}

// readTop reads a line of the top of the file, with the whole block of a task or of a function.
func (p *parser) readTop(file *File) {
	p.atTop = true
	t := p.peek()
	hasTasks := len(file.Tasks)+len(file.Functions) > 0
	switch {
	case p.isAssignment() || t.is("env"):
		if name := p.look(0); hasTasks {
			if t.is("env") && !p.isAssignment() {
				name = p.look(1)
			}
			p.report(diag.New(diag.ValueLate, p.place(t.from, t.to), name.text))
		}
		mistakes := p.mistakes
		if step := p.readStep(); step != nil && mistakes == p.mistakes {
			file.Top = append(file.Top, step)
		}
	case t.is("include"):
		if hasTasks || len(file.Top) > 0 {
			piece := "a task"
			if !hasTasks {
				piece = "a value"
			}
			p.report(diag.New(diag.IncludeLate, p.place(t.from, t.to), piece))
		}
		p.next()
		p.arrives(lang.Include, t.from, t.to)
		include := &Include{Node: p.node(t.from, t.to), Path: p.readOnlyText("include", "the path of the file goes in quotes")}
		if p.endLine() {
			file.Includes = append(file.Includes, include)
		}
	case t.is("task", "function"):
		p.atTop = false
		p.scope++
		p.readDefinition(file)
	case t.is("}"):
		p.unexpected(t, "no block is open here")
		p.closed = false
		p.endLine()
	case t.kind == word && isStepWord(t.text):
		p.fail(diag.New(diag.RunAtTop, p.place(t.from, t.to), t.text))
		p.skipStatement()
	default:
		p.failTop(t)
	}
}

func isStepWord(text string) bool {
	return slices.Contains(stepWords, text)
}

func (p *parser) failTop(t token) {
	if t.kind == word {
		p.fail(diag.New(diag.NotExpected, p.place(t.from, t.to), t.text).
			Because("the top of a file has include, values, env, task and function").
			Suggest(diag.Nearest(t.text, []string{"task", "function", "include", "env"})))
	}
	p.unexpected(t, "the top of a file has include, values, env, task and function")
	p.skipStatement()
}

// The order of the lines of a task.
const (
	helpPart = iota
	paramPart
	needsPart
	stepPart
)

// readDefinition reads a task or a function.
func (p *parser) readDefinition(file *File) {
	keyword := p.next()
	isTask := keyword.is("task")
	task := &Task{Name: p.readDefinedName(keyword)}
	task.Node = p.node(keyword.from, p.pos)
	if lock := p.peek(); isTask && p.accept("lock") {
		p.arrives(lang.Lock, lock.from, lock.to)
		task.Lock = p.readLockName()
	}
	o := p.openBlock(keyword.from, "a "+keyword.text+" keeps its steps inside { }")
	task.Body.Node = o.brace
	mistakes, part := p.mistakes, helpPart
	task.Body.End = p.readLines(o, func() { part = max(part, p.readTaskLine(task, isTask, part)) })
	isEmpty := part == helpPart && task.Help == nil
	if o.isOpen && isEmpty && mistakes == p.mistakes {
		p.reportEmpty(o, p.piece(keyword.from, p.scan(keyword.to).to), "")
	}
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
	if t.kind != word {
		p.unexpectedOrMissing("the name", "a name with no quotes comes after "+keyword.text)
		return Name{}
	}
	if t.is("parallel") {
		p.report(diag.New(diag.Reserved, p.place(t.from, t.to), t.text).Because("needs parallel opens a block"))
	}
	if t.text[0] == '_' {
		p.unexpected(t, "a name starts with a letter")
	}
	p.next()
	return Name{p.node(t.from, t.to), t.text}
}

func (p *parser) readLockName() *Name {
	t := p.peek()
	if t.kind == quoted {
		p.fail(diag.New(diag.LockQuotes, p.place(t.from, t.to)))
	}
	if t.kind != word {
		p.unexpectedOrMissing("the name of the lock", "a name with no quotes comes after lock")
		return nil
	}
	p.next()
	return &Name{p.node(t.from, t.to), t.text}
}

// readTaskLine reads one line of the body, and gives the part of the task that the line belongs to. part is the one
// of the lines above.
func (p *parser) readTaskLine(task *Task, isTask bool, part int) int {
	t := p.peek()
	mistakes := p.mistakes
	switch {
	case p.isAssignment():
	case t.is("help", "needs") && !isTask:
		p.unexpected(t, "only a task has "+t.text)
		p.skipStatement()
		return part
	case t.is("help"):
		if part > helpPart || task.Help != nil {
			p.report(diag.New(diag.HelpLate, p.place(t.from, t.to)))
		}
		p.next()
		task.Help = p.readSentence(t, "dale --help shows the text of help")
		p.endLine()
		return helpPart
	case t.is("param"):
		p.checkOrder(t, part, paramPart)
		if param := p.readParam(); mistakes == p.mistakes {
			task.Params = append(task.Params, param)
		}
		return paramPart
	case p.isEnvDecl():
		p.checkOrder(t, part, paramPart)
		if decl, ok := p.readEnv().(*EnvDecl); ok && mistakes == p.mistakes {
			task.Env = append(task.Env, decl)
		}
		return paramPart
	case t.is("needs"):
		p.checkOrder(t, part, needsPart)
		if needs := p.readNeeds(); mistakes == p.mistakes {
			task.Needs = append(task.Needs, needs)
		}
		return needsPart
	}
	task.Body.Steps = p.addStep(task.Body.Steps)
	return stepPart
}

func (p *parser) isEnvDecl() bool {
	return p.peek().is("env") && p.look(1).kind == word && p.look(2).is(":")
}

func (p *parser) checkOrder(t token, part, own int) {
	if part > own {
		p.report(diag.New(diag.ParamLate, p.place(t.from, t.to), t.text))
	}
}

func (p *parser) readParam() *Param {
	keyword, t := p.next(), p.peek()
	defer p.endLine()
	if t.kind != word || t.text[0] == '_' {
		p.unexpectedOrMissing("the name of the param", "a param is written param name: text")
		return nil
	}
	p.next()
	p.know(t)
	if !p.accept(":") && !p.peek().is("=") {
		p.unexpectedOrMissing(":", "a type or the choices come after :, as in param "+t.text+": text")
	}
	param := &Param{Node: p.node(keyword.from, t.to), Name: Name{p.node(t.from, t.to), t.text}, Type: p.readType(t.text)}
	param.Default = p.readDefault()
	return param
}

func (p *parser) readNeeds() *Needs {
	keyword := p.next()
	needs := &Needs{Node: p.node(keyword.from, keyword.to)}
	if !p.accept("parallel") {
		needs.Calls = []*Call{p.readCall()}
		p.endLine()
		return needs
	}
	needs.Parallel = true
	needs.Node = p.node(keyword.from, p.pos)
	mistakes := p.mistakes
	o := p.openBlock(keyword.from, "")
	p.readLines(o, func() {
		needs.Calls = append(needs.Calls, p.readCall())
		p.endLine()
	})
	if len(needs.Calls) == 0 && mistakes == p.mistakes {
		p.reportEmpty(o, "needs parallel", "")
	}
	p.endLine()
	return needs
}

func (p *parser) readCall() *Call {
	t := p.peek()
	if t.kind != word || p.isGlued(t.to) {
		p.unexpectedOrMissing("the name of a task", "needs takes the name of a task, with no quotes")
		return nil
	}
	p.next()
	call := &Call{Node: p.node(t.from, t.to), Task: Name{p.node(t.from, t.to), t.text}}
	if comma := p.peek(); comma.is(",") {
		p.fail(diag.New(diag.Comma, p.place(comma.from, comma.to)))
	}
	for _, w := range p.readWords() {
		if strings.HasSuffix(w.Raw, ",") && !p.broken {
			p.fail(diag.New(diag.Comma, after(w.At, len([]rune(w.Raw))-1)))
		}
		argument, ok := w.Argument()
		if !ok {
			p.fail(diag.New(diag.NotExpected, w.At, w.Raw).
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
	"continue": "skip goes to the next item",
	"export":   "env NAME = value changes a variable for the programs of the task",
}

// failStep reports a line that is not a step, and goes over it.
func (p *parser) failStep(t token) {
	defer p.skipStatement()
	at, second := p.place(t.from, t.to), p.look(1)
	cause, isForeign := foreignSteps[t.text]
	setting := p.nextSetting()
	_, last := p.restOfLine()
	switch {
	case t.is("else"):
		p.unexpected(t, "else goes in the line of the } of an if, as in } else {")
	case t.is("stdin", "stdout"):
		p.fail(diag.New(diag.NoStdinHere, at, t.text, t.text+" goes inside the { } of a run"))
	case setting != "":
		p.unexpected(t, t.text+" goes inside the { } of a command")
	case t.is("param", "needs", "help"):
		p.unexpected(t, t.text+" goes at the start of a task")
	case t.is("$"):
		p.readDollarAtom("=")
	case t.kind != word && p.isPath(t):
		to := p.looseEnd(t.from)
		piece := p.piece(t.from, to)
		p.fail(diag.New(diag.NotAStep, p.place(t.from, to), piece, "run "+piece))
	case t.kind != word:
		p.unexpected(t, "a step starts with a word, such as run")
	case isForeign:
		p.fail(diag.New(diag.NotInLanguage, at, t.text).Because(cause))
	case t.is("always", "finally", "trap", "defer"):
		p.failUnknownBlock(t)
	case second.kind == sign && p.isGap(second.to) && shellSigns[second.text] != "" && !second.is("{"):
		p.fail(diag.New(diag.ShellSign, p.place(second.from, second.to), second.text).Suggest(shellSigns[second.text]))
	case second.kind == sign && foreignSigns[second.text].cause != "":
		p.unexpected(second, "")
	case last == '{' && second.is("{"):
		p.failUnknownBlock(t)
	default:
		p.failNotAStep(t)
	}
}

func (p *parser) isPath(t token) bool {
	return t.is("/", ".", "~") && !p.isGap(t.to)
}

func (p *parser) failNotAStep(t token) {
	to := t.to
	if p.isGlued(to) {
		to = p.looseEnd(to)
	}
	name := p.piece(t.from, to)
	d := diag.New(diag.NotAStep, p.place(t.from, to), name, "run "+name)
	if near := diag.Nearest(name, stepWords); near != "" {
		d = d.Suggest(near)
	}
	p.fail(d)
}
