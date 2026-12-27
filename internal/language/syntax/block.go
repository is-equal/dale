package syntax

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/is-equal/dale/internal/diagnostic"
)

// maxDepth is a limit of blocks and parentheses inside others, so that no file fills the memory.
const maxDepth = 100

func (p *parser) enter() bool {
	if p.depth == maxDepth {
		p.fail(diagnostic.New(diagnostic.NotExpected, p.placeOf(p.peek()), "another level").Because("a file has at most 100 levels"))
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

// blockLines is the cause of the error of a block in one line.
const blockLines = "{ is the last sign of its line, and each step has its own line"

// openBlock reads the { of a statement and goes to the next line. from is where the statement starts. If the { is
// missing but the lines below look like a block, the block counts as open.
func (p *parser) openBlock(from int) opener {
	o := opener{from: from, isOpen: p.hasBlock(), known: len(p.diagnostics), mistakes: p.mistakes}
	t := p.peek()
	switch {
	case p.broken:
	case t.is("{"):
		p.next()
		o.brace = p.nodeOf(t)
		if rest := p.peek(); rest.kind != end {
			p.unexpected(rest, blockLines)
			_, last := p.restOfLine()
			o.isOpen, p.closed = last != '}', false
		}
	case t.kind == end:
		cause := "a block opens with { at the end of the line"
		if statement := p.scan(from); statement.is("task", "function") {
			cause = "a " + statement.text + " keeps its steps inside { }"
		}
		o.isOpen = p.blockFollows(from)
		p.fail(diagnostic.New(diagnostic.NoBlock, p.place(from, p.pos), p.piece(from, p.pos)).Because(cause))
	default:
		cause := "the line ends with { here"
		if p.scan(from).is("needs") {
			cause = "write one name on each line, inside { }"
		}
		p.unexpected(t, cause)
		o.isOpen = p.hasBlock()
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

// blockFollows tells whether the next line is a { alone, or has more indentation than the statement.
func (p *parser) blockFollows(from int) bool {
	pos := p.nextLine(p.gap(p.pos))
	for pos < len(p.text) && p.isEnd(p.skipBlanks(pos)) {
		pos = p.nextLine(pos)
	}
	start := p.skipBlanks(pos)
	return p.at(start) == '{' || p.column(start) > p.indentation(from)
}

func (p *parser) column(pos int) int {
	return pos - p.lineStarts[p.lineOf(pos)-1]
}

func (p *parser) indentation(pos int) int {
	return p.column(p.skipBlanks(p.lineStarts[p.lineOf(pos)-1]))
}

// readLines reads the lines of an open block, up to its }, and gives the place of the }.
func (p *parser) readLines(o opener, readLine func()) diagnostic.Place {
	if !o.isOpen {
		return o.brace.At
	}
	if !p.enter() {
		// Nothing after so many blocks has a sense.
		p.pos, p.stopped, p.lineEnded = len(p.text), true, true
		return o.brace.At
	}
	defer p.leave()
	// The line of a task has the errors of its block already.
	if around := p.reported; p.depth > 1 {
		p.reported = false
		defer func() { p.reported = around }()
	}
	for {
		if p.closed {
			p.closed, p.lineEnded = false, true
			return p.place(p.pos, p.pos)
		}
		p.skipEmptyLines()
		if p.pos >= len(p.text) || p.startsDefinition() {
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

// readStatement reads a statement, and goes over its line if the reader did not move.
func (p *parser) readStatement(read func()) {
	start := p.pos
	read()
	if p.pos == start {
		p.broken = true
		p.endLine()
	}
}

// startsDefinition tells whether a task or a function starts here. Inside a block, it means that a } is missing.
func (p *parser) startsDefinition() bool {
	return p.peek().is("task", "function") && p.look(1).kind == word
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
	p.report(diagnostic.New(diagnostic.OpenBlock, p.place(o.from, p.lineEnd(o.from)), strconv.Itoa(line)).Because(cause))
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

// skipStatement goes over a line that already has its error, with its block if it opens one.
func (p *parser) skipStatement() {
	around := p.skipping
	p.skipping = true
	defer func() { p.skipping = around }()
	for {
		p.broken = true
		p.readLines(p.openBlock(p.pos), p.skipStatement)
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
	seen, inCommand := map[string]bool{}, p.inCommand
	shown := strings.Join(slices.DeleteFunc(slices.Clone(taken), func(word string) bool {
		return word == "stdout" && !Arrived(FormStdoutFile)
	}), ", ")
	var steps []Step
	hasStep := false
	o := p.openBlock(from)
	block := p.readBlock(o, p.scan(from).text, func() {
		p.inCommand = true
		t, word := p.peek(), p.nextSetting()
		if word == "" && takesSteps {
			steps, hasStep = appendRight(p, steps, p.readStep), true
			return
		}
		if !slices.Contains(taken, word) {
			next := diagnostic.Text{}
			if hasBrace := o.brace.At.Line > 0; hasBrace && owner == captureOwner && (word == "on error" || word == "stdin") {
				next = p.outputInBlock(from, p.posOf(o.brace.At), word)
			}
			p.refuseSetting(t, word, owner+" takes only "+shown, next)
			return
		}
		if seen[word] {
			p.report(diagnostic.New(diagnostic.NotExpected, p.placeOf(t), "another "+word).Because("a command has only one"))
		}
		if hasStep {
			p.report(diagnostic.New(diagnostic.ParamLate, p.placeOf(t), word).
				Because("the steps of the block run after the command, so " + shown + " go before them"))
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
		p.fail(diagnostic.New(diagnostic.NotExpected, p.place(t.from, p.look(1).to), word).Because(cause).WithNext(next))
	}
	p.unexpected(t, cause)
	p.skipStatement()
}

// outputInBlock gives the lines that do the same as name = run … { with a setting that only a run alone takes. from is
// where the command starts, and to is its {.
func (p *parser) outputInBlock(from, to int, word string) diagnostic.Text {
	name := strings.TrimSpace(p.piece(p.lineStarts[p.lineOf(from)-1], from))
	setting := "on error {\n    " + name + ` "…"` + "\n  }"
	if word == "stdin" {
		at := p.peek().from
		setting = strings.TrimSpace(p.piece(at, p.lineEnd(at)))
	}
	return diagnostic.FromFile("start the program in its own line, and take its output in the block:\n" +
		strings.TrimSpace(p.piece(from, to)) + " {\n  " + setting + "\n  " + name + " @output\n}")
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
			d = d.Because(Advice("a program writes to a file with stdout file "+path, FormStdoutFile)).Suggest("")
		}
		p.fail(d)
	}
	p.next()
	return p.readOperand("file")
}
