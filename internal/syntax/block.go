package syntax

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/is-equal/dale/internal/diag"
	"github.com/is-equal/dale/internal/lang"
)

// maxDepth is a limit of blocks and parentheses inside others, so that no file fills the memory.
const maxDepth = 100

func (p *parser) enter() bool {
	if p.depth == maxDepth {
		t := p.peek()
		p.fail(diag.New(diag.NotExpected, p.place(t.from, t.to), "another level").Because("a file has at most 100 levels"))
		// Nothing after so many levels has a sense.
		p.muted++
		return false
	}
	p.depth++
	return true
}

func (p *parser) leave() { p.depth-- }

func (p *parser) enterBlock() {
	p.blocks++
	p.block = p.blocks
}

// opener is the line that opens a block.
type opener struct {
	from   int
	brace  Node
	isOpen bool
}

// hasBlock tells whether the line opens a block, also if the parser did not understand the rest of the line.
func (p *parser) hasBlock() bool {
	if p.broken {
		_, last := p.restOfLine()
		return last == '{'
	}
	return p.peek().is("{")
}

// openBlock reads the { of a statement and goes to the next line. from is where the statement starts. If the { is
// missing but the lines below look like a block, the block counts as open.
func (p *parser) openBlock(from int, noBlockCause string) opener {
	o := opener{from: from, isOpen: p.hasBlock()}
	t := p.peek()
	switch {
	case p.broken:
	case t.is("{"):
		p.next()
		o.brace = p.node(t.from, t.to)
		if rest := p.peek(); rest.kind != end {
			p.unexpected(rest, "{ is the last sign of its line")
			_, last := p.restOfLine()
			o.isOpen, p.closed = last != '}', false
		}
	case t.kind == end:
		if noBlockCause == "" {
			noBlockCause = "a block opens with { at the end of the line"
		}
		o.isOpen = p.blockFollows(from)
		p.fail(diag.New(diag.NoBlock, p.place(from, p.pos), p.piece(from, p.pos)).Because(noBlockCause))
	default:
		p.unexpected(t, "the line ends with { here")
		_, last := p.restOfLine()
		o.isOpen = last == '{'
	}
	p.endLine()
	if start := p.scan(p.pos); o.isOpen && start.is("{") && p.scan(start.to).kind == end {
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
func (p *parser) readLines(o opener, readLine func()) diag.Place {
	if !o.isOpen {
		return o.brace.At
	}
	if !p.enter() {
		p.pos, p.lineEnded = len(p.text), true
		return o.brace.At
	}
	defer p.leave()
	// The line of a task has its own block already.
	if around := p.block; p.depth > 1 {
		p.enterBlock()
		defer func() { p.block = around }()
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
			return p.place(t.from, t.to)
		}
		start := p.pos
		readLine()
		if p.pos == start {
			p.broken = true
			p.endLine()
		}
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
	// The block looks empty only because the } of another one closed it.
	p.diagnostics = slices.DeleteFunc(p.diagnostics, func(d diag.Diagnostic) bool {
		return d.ID == diag.EmptyBlock && d.Place.Line == p.lineOf(o.from)
	})
	// The } explains the other errors of the block.
	delete(p.reported, p.block)
	p.report(diag.New(diag.OpenBlock, p.place(o.from, p.lineEnd(o.from)), strconv.Itoa(p.lineOf(o.from))).Because(cause))
}

// readBlock reads a block that has only steps. emptyCause says why a block with no step is bad.
func (p *parser) readBlock(from int, name, emptyCause string) Block {
	mistakes := p.mistakes
	o := p.openBlock(from, "")
	block := Block{Node: o.brace}
	block.End = p.readLines(o, func() { block.Steps = p.addStep(block.Steps) })
	if o.isOpen && len(block.Steps) == 0 && mistakes == p.mistakes {
		p.reportEmpty(o, name, emptyCause)
	}
	return block
}

func (p *parser) reportEmpty(o opener, name, cause string) {
	p.report(diag.New(diag.EmptyBlock, p.place(o.from, o.from+len(name)), name).Because(cause))
}

func (p *parser) addStep(steps []Step) []Step {
	mistakes := p.mistakes
	step := p.readStep()
	if step == nil || mistakes != p.mistakes {
		return steps
	}
	return append(steps, step)
}

// skipStatement goes over a line that already has its error, with its block if it opens one.
func (p *parser) skipStatement() {
	p.muted++
	defer func() { p.muted-- }()
	for {
		p.broken = true
		o := p.openBlock(p.pos, "")
		p.readLines(o, p.skipStatement)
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
	block    *Block
}

var settingWords = []string{"stdin", "stdout", "interval", "timeout", "on error", "name"}

// nextSetting gives the setting that the line starts with, or "" if the line is a step.
func (p *parser) nextSetting() string {
	t, second := p.peek(), p.look(1)
	if t.is("on") && second.is("error") {
		return "on error"
	}
	if t.kind != word || p.isAssignment() || !slices.Contains(settingWords, t.text) {
		return ""
	}
	return t.text
}

// readSettings reads the block of a command. owner names the command in the messages, and order has the settings
// that it takes, in the order in which they go.
func (p *parser) readSettings(o opener, owner string, order []string, takesSteps bool) settings {
	s := settings{block: &Block{Node: o.brace}}
	mistakes, last := p.mistakes, -1
	s.block.End = p.readLines(o, func() {
		around := p.inCommand
		p.inCommand = true
		defer func() { p.inCommand = around }()
		t, word := p.peek(), p.nextSetting()
		if word == "" && takesSteps {
			s.block.Steps = p.addStep(s.block.Steps)
			last = len(order)
			return
		}
		rank := slices.Index(order, word)
		if rank < 0 {
			p.refuseSetting(t, word, owner, order)
			return
		}
		if rank == last {
			p.report(diag.New(diag.NotExpected, p.place(t.from, t.to), "another "+word).Because("a command has only one"))
		}
		if rank < last {
			p.report(diag.New(diag.ParamLate, p.place(t.from, t.to), word).
				Because("the order in the block is " + strings.Join(order, ", ") + " and the steps"))
		}
		last = max(last, rank)
		p.readSetting(&s, word)
	})
	if o.isOpen && last < 0 && mistakes == p.mistakes {
		p.reportEmpty(o, p.scan(o.from).text, "")
	}
	return s
}

func (p *parser) refuseSetting(t token, word, owner string, order []string) {
	cause := owner + " takes only " + strings.Join(order, ", ")
	if word == "stdin" || word == "stdout" {
		p.fail(diag.New(diag.NoStdinHere, p.place(t.from, t.to), word, cause))
	}
	p.unexpected(t, cause)
	p.skipStatement()
}

func (p *parser) readSetting(s *settings, word string) {
	t := p.next()
	switch word {
	case "stdin":
		s.stdin = p.readStdin(t)
	case "stdout":
		p.arrives(lang.StdoutFile, t.from, t.to)
		if next := p.peek(); !next.is("file") {
			path := `"…"`
			if next.kind == quoted {
				path = next.text
			}
			p.fail(diag.New(diag.StdoutForm, p.place(t.from, t.to), path))
		}
		p.next()
		s.stdout = p.readOperand("file")
	case "interval":
		s.interval = p.readDuration()
	case "timeout":
		s.timeout = p.readDuration()
	case "name":
		s.name = p.readOnlyText(word, "the name appears in front of each line of the program")
	case "on error":
		p.next()
		block := p.readBlock(t.from, word, "the failure would disappear")
		s.onError = &block
	}
	p.endLine()
}

func (p *parser) readStdin(t token) *Stdin {
	stdin := &Stdin{Node: p.node(t.from, t.to)}
	if p.peek().is("file") && p.look(1).kind != end {
		p.next()
		stdin.File, stdin.Value = true, p.readOperand("file")
		return stdin
	}
	stdin.Value = p.readAtom("stdin")
	return stdin
}
