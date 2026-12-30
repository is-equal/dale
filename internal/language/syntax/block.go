package syntax

import (
	"fmt"
	"slices"
	"strings"

	"github.com/is-equal/dale/internal/diagnostic"
)

// maxDepth is a limit of blocks and parentheses inside others, so that no file fills the memory.
const maxDepth = 100

func (p *parser) enter() bool {
	if p.depth == maxDepth {
		p.fail(diagnostic.Unexpected(p.placeOf(p.peek()), "another level").Because("a file has at most 100 levels"))
		return false
	}
	p.depth++
	return true
}

func (p *parser) leave() { p.depth-- }

// opener is the line that opens a block.
type opener struct {
	from   int
	brace  Node
	isOpen bool
	// isInline tells whether something comes after the {, so that the } goes on the same line.
	isInline bool
	// around is what inline was before the block.
	around int
	// known and mistakes count the diagnostics and the mistakes from before the block.
	known, mistakes int
}

// hasBlock tells whether the line opens a block, also if the parser did not understand the rest of the line.
func (p *parser) hasBlock() bool {
	if p.broken {
		_, last := p.restOfLine()
		return last == '{'
	}
	return p.peek().is("{")
}

// oneStep is the cause of the error of a second step in a block of one line.
const oneStep = "a block on one line has one step. For more, give each step its own line, and close the block with } below them"

const questionLines = "a question that takes several lines goes inside ( )"

// isLineOver tells whether nothing comes after pos on its line, not even the } of a block that opened there.
func (p *parser) isLineOver(pos int) bool { return p.isEnd(p.gap(pos)) }

// openBlock reads the { of a statement. If nothing comes after it, it also goes to the next line. from is where the
// statement starts. If the { is missing but the lines below look like a block, the block counts as open.
func (p *parser) openBlock(from int) opener {
	o := opener{from: from, isOpen: p.hasBlock(), around: p.inline, known: len(p.diagnostics), mistakes: p.mistakes}
	t := p.peek()
	switch {
	case p.broken:
	case t.is("{"):
		p.next()
		o.brace = p.nodeOf(t)
		if !p.isLineOver(p.pos) {
			o.isInline = true
			return o
		}
		if p.inline > 0 {
			p.reportOpenLine()
		}
	case t.kind == end:
		cause := "a block opens with { at the end of the line"
		if statement := p.scan(from); statement.is("task", "function") {
			cause = "a " + statement.text + " keeps its steps inside { }"
		}
		o.isOpen = p.isLineOver(p.pos) && p.blockFollows(from)
		if below := p.scan(p.nextLine(p.gap(p.pos))); o.isOpen && below.is("and", "or") {
			cause, o.isOpen = questionLines, false // that line has the { of the block
		}
		p.fail(diagnostic.New(diagnostic.NoBlock, p.place(from, p.pos), p.piece(from, p.pos)).WithCause(diagnostic.Outside(cause)))
	default:
		cause := "the line ends with { here"
		if p.scan(from).is("needs") {
			cause = "write one name on each line, inside { }"
		}
		p.unexpected(t, cause)
		o.isOpen = p.hasBlock()
	}
	if o.isOpen {
		p.inline = 0
	}
	p.endLine()
	if start := p.scan(p.pos); o.isOpen && start.is("{") && p.scan(start.to).kind == end {
		if o.brace.At.Line > 0 {
			p.report(diagnostic.New(diagnostic.NotExpected, p.placeOf(start), start.text).Because("the line above already opens the block"))
		}
		p.next()
		p.endLine()
	}
	p.lineEnded = !o.isOpen
	return o
}

// blockFollows tells whether the next line is a { alone or the } of the statement, or has more indentation than it.
func (p *parser) blockFollows(from int) bool {
	pos := p.nextLine(p.gap(p.pos))
	for pos < len(p.text) && p.isEnd(p.skipBlanks(pos)) {
		pos = p.nextLine(pos)
	}
	start := p.skipBlanks(pos)
	return p.at(start) == '{' || p.at(start) == '}' && p.column(start) == p.indentation(from) || p.column(start) > p.indentation(from)
}

func (p *parser) column(pos int) int {
	return pos - p.lineStarts[p.lineOf(pos)-1]
}

func (p *parser) indentation(pos int) int {
	return p.column(p.skipBlanks(p.lineStarts[p.lineOf(pos)-1]))
}

// readLines reads the lines of an open block, up to its }, and gives the place of the }.
func (p *parser) readLines(o opener, readLine func()) diagnostic.Place {
	defer func() { p.inline = o.around }()
	if !o.isOpen {
		return o.brace.At
	}
	if !p.enter() {
		// Nothing after so many blocks has a sense.
		p.stop(p.pos)
		p.lineEnded = true
		return o.brace.At
	}
	defer p.leave()
	// The line of a task has the errors of its block already.
	if around := p.reported; p.depth > 1 {
		p.reported = false
		defer func() { p.reported = around }()
	}
	if o.isInline {
		if at, isOver := p.readInline(o, readLine); isOver {
			return at
		}
	}
	for {
		if p.closed {
			p.closed, p.lineEnded = false, true
			return p.place(p.pos, p.pos)
		}
		p.skipEmptyLines()
		if p.pos >= len(p.text) || p.startsDefinition() && !p.isInside(o) {
			p.reportUnclosed(o)
			p.lineEnded = true
			return p.place(p.pos, p.pos)
		}
		if t := p.peek(); t.is("}") {
			p.next()
			if p.misplaced == nil && p.column(t.from) < p.indentation(o.from) {
				p.misplaced = &o
			}
			return p.placeOf(t)
		}
		p.readStatement(readLine)
	}
}

// readInline reads the step of a block on one line and its }. If the } is missing and the lines below still belong to the
// block, it goes to them, and isOver is false.
func (p *parser) readInline(o opener, readLine func()) (at diagnostic.Place, isOver bool) {
	p.inline++
	if p.at(p.gap(p.pos)) != '}' {
		p.readStatement(readLine)
	}
	to := p.gap(p.pos)
	if p.at(to) == '}' {
		p.pos = to + 1
		return p.place(to, to+1), true
	}
	p.reportOpenLine()
	if !p.blockFollows(o.from) {
		return p.place(p.pos, p.pos), true
	}
	p.inline = 0
	p.endLine()
	return diagnostic.Place{}, false
}

// reportOpenLine reports a line that opens a block, has a step after the { and does not close it.
func (p *parser) reportOpenLine() {
	to := p.gap(p.pos)
	p.report(diagnostic.New(diagnostic.MissingPart, p.place(to, to+1), "}").
		Because("a block with a step beside its { ends on the same line. For more steps, give each one its own line"))
}

// readStatement reads a statement, and goes over its line if the reader did not move.
func (p *parser) readStatement(read func()) {
	start := p.pos
	defer func(around int, contexts []context) { p.statement, p.contexts = around, contexts }(p.statement, p.contexts)
	p.statement, p.contexts = p.skipBlanks(start), nil
	// A step in a block of one line can come after the end of the statement around it, which owns the line.
	isFirst := p.skipBlanks(p.lineStarts[p.lineOf(p.statement)-1]) == p.statement
	if line := p.lineOf(p.statement); isFirst && !p.inJSON && (len(p.lineScopes) == 0 || p.lineScopes[len(p.lineScopes)-1].line < line) {
		p.lineScopes = append(p.lineScopes, lineScope{line, p.scope})
	}
	before, laterForms := p.mistakes, p.laterForms
	read()
	p.closeContexts(before, laterForms)
	if p.pos == start {
		p.broken = true
		p.endLine()
	}
}

// startsDefinition tells whether a task or a function starts here. Inside a block, it means that a } is missing, unless
// the line is inside the block.
func (p *parser) startsDefinition() bool {
	return p.peek().is("task", "function") && p.look(1).kind == word
}

// isInside tells whether the line here has more indentation than the line that opens the block. A task written there is
// inside another one, and its } is not missing.
func (p *parser) isInside(o opener) bool {
	return p.indentation(p.pos) > p.indentation(o.from)
}

func (p *parser) reportUnclosed(o opener) {
	if p.unclosed {
		return
	}
	p.unclosed = true
	cause := ""
	if p.pos < len(p.text) {
		p.owed = p.depth
		cause = fmt.Sprintf("line %d starts another one", p.lineOf(p.pos))
	}
	if p.misplaced != nil {
		o = *p.misplaced
	}
	line := p.lineOf(o.from)
	if !p.isQuiet() {
		// The block looks empty only because the } of another one closed it.
		isAboutBlock := func(d diagnostic.Problem) bool { return d.ID == diagnostic.EmptyBlock && d.Place.Line == line }
		p.diagnostics = append(p.diagnostics[:o.known], slices.DeleteFunc(p.diagnostics[o.known:], isAboutBlock)...)
	}
	// The } explains the other errors of the block.
	p.reported = false
	p.report(diagnostic.Make(diagnostic.OpenBlock, p.place(o.from, p.lineEnd(o.from)), diagnostic.Count(line)).WithCause(diagnostic.Outside(cause)))
}

// readBlock reads the lines of a block that must have one or more. name is its statement, for the error of an empty
// one.
func (p *parser) readBlock(o opener, name string, readLine func()) Block {
	isEmpty := true
	end := p.readLines(o, func() {
		isEmpty = false
		readLine()
	})
	if o.isOpen && isEmpty && o.mistakes == p.mistakes {
		empty := diagnostic.New(diagnostic.EmptyBlock, p.place(o.from, o.from+len(name)), name)
		if name == "on error" {
			empty = empty.Because("the failure would disappear")
		}
		if name == "check" {
			empty = empty.Because("a check needs a timeout, as in timeout 1m")
		}
		p.report(empty)
	}
	return Block{Node: o.brace, End: end}
}

// readSteps reads a block that has only steps.
func (p *parser) readSteps(from int, name string) Block {
	var steps []Step
	block := p.readBlock(p.openBlock(from), name, func() { steps = appendRight(p, steps, p.readStep) })
	block.Steps = steps
	return block
}

// appendRight reads a piece and adds it to the others, unless it has an error.
func appendRight[T any](p *parser, pieces []T, read func() T) []T {
	mistakes := p.mistakes
	piece := read()
	if mistakes != p.mistakes {
		return pieces
	}
	return append(pieces, piece)
}

// skipStatement goes over a line that already has its error, with its block if it opens one. Each line of it ends broken,
// so endLine notes what it does not read.
func (p *parser) skipStatement() {
	around := p.skipping
	p.skipping = true
	defer func() { p.skipping = around }()
	for {
		p.broken = true
		p.readLines(p.openBlock(p.pos), p.skipStatement)
		p.goToElse()
		if !p.peek().is("else") {
			p.endLine()
			return
		}
	}
}

// settings is what the block of a command can have before its steps.
type settings struct {
	stdin    *Stdin
	stdout   Expr
	interval *Duration
	timeout  *Duration
	onError  *Block
	name     *Text
	// block is nil if the command has no block.
	block *Block
}

var settingWords = []string{"stdin", "stdout", "interval", "timeout", "on error", "name"}

// nextSetting gives the setting that the line starts with, or "" if the line is a step.
func (p *parser) nextSetting() string {
	t := p.peek()
	if t.is("on") && p.look(1).is("error") {
		return "on error"
	}
	if t.is("name") && p.isAssignment() || !slices.Contains(settingWords, t.text) {
		return ""
	}
	return t.text
}

// readSettings reads the block of a command, if it has one. owner names the command in the messages, and taken has the
// settings that it takes. They go in any order, but before the steps, because a step runs only after the command.
func (p *parser) readSettings(from int, owner string, takesSteps bool, taken ...string) settings {
	var s settings
	if !p.hasBlock() {
		return s
	}
	if p.hasWrongBlock { // its steps are of an on error, so an error about them says nothing new
		around := p.skipping
		p.skipping, p.hasWrongBlock = true, false
		defer func() { p.skipping = around }()
	}
	seen, inCommand, assignStart := map[string]bool{}, p.inCommand, p.assignStart
	shown := strings.Join(slices.DeleteFunc(slices.Clone(taken), func(word string) bool {
		return word == "stdout" && !Arrived(FormStdoutFile)
	}), ", ")
	var steps []Step
	hasStep := false
	o := p.openBlock(from)
	block := p.readBlock(o, p.scan(from).text, func() {
		p.inCommand = true
		t, word := p.peek(), p.nextSetting()
		if o.isInline && word == "" && !isStepWord(t.text) && !p.isAssignment() {
			p.fail(diagnostic.Unexpected(o.brace.At, "{").WithCause(diagnostic.Concat(diagnostic.Say("here { opens the block of the command, and "), diagnostic.Outside(p.piece(t.from, max(t.to, t.from+1))), diagnostic.Say(" is no step. A program needs run before its name, and a { of the program needs quotes"))))
			return
		}
		if word == "" && takesSteps {
			steps, hasStep = appendRight(p, steps, p.readStep), true
			return
		}
		if !slices.Contains(taken, word) {
			next := diagnostic.Text{}
			if hasBrace := o.brace.At.Line > 0; hasBrace && owner == captureOwner && word == "stdin" {
				next = p.stdinInBlock(p.code(assignStart, from), from, p.posOf(o.brace.At))
			}
			p.refuseSetting(t, word, owner+" takes only "+shown, next)
			return
		}
		if seen[word] {
			p.report(diagnostic.New(diagnostic.NotExpected, p.placeOf(t), "another "+word).Because("a command has only one"))
		}
		if hasStep {
			p.report(diagnostic.New(diagnostic.ParamLate, p.placeOf(t), word).
				WithCause(diagnostic.Concat(diagnostic.Say("the steps of the block run after the command, so "), diagnostic.Outside(shown), diagnostic.Say(" go before them"))))
		}
		seen[word] = true
		p.readSetting(&s, word)
	})
	p.inCommand = inCommand
	block.Steps = steps
	s.block = &block
	return s
}

func (p *parser) refuseSetting(t token, word, cause string, next diagnostic.Text) {
	if word == "stdin" || word == "stdout" {
		p.fail(diagnostic.New(diagnostic.NoStdinHere, p.placeOf(t), word, cause).WithNext(next))
	}
	if word == "on error" {
		p.fail(diagnostic.Unexpected(p.place(t.from, p.look(1).to), "on error").WithCause(diagnostic.Outside(cause)).WithNext(next))
	}
	p.unexpected(t, cause)
	p.skipStatement()
}

// stdinInBlock gives the lines that do the same as name = run … { with a stdin, which only a run alone takes. name goes up
// to the =, from is where the command starts, and to is its {.
func (p *parser) stdinInBlock(name string, from, to int) diagnostic.Text {
	end, _ := p.restOfLine()
	setting := p.code(p.peek().from, end)
	// The parser does not know the functions of the file. A function takes no stdin and has no @output.
	return diagnostic.FromFile("if run calls a function, put stdin inside the function. If it starts a program, keep the other lines of the block and write:\n" +
		p.code(from, to) + " {\n  " + setting + "\n  " + name + " @output\n}")
}

func (p *parser) readSetting(s *settings, word string) {
	t := p.next()
	switch word {
	case "stdin":
		s.stdin = p.readStdin(t)
	case "stdout":
		s.stdout = p.readStdout(t)
	case "interval":
		s.interval = p.readDuration()
	case "timeout":
		s.timeout = p.readDuration()
	case "name":
		s.name = p.readOnlyText(word, "the name appears in front of each line of the program")
	case "on error":
		p.next()
		block := p.readSteps(t.from, word)
		s.onError = &block
	}
	p.endLine()
}

func (p *parser) readStdin(t token) *Stdin {
	if p.accept("file") {
		return &Stdin{Node: p.nodeOf(t), File: true, Value: p.readOperand("file")}
	}
	return &Stdin{Node: p.nodeOf(t), Value: p.readAtom("stdin")}
}

func (p *parser) readStdout(t token) Expr {
	p.arrives(FormStdoutFile, p.placeOf(t))
	if next := p.peek(); !next.is("file") {
		path := `"…"`
		if next.kind == quoted {
			path = next.text
		}
		d := diagnostic.New(diagnostic.StdoutForm, p.placeOf(t), path)
		if !Arrived(FormStdoutFile) {
			d = d.WithCause(diagnostic.Outside(Advice("a program writes to a file with stdout file "+path, FormStdoutFile))).Suggest("")
		}
		p.fail(d)
	}
	p.next()
	return p.readOperand("file")
}
