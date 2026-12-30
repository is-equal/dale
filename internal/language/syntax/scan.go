package syntax

import (
	"cmp"
	"fmt"
	"slices"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/is-equal/dale/internal/diagnostic"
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

// scanned is what scan found at a place of the text. The zero one was never read.
type scanned struct {
	read  bool
	pos   int
	token token
}

// parser reads the file from left to right. Commands have words and patterns have their own signs, so each
// function of the grammar reads the text in its own way from pos.
type parser struct {
	path       string
	text       []rune
	lineStarts []int
	pos        int
	// scanned has the last tokens, because the grammar looks at the same few ones many times.
	scanned [8]scanned

	diagnostics []diagnostic.Problem
	comments    []Comment
	// reported is true if the innermost { } around pos, or the top of the file, already has an error. A block shows
	// only its first mistake, because the others are often an effect of it.
	reported bool

	// broken is true from an error until the end of its line. The rest of the line then looks empty, so one
	// mistake gives one error.
	broken bool
	// skipping is true while the parser goes over a statement that already has its error.
	skipping bool
	// hasWrongBlock is true from a command with on error among its words to the block after it.
	hasWrongBlock bool
	// stopped is true after an error that takes the rest of the file, such as a """ that is never closed.
	stopped bool
	// unreadSecret tells whether a part of the file that the parser went over without reading it, after a stop or in a
	// skipped statement, has a word that can declare a secret. See passOver.
	unreadSecret bool
	// closed is true after a } at the end of a step, which is an error but does close the block.
	closed bool
	// lineEnded is true if a block took the line break of its statement, because its } is missing or is at
	// the end of a step.
	lineEnded bool
	// mistakes counts the errors, except the forms of a later version.
	mistakes int
	// laterForms counts the forms of a later version.
	laterForms int
	// lostLine is the first line that has a mistake or a part that the parser did not read, or 0.
	lostLine int
	// misplaced is the first block whose } has another indentation. If a } is missing, it is the likely one.
	misplaced *opener
	unclosed  bool
	// owed counts the } that are left over because a task started before the end of another one.
	owed  int
	depth int
	// inline counts the open blocks that have their step on the same line as their {. Inside one, a } that is a word of
	// its own ends the step.
	inline int
	// inCommand is true for the lines inside the { } of a command.
	inCommand bool
	// assignStart is where the last line that gives a value to a name starts.
	assignStart int
	// making is the name that gets its first value from the line, so that no suggestion uses it there. It is empty outside.
	making string
	// inFunction is false in a task, which returns no value.
	inFunction bool
	// part is the furthest part of the task that the lines above reached.
	part taskPart

	// atTop is true outside tasks and functions, where no line can use the computer.
	atTop bool
	// scope is 0 at the top of the file, and another number in each task and function.
	scope      int
	names      map[int]map[string]valueKind
	shellNames []shellName
	// options has the options of the choices that the lines above declare, by the scope.
	options map[int]map[string]bool

	// statement is where the innermost statement around pos starts.
	statement int
	// definition is "task NAME" or "function NAME" in a task or a function, the key of declaredParams.
	definition     string
	declaredParams map[string][]declared
	// secretNames has the names of the type secret or list of secret, by the scope.
	secretNames map[int][]secretName
	// items has the list of each name of a for, by the scope.
	items map[int]map[string][]item
	// secretVariables has the variables of the type secret, and calls the callees, by the scope. scopes has the scope of each
	// key of declaredParams.
	secretVariables map[int][]string
	calls           map[int][]callee
	scopes          map[string]int
	// lineScopes has the scope of the statements, by the line where each one starts.
	lineScopes []lineScope
	// inJSON tells that the parser reads the fields of a json, which are lines of the statement around them.
	inJSON bool
	// contexts has the places of the statement around pos that can take a secret, and slots those of the statements above.
	contexts, slots []context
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
	at    diagnostic.Place
	scope int
	// plain tells whether the name goes there without ${ }.
	plain bool
	where dollarPlace
	// making is parser.making.
	making string
}

func newParser(path, source string) *parser {
	p := &parser{path: path, text: []rune(source), lineStarts: []int{0}, names: map[int]map[string]valueKind{}, options: map[int]map[string]bool{},
		declaredParams: map[string][]declared{}, secretNames: map[int][]secretName{}, items: map[int]map[string][]item{},
		secretVariables: map[int][]string{}, calls: map[int][]callee{}, scopes: map[string]int{}}
	for i, r := range p.text {
		if r == '\n' {
			p.lineStarts = append(p.lineStarts, i+1)
		}
	}
	if !utf8.ValidString(source) {
		p.report(diagnostic.New(diagnostic.NotUTF8, diagnostic.Place{File: path, Line: 1, Column: 1, Width: 1}, path))
	}
	if p.at(0) == '\ufeff' {
		p.reportHidden(0, "Save the file as UTF-8 without BOM")
		p.pos = 1
	}
	if end := slices.Index(p.text, '\r'); end >= 0 && len(p.lineStarts) == 1 && end < len(p.text)-1 {
		d := p.hiddenProblem(end, `A line ends with \n or with \r\n`)
		d.Place.Column, d.Place.Width = 0, 0 // the one line is the whole file, which an excerpt would show
		p.keep(d)
		p.stop(p.pos)
	}
	return p
}

// isHidden tells whether nobody can see the character, or see that it is not a common space.
func isHidden(r rune) bool {
	return r != ' ' && r != '\t' && r != '\n' && (unicode.IsSpace(r) || unicode.Is(unicode.Cf, r) || unicode.IsControl(r))
}

// hiddenIn finds a character that nobody can see in a piece or right after it, outside quotes.
func (p *parser) hiddenIn(at diagnostic.Place) int {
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

func (p *parser) reportHidden(pos int, advice string) { p.keep(p.hiddenProblem(pos, advice)) }

func (p *parser) hiddenProblem(pos int, advice string) diagnostic.Problem {
	name := cmp.Or(hiddenNames[p.at(pos)], "a character that nobody can see")
	return diagnostic.New(diagnostic.HiddenSign, p.place(pos, pos+1), fmt.Sprintf("%s, %s. %s", name, codePoint(p.at(pos)), advice))
}

// codePoint is the code of one character, which a statement that names a secret still shows: docs/language.md, section 2.5.
func codePoint(r rune) string { return fmt.Sprintf("U+%04X", r) }

func (p *parser) lineOf(pos int) int {
	return sort.SearchInts(p.lineStarts, pos+1)
}

func (p *parser) place(from, to int) diagnostic.Place {
	line := p.lineOf(from)
	if line < len(p.lineStarts) {
		to = min(to, p.lineStarts[line]-1)
	}
	return diagnostic.Place{File: p.path, Line: line, Column: from - p.lineStarts[line-1] + 1, Width: max(1, to-from)}
}

func (p *parser) posOf(at diagnostic.Place) int { return p.lineStarts[at.Line-1] + at.Column - 1 }

func (p *parser) node(from, to int) Node { return Node{p.place(from, to)} }

func (p *parser) placeOf(t token) diagnostic.Place { return p.place(t.from, t.to) }
func (p *parser) nodeOf(t token) Node              { return p.node(t.from, t.to) }
func (p *parser) nameOf(t token) Name              { return Name{p.nodeOf(t), t.text} }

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
		return strings.TrimRight(string(runes), " ") + "…"
	}
	return string(runes)
}

// code gives a part of the file for a line that a person can copy. It is never cut, as piece is. Outside quotes it has no
// \ at the end of a line, no comment and no line break.
func (p *parser) code(from, to int) string {
	var whole strings.Builder
	textEnd := from
	for pos := from; pos < to; pos++ {
		r, isInText := p.at(pos), pos < textEnd
		if end, closed := p.textEnd(pos); closed && !isInText {
			textEnd = end
		}
		if r == '\\' && !isInText && p.joined(pos) >= 0 {
			r, pos = ' ', p.gap(pos)-1
		} else if !isInText && p.isEnd(pos) {
			for pos < to && p.isEnd(p.skipBlanks(pos)) {
				pos = p.nextLine(pos)
			}
			r, pos = ' ', p.skipBlanks(pos)-1
		} else if isHidden(r) {
			r = ' '
		}
		whole.WriteRune(r)
	}
	return strings.TrimSpace(whole.String())
}

func (p *parser) at(pos int) rune {
	if pos < 0 || pos >= len(p.text) {
		return 0
	}
	return p.text[pos]
}

// isQuiet tells whether pos is in a statement or in a rest of the file that already has its error.
func (p *parser) isQuiet() bool { return p.skipping || p.stopped }

// stop ends the reading of the file. Nothing from from on is read.
func (p *parser) stop(from int) {
	if !p.stopped {
		p.passOver(from, len(p.text))
	}
	p.pos, p.stopped = len(p.text), true
}

// passOver notes a part of the file that the parser does not read, whose declarations the facts of the file then miss.
// Each place that goes over text without reading it calls it, so that one rule decides what an error of the file shows.
func (p *parser) passOver(from, to int) {
	p.unreadSecret = p.unreadSecret || hasSecretWord(string(p.text[from:to]))
}

func (p *parser) report(d diagnostic.Problem) {
	if d.ID == diagnostic.TooEarly {
		if !p.isQuiet() && !p.broken {
			p.diagnostics = append(p.diagnostics, d)
		}
		return
	}
	if hidden := p.hiddenIn(d.Place); hidden >= 0 && !p.isQuiet() && !p.broken {
		p.reportHidden(hidden, "Use a common space, or nothing")
		return
	}
	p.keep(d)
}

func (p *parser) keep(d diagnostic.Problem) {
	// A call of another task can go on, so this error hides no other one, and its step stays in the tree.
	if d.StopsOnlyItsTask() {
		if !p.isQuiet() && !p.broken && !p.reported {
			p.diagnostics = append(p.diagnostics, d)
		}
		return
	}
	p.countMistake(d.Place.Line)
	if p.takesError() {
		p.diagnostics = append(p.diagnostics, d)
	}
}

func (p *parser) countMistake(line int) {
	p.mistakes++
	p.lose(line)
}

func (p *parser) lose(line int) {
	if p.lostLine == 0 {
		p.lostLine = line
	}
}

// takesError tells whether the block still has no error, and counts the one that comes.
func (p *parser) takesError() bool {
	if p.isQuiet() || p.broken || p.reported {
		return false
	}
	p.reported = true
	return true
}

// fail reports an error after which the rest of the line has no sense.
func (p *parser) fail(d diagnostic.Problem) {
	p.report(d)
	p.broken = true
}

// lookAhead reads what comes next and goes back. The whole state goes back too, so an error or a mistake that read
// finds does not count. Only names does not go back, so read must not take a line that gives a value.
func (p *parser) lookAhead(read func()) {
	before := *p
	read()
	*p = before
}

// arrives reports a form of a later version, once for each line.
func (p *parser) arrives(form Form, at diagnostic.Place) {
	if Arrived(form) {
		return
	}
	p.laterForms++
	if last := len(p.diagnostics) - 1; last >= 0 && p.diagnostics[last].ID == diagnostic.TooEarly && p.diagnostics[last].Place.Line == at.Line {
		return
	}
	p.report(diagnostic.Early(at, form.Name(), Since(form).String()))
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

func (p *parser) checkJoin(pos int) {
	next := p.joined(pos)
	if !p.isLineBreak(pos + 1) {
		p.report(diagnostic.New(diagnostic.BadContinuation, p.place(pos, pos+1)))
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
	p.fail(diagnostic.New(diagnostic.BadContinuation, p.place(pos, pos+1)).WithCause(diagnostic.Outside(cause)))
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

// scan gives the token after the gap at pos. It does not move the parser.
func (p *parser) scan(pos int) token {
	last := &p.scanned[pos%len(p.scanned)]
	if !last.read || last.pos != pos {
		*last = scanned{true, pos, p.readToken(pos)}
	}
	return last.token
}

// readToken depends only on the text, which does not change, so scan can keep its answer.
func (p *parser) readToken(pos int) token {
	pos = p.gap(pos)
	r := p.at(pos)
	if p.isEnd(pos) || r == '}' && p.inline > 0 {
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

// unexpectedRest reports a word that comes where the line should end.
func (p *parser) unexpectedRest(t token) {
	if !p.broken && t.is("on") && p.look(1).is("error") {
		p.fail(diagnostic.Unexpected(p.placeOf(t), "on").Because("on error goes in a line of its own, inside the { } of a command"))
		return
	}
	p.unexpected(t, "")
}

// endLine ends a line of the grammar and goes to the start of the next one, or to the } of a block on one line. It gives
// false if the line had an error.
func (p *parser) endLine() bool {
	if p.lineEnded {
		p.lineEnded, p.broken = false, false
		return true
	}
	if t := p.peek(); p.startsDefinition() && p.isAfterBrace(t.from) {
		p.report(diagnostic.New(diagnostic.NotExpected, p.placeOf(t), t.text).Because("a task starts in its own line, after the }"))
		p.pos = t.from
		return false
	}
	if t := p.peek(); p.inline > 0 && t.kind != end && !t.is("{") {
		p.unexpected(t, oneStep)
	} else if t.kind != end {
		p.unexpectedRest(t)
		if !p.skipping && p.hasBlock() { // the block after the wrong words would give an error for its }
			p.skipStatement()
			return false
		}
	}
	if !p.broken {
		p.cross()
	}
	if p.broken {
		p.lose(p.lineOf(p.pos))
		from := p.pos
		p.pos, _ = p.restOfLine()
		p.passOver(from, p.pos)
	}
	fine := !p.broken
	p.broken = false
	if p.inline > 0 {
		return fine
	}
	p.readComment()
	p.pos = p.nextLine(p.pos)
	return fine
}

func (p *parser) isAfterBrace(pos int) bool {
	start := p.lineStarts[p.lineOf(pos)-1]
	return strings.HasSuffix(strings.TrimSpace(p.raw(start, pos)), "}")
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

// restOfLine goes over the rest of a line that has an error. It gives where the line ends and its last sign. A step of a
// block on one line ends at the } of the block.
func (p *parser) restOfLine() (to int, last rune) {
	pos, opened := p.pos, 0
	for {
		pos = p.gap(pos)
		if p.isEnd(pos) || p.inline > 0 && opened == 0 && p.at(pos) == '}' {
			return pos, last
		}
		last = p.at(pos)
		switch last {
		case '{':
			opened++
		case '}':
			opened--
		}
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
		p.fail(diagnostic.New(diagnostic.NotInLanguage, p.placeOf(t), t.text).WithCause(diagnostic.Outside(foreign.cause)).Suggest(foreign.suggestion))
		return
	}
	if t.is("'") {
		p.readSingleQuotes(false)
		p.broken = true
		return
	}
	p.fail(diagnostic.New(diagnostic.NotExpected, p.placeOf(t), p.piece(t.from, t.to)).WithCause(diagnostic.Outside(cause)))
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
	p.fail(diagnostic.New(diagnostic.MissingPart, at, part).WithCause(diagnostic.Outside(cause)))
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
	"+=":   {Advice("a value changes in a whole line, as in total = total + 1", FormMath), ""},
	"-=":   {Advice("a value changes in a whole line, as in total = total - 1", FormMath), ""},
	"++":   {Advice("a value changes in a whole line, as in total = total + 1", FormMath), ""},
	";":    {"each step has its own line", ""},
	"then": {"a block opens with { at the end of the line, and closes with }", ""},
	"do":   {"a block opens with { at the end of the line, and closes with }", ""},
}
