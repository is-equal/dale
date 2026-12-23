package syntax

import (
	"cmp"
	"fmt"
	"slices"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/is-equal/dale/internal/diag"
	"github.com/is-equal/dale/internal/lang"
)

type kind int

const (
	end kind = iota // the end of the line, or a comment
	word
	number
	version
	wildcard
	duration
	badNumber // digits with something glued, such as 10MB
	quoted    // a text, from its quotes to its quotes
	sign
)

type token struct {
	kind     kind
	text     string
	from, to int
}

func (t token) is(texts ...string) bool {
	return (t.kind == word || t.kind == sign) && slices.Contains(texts, t.text)
}

// parser reads the file from left to right. Commands have words and patterns have their own signs, so each
// function of the grammar reads the text in its own way from pos.
type parser struct {
	path       string
	text       []rune
	lineStarts []int
	pos        int

	diagnostics []diag.Diagnostic
	comments    []Comment
	// reported is true if the innermost { } around pos, or the top of the file, already has an error. A block shows
	// only its first mistake, because the others are often an effect of it.
	reported bool

	// broken is true from an error until the end of its line. The rest of the line then looks empty, so one
	// mistake gives one error.
	broken bool
	// muted is above 0 while the parser reads something that already has an error.
	muted int
	// closed is true after a } at the end of a step, which is an error but does close the block.
	closed bool
	// lineEnded is true if a block took the line break of its statement, because its } is missing or is at
	// the end of a step.
	lineEnded bool
	// mistakes counts the errors, except the forms of a later version.
	mistakes int
	// misplaced is the first block whose } has another indentation. If a } is missing, it is the likely one.
	misplaced *opener
	unclosed  bool
	// owed counts the } that are left over because a task started before the end of another one.
	owed        int
	tabReported bool
	depth       int
	// inCommand is true for the lines inside the { } of a command.
	inCommand bool
	// part is the furthest part of the task that the lines above reached.
	part taskPart

	// atTop is true outside tasks and functions, where no line can use the computer.
	atTop bool
	// scope is 0 at the top of the file, and another number in each task and function.
	scope      int
	names      map[int]map[string]valueKind
	shellNames []shellName
}

// valueKind is what the parser knows about a value, to choose between text and list in a suggestion.
type valueKind int

const (
	someValue valueKind = iota + 1
	textValue
	listValue
)

// shellName is a $name. Only the end of the file tells whether a value has the name.
type shellName struct {
	name  string
	at    diag.Place
	scope int
	// plain tells whether the name goes there without ${ }.
	plain bool
}

func newParser(path, source string) *parser {
	p := &parser{path: path, text: []rune(source), lineStarts: []int{0}, names: map[int]map[string]valueKind{}}
	for i, r := range p.text {
		if r == '\n' {
			p.lineStarts = append(p.lineStarts, i+1)
		}
	}
	if !utf8.ValidString(source) {
		p.report(diag.New(diag.NotUTF8, diag.Place{File: path, Line: 1, Column: 1, Width: 1}, path))
	}
	if p.at(0) == '\ufeff' {
		p.reportHidden(0, "Save the file as UTF-8 without BOM")
		p.pos = 1
	}
	if end := slices.Index(p.text, '\r'); end >= 0 && len(p.lineStarts) == 1 && end < len(p.text)-1 {
		p.reportHidden(end, `A line ends with \n or with \r\n`)
		p.pos = len(p.text)
	}
	return p
}

// isHidden tells whether nobody can see the character, or see that it is not a common space.
func isHidden(r rune) bool {
	return r != ' ' && r != '\t' && r != '\n' && (unicode.IsSpace(r) || unicode.Is(unicode.Cf, r) || unicode.IsControl(r))
}

// hiddenIn finds a character that nobody can see in a piece or right after it, outside quotes.
func (p *parser) hiddenIn(at diag.Place) int {
	from := p.posOf(at)
	for pos := from; pos <= from+at.Width && pos < len(p.text) && !p.isLineBreak(pos) && p.at(pos) != '"'; pos++ {
		if isHidden(p.at(pos)) {
			return pos
		}
	}
	return -1
}

var hiddenNames = map[rune]string{
	'\ufeff': "a BOM", '\u00a0': "a no-break space", '\u200b': "a zero-width space", '\r': "a carriage return",
}

func (p *parser) reportHidden(pos int, advice string) {
	name := cmp.Or(hiddenNames[p.at(pos)], "a character that nobody can see")
	p.keep(diag.New(diag.HiddenSign, p.place(pos, pos+1), fmt.Sprintf("%s, U+%04X. %s", name, p.at(pos), advice)))
}

func (p *parser) lineOf(pos int) int {
	return sort.SearchInts(p.lineStarts, pos+1)
}

func (p *parser) place(from, to int) diag.Place {
	line := p.lineOf(from)
	if line < len(p.lineStarts) {
		to = min(to, p.lineStarts[line]-1)
	}
	return diag.Place{File: p.path, Line: line, Column: from - p.lineStarts[line-1] + 1, Width: max(1, to-from)}
}

func (p *parser) posOf(at diag.Place) int { return p.lineStarts[at.Line-1] + at.Column - 1 }

func (p *parser) node(from, to int) Node { return Node{p.place(from, to)} }

func (p *parser) placeOf(t token) diag.Place { return p.place(t.from, t.to) }
func (p *parser) nodeOf(t token) Node        { return p.node(t.from, t.to) }
func (p *parser) nameOf(t token) Name        { return Name{p.nodeOf(t), t.text} }

func (p *parser) raw(from, to int) string {
	return string(p.text[from:min(to, len(p.text))])
}

// piece gives a part of the file for a message, short and on one line.
func (p *parser) piece(from, to int) string {
	text, _, cut := strings.Cut(p.raw(from, to), "\n")
	runes := []rune(strings.Map(func(r rune) rune {
		if isHidden(r) || r == '\t' {
			return ' '
		}
		return r
	}, text))
	if len(runes) > 60 {
		runes, cut = runes[:60], true
	}
	if cut {
		return string(runes) + "…"
	}
	return string(runes)
}

func (p *parser) at(pos int) rune {
	if pos < 0 || pos >= len(p.text) {
		return 0
	}
	return p.text[pos]
}

func (p *parser) report(d diag.Diagnostic) {
	if d.ID == diag.TooEarly {
		if p.muted == 0 && !p.broken {
			p.diagnostics = append(p.diagnostics, d)
		}
		return
	}
	if hidden := p.hiddenIn(d.Place); hidden >= 0 && p.muted == 0 && !p.broken {
		p.reportHidden(hidden, "Use a common space, or nothing")
		return
	}
	p.keep(d)
}

func (p *parser) keep(d diag.Diagnostic) {
	p.mistakes++
	if p.takesError() {
		p.diagnostics = append(p.diagnostics, d)
	}
}

// takesError tells whether the block still has no error, and counts the one that comes.
func (p *parser) takesError() bool {
	if p.muted > 0 || p.broken || p.reported {
		return false
	}
	p.reported = true
	return true
}

// fail reports an error after which the rest of the line has no sense.
func (p *parser) fail(d diag.Diagnostic) {
	p.report(d)
	p.broken = true
}

// arrives reports a form of a later version, once for each line.
func (p *parser) arrives(form lang.Form, at diag.Place) {
	if lang.Arrived(form) {
		return
	}
	if last := len(p.diagnostics) - 1; last >= 0 && p.diagnostics[last].ID == diag.TooEarly && p.diagnostics[last].Place.Line == at.Line {
		return
	}
	p.report(diag.New(diag.TooEarly, at, form.Name(), lang.Since(form).String()))
}

func isLetter(r rune) bool { return r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' }
func isDigit(r rune) bool  { return r >= '0' && r <= '9' }
func isNamed(r rune) bool  { return isLetter(r) || isDigit(r) || r == '-' || r == '_' }
func isBlank(r rune) bool  { return r == ' ' || r == '\t' }

func (p *parser) isLineBreak(pos int) bool {
	return p.at(pos) == '\n' || p.at(pos) == '\r' && p.at(pos+1) == '\n'
}

// isEnd tells whether a line ends at pos, also with a comment. A # that is glued to another sign is text.
func (p *parser) isEnd(pos int) bool {
	if pos >= len(p.text) || p.isLineBreak(pos) {
		return true
	}
	return p.at(pos) == '#' && (pos == 0 || isBlank(p.at(pos-1)) || p.at(pos-1) == '\n')
}

func (p *parser) isGap(pos int) bool {
	return p.isEnd(pos) || isBlank(p.at(pos)) || p.at(pos) == '\\' && p.joined(pos) >= 0
}

func (p *parser) skipBlanks(pos int) int {
	for isBlank(p.at(pos)) {
		pos++
	}
	return pos
}

// joined gives where the next line starts, if the \ at pos joins it to this one, or -1.
func (p *parser) joined(pos int) int {
	next := p.skipBlanks(pos + 1)
	if !p.isEnd(next) {
		return -1
	}
	return p.nextLine(next)
}

// lineEnd gives the line break of the line, or the end of the file.
func (p *parser) lineEnd(pos int) int {
	for pos < len(p.text) && !p.isLineBreak(pos) {
		pos++
	}
	return pos
}

func (p *parser) nextLine(pos int) int {
	line := p.lineOf(pos)
	if line == len(p.lineStarts) {
		return len(p.text)
	}
	return p.lineStarts[line]
}

// gap gives where the next piece of the line starts.
func (p *parser) gap(pos int) int {
	for {
		pos = p.skipBlanks(pos)
		if p.at(pos) != '\\' {
			return pos
		}
		next := p.joined(pos)
		if next < 0 {
			return pos
		}
		pos = next
	}
}

// cross goes over the gap in front of the next piece, and reports what is wrong in it.
func (p *parser) cross() {
	to := p.gap(p.pos)
	for p.pos < to {
		if p.at(p.pos) == '\t' {
			p.reportTab(p.pos)
		}
		if p.at(p.pos) == '\\' {
			if p.checkJoin(p.pos); p.broken {
				return
			}
			p.pos = p.joined(p.pos)
			continue
		}
		p.pos++
	}
}

// reportTab reports the first tab only, because the others have the same fix.
func (p *parser) reportTab(pos int) {
	if p.tabReported || p.muted > 0 {
		return
	}
	p.tabReported = true
	p.mistakes++
	p.diagnostics = append(p.diagnostics, diag.New(diag.Tab, p.place(pos, pos+1)))
}

func (p *parser) checkJoin(pos int) {
	next := p.joined(pos)
	if !p.isLineBreak(pos + 1) {
		p.report(diag.New(diag.BadContinuation, p.place(pos, pos+1)))
		return
	}
	start := p.skipBlanks(next)
	if !p.isEnd(start) {
		return
	}
	cause := `\ joins the next line, and it is empty`
	if p.at(start) == '#' {
		cause = `\ joins the next line, and it is a comment`
	}
	p.fail(diag.New(diag.BadContinuation, p.place(pos, pos+1)).Because(cause))
	for next < len(p.text) && p.isEnd(p.skipBlanks(next)) {
		next = p.nextLine(next)
	}
	// Lines with more indentation still belong to this one.
	if p.column(p.skipBlanks(next)) > p.indentation(pos) {
		p.pos = next
	}
}

func (p *parser) peek() token {
	if p.broken || p.lineEnded {
		return token{from: p.pos, to: p.pos}
	}
	return p.scan(p.pos)
}

// look gives the token that comes after n others.
func (p *parser) look(n int) token {
	t := p.peek()
	for ; n > 0 && t.kind != end; n-- {
		t = p.scan(t.to)
	}
	return t
}

func (p *parser) next() token {
	if !p.broken && !p.lineEnded {
		p.cross()
	}
	t := p.peek()
	p.pos = t.to
	return t
}

// accept goes over a word or a sign if it comes next.
func (p *parser) accept(text string) bool {
	if !p.peek().is(text) {
		return false
	}
	p.next()
	return true
}

// expect goes over a word or a sign that must come next. cause is for the error if it does not.
func (p *parser) expect(text, cause string) {
	if !p.accept(text) {
		p.unexpectedOrMissing(text, cause)
	}
}

var longSigns = []string{"==", "!=", "<=", ">=", "&&", "||", ">>", "<<", "+=", "-=", "++"}

func (p *parser) token(kind kind, from, to int) token {
	return token{kind, p.raw(from, to), from, to}
}

// scan reads the token after the gap at pos. It changes nothing.
func (p *parser) scan(pos int) token {
	pos = p.gap(pos)
	r := p.at(pos)
	if p.isEnd(pos) {
		return token{kind: end, from: pos, to: pos}
	}
	if isDigit(r) {
		return p.scanNumber(pos)
	}
	if isLetter(r) || r == '_' || r == '@' && isLetter(p.at(pos+1)) {
		return p.scanWord(pos)
	}
	if r == '"' {
		to, _ := p.textEnd(pos)
		return p.token(quoted, pos, to)
	}
	if slices.Contains(longSigns, p.raw(pos, pos+2)) {
		return p.token(sign, pos, pos+2)
	}
	return p.token(sign, pos, pos+1)
}

func (p *parser) scanWord(pos int) token {
	to := pos + 1
	for isNamed(p.at(to)) {
		to++
	}
	if p.at(pos) == 'v' && isDigit(p.at(pos+1)) {
		if t := p.scanNumber(pos + 1); t.kind == version && t.to > to {
			return p.token(version, pos, t.to)
		}
	}
	return p.token(word, pos, to)
}

func (p *parser) scanNumber(pos int) token {
	to, parts := p.digits(pos), 1
	for parts < 4 && p.at(to) == '.' && isDigit(p.at(to+1)) {
		to = p.digits(to + 1)
		parts++
	}
	if parts < 4 && p.at(to) == '.' && p.at(to+1) == 'x' && !p.isGlued(to+2) {
		return p.token(wildcard, pos, to+2)
	}
	if unit := p.unitEnd(to); parts == 1 && unit > to && !p.isGlued(unit) {
		return p.token(duration, pos, unit)
	}
	isVersion := parts > 1
	for _, mark := range "-+" {
		if label := p.labelEnd(to, mark); label > to {
			to, isVersion = label, true
		}
	}
	if p.isGlued(to) {
		to = p.looseEnd(to)
		return p.token(badNumber, pos, to)
	}
	if isVersion {
		return p.token(version, pos, to)
	}
	return p.token(number, pos, to)
}

func (p *parser) digits(pos int) int {
	for isDigit(p.at(pos)) {
		pos++
	}
	return pos
}

func (p *parser) unitEnd(pos int) int {
	for _, unit := range []string{"ms", "s", "m", "h"} {
		if p.raw(pos, pos+len(unit)) == unit {
			return pos + len(unit)
		}
	}
	return pos
}

// labelEnd reads the -rc.1 or the +build of a version, or gives pos if there is none.
func (p *parser) labelEnd(pos int, mark rune) int {
	for p.at(pos) == mark {
		to := pos + 1
		for isNamed(p.at(to)) && p.at(to) != '_' {
			to++
		}
		if to == pos+1 {
			break
		}
		pos, mark = to, '.'
	}
	return pos
}

// isGlued tells whether something that is not a separator touches the piece that ends at pos.
func (p *parser) isGlued(pos int) bool {
	if p.at(pos) == ':' {
		return !p.isGap(pos + 1)
	}
	return !p.isGap(pos) && !strings.ContainsRune(",[](){}=<>!\"'", p.at(pos))
}

// looseEnd gives the end of a piece that has no quotes and is not a word, such as notes.txt.
func (p *parser) looseEnd(pos int) int {
	for !p.isGap(pos) && !strings.ContainsRune(",])\"", p.at(pos)) {
		pos++
	}
	return pos
}

// endLine ends a line of the grammar and goes to the start of the next one. It gives false if the line had an
// error.
func (p *parser) endLine() bool {
	if p.lineEnded {
		p.lineEnded, p.broken = false, false
		return true
	}
	if t := p.peek(); p.startsDefinition() && p.isAfterBrace(t.from) {
		p.report(diag.New(diag.NotExpected, p.placeOf(t), t.text).Because("a task starts in its own line, after the }"))
		p.pos = t.from
		return false
	}
	if p.peek().kind != end {
		p.unexpected(p.peek(), "")
	}
	if !p.broken {
		p.cross()
	}
	if p.broken {
		p.pos, _ = p.restOfLine()
	}
	fine := !p.broken
	p.broken = false
	p.readComment()
	p.pos = p.nextLine(p.pos)
	return fine
}

func (p *parser) isAfterBrace(pos int) bool {
	start := p.lineStarts[p.lineOf(pos)-1]
	return strings.TrimSpace(p.raw(start, pos)) == "}"
}

func (p *parser) readComment() {
	if p.at(p.pos) != '#' {
		return
	}
	start := p.lineStarts[p.lineOf(p.pos)-1]
	to := p.lineEnd(p.pos)
	p.comments = append(p.comments, Comment{
		Node:     p.node(p.pos, to),
		Text:     p.raw(p.pos, to),
		Trailing: p.skipBlanks(start) < p.pos,
	})
}

// restOfLine goes over the rest of a line that has an error. It gives where the line ends and its last sign.
func (p *parser) restOfLine() (to int, last rune) {
	pos := p.pos
	for {
		pos = p.gap(pos)
		if p.isEnd(pos) {
			return pos, last
		}
		last = p.at(pos)
		if after, whole := p.textEnd(pos); last == '"' && whole {
			pos = after
			continue
		}
		pos++
	}
}

// skipEmptyLines goes to the next line that has something.
func (p *parser) skipEmptyLines() {
	for p.pos < len(p.text) {
		start := p.skipBlanks(p.pos)
		if !p.isEnd(start) {
			return
		}
		p.pos = start
		p.readComment()
		p.pos = p.nextLine(start)
	}
}

// unexpected reports a piece that the grammar does not have here. cause says what goes here.
func (p *parser) unexpected(t token, cause string) {
	if p.broken {
		return
	}
	if t.kind == end {
		p.missing("a part of this line", cause)
		return
	}
	if t.is("}") {
		p.closed = p.scan(t.to).kind == end
		if p.column(t.from) > p.indentation(t.from) {
			cause = "} starts its own line"
		}
	}
	if foreign, ok := foreignPieces[t.text]; ok {
		p.fail(diag.New(diag.NotInLanguage, p.placeOf(t), t.text).Because(foreign.cause).Suggest(foreign.suggestion))
		return
	}
	if t.is("'") {
		p.readSingleQuotes(false)
		p.broken = true
		return
	}
	p.fail(diag.New(diag.NotExpected, p.placeOf(t), p.piece(t.from, t.to)).Because(cause))
}

// helps adds the version to an advice about a form that this version does not have.
func helps(advice string, form lang.Form) string {
	if lang.Arrived(form) {
		return advice
	}
	return advice + ". It comes in version " + lang.Since(form).String()
}

// missing reports a part that is not there, in front of the next token or at the end of the line.
func (p *parser) missing(part, cause string) {
	if p.broken {
		return
	}
	at := p.place(p.pos, p.pos+1)
	if t := p.peek(); t.kind != end {
		at = p.placeOf(t)
	}
	p.fail(diag.New(diag.MissingPart, at, part).Because(cause))
}

// unexpectedOrMissing reports the next piece, or the part that is not there if the line ends.
func (p *parser) unexpectedOrMissing(part, cause string) {
	t := p.peek()
	if t.kind == end {
		p.missing(part, cause)
		return
	}
	p.unexpected(t, cause)
}

// foreignPieces has signs and words of other languages that can be inside a line.
var foreignPieces = map[string]struct{ cause, suggestion string }{
	"==":   {"two values are compared with is", "is"},
	"!=":   {"two values are compared with is not", "is not"},
	"!":    {"a question is inverted with not", "not"},
	"&&":   {"two questions are joined with and", "and"},
	"||":   {"two questions are joined with or", "or"},
	"+=":   {"a value changes in a whole line, as in total = total + 1", ""},
	"-=":   {"a value changes in a whole line, as in total = total - 1", ""},
	"++":   {"a value changes in a whole line, as in total = total + 1", ""},
	";":    {"each step has its own line", ""},
	"then": {"a block opens with { at the end of the line, and closes with }", ""},
	"do":   {"a block opens with { at the end of the line, and closes with }", ""},
}
