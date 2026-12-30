package syntax

import (
	"slices"
	"strings"
	"unicode"

	"github.com/is-equal/dale/internal/diagnostic"
)

func runeAt(runes []rune, i int) rune {
	if i >= len(runes) {
		return 0
	}
	return runes[i]
}

func (p *parser) isLong(pos int) bool {
	return p.at(pos) == '"' && p.at(pos+1) == '"' && p.at(pos+2) == '"'
}

// textEnd gives where the text that starts at pos ends, after its quotes. whole is false if they are missing.
func (p *parser) textEnd(pos int) (to int, whole bool) {
	if p.at(pos) != '"' {
		return pos, false
	}
	if p.isLong(pos) {
		return p.longEnd(pos + 3)
	}
	to = p.findSign('"', pos+1)
	if p.at(to) != '"' {
		return to, false
	}
	return to + 1, true
}

// findSign finds a sign with no \ before it, or the end of the line.
func (p *parser) findSign(sign rune, pos int) int {
	for ; pos < len(p.text) && !p.isLineBreak(pos) && p.at(pos) != sign; pos++ {
		if p.at(pos) == '\\' && !p.isLineBreak(pos+1) {
			pos++
		}
	}
	return min(pos, len(p.text))
}

func (p *parser) longEnd(pos int) (to int, whole bool) {
	for ; pos < len(p.text); pos++ {
		if p.at(pos) == '\\' {
			pos++
			continue
		}
		if p.isLong(pos) && p.at(pos+3) != '"' {
			return pos + 3, true
		}
	}
	return len(p.text), false
}

// readText reads the text that comes next. Its quotes must be there.
func (p *parser) readText() *Text {
	p.cross()
	from := p.pos
	to, whole := p.textEnd(from)
	long := p.isLong(from)
	if !whole && long {
		p.fail(diagnostic.New(diagnostic.OpenLong, p.place(from, from+3)))
		// The rest of the file is inside the text, so an error after this one has no sense.
		p.stop(from)
		return &Text{Node: p.node(from, from+3), Long: true}
	}
	if !whole {
		p.failOpenQuote(from, to)
		return &Text{Node: p.node(from, to)}
	}
	p.pos = to
	p.refuseNUL(from, to)
	parts := partList{p: p}
	if long {
		parts.addLong(from+3, to-3)
	} else {
		parts.addText(from+1, to-1)
	}
	return &Text{Node: p.node(from, to), Parts: parts.all(), Long: long, Raw: p.raw(from, to)}
}

// refuseNUL reports the one character that a text of the file cannot have. The system does not start a program with it.
func (p *parser) refuseNUL(from, to int) {
	if at := slices.Index(p.text[from:to], 0); at >= 0 {
		p.reportHidden(from+at, "Take it out, because no program accepts it")
	}
}

// failOpenQuote tells a text of several lines from a text whose " somebody forgot.
func (p *parser) failOpenQuote(from, to int) {
	to = p.trimmed(from, to)
	for isBlank(p.at(to-2)) && (p.at(to-1) == '{' || p.at(to-1) == '}' && p.inline > 0) {
		to = p.trimmed(from, to-1)
	}
	if last := p.closingLine(from); last > 0 {
		p.fail(diagnostic.New(diagnostic.OpenQuote, p.place(from, to)))
		p.passOver(from, last)
		p.pos = last
		return
	}
	suggestion := p.code(from, to) + `"`
	if raw := p.raw(from, to); strings.Contains(raw, " #") || strings.Contains(raw, "\t#") {
		suggestion = "" // a # can be of the text or start a comment
	}
	p.fail(diagnostic.New(diagnostic.OpenQuote, p.place(from, to)).Because("").Suggest(suggestion))
}

// closingLine finds a line below that only ends the text of the line of pos, or gives 0.
func (p *parser) closingLine(pos int) int {
	const farthest = 40
	start := p.nextLine(pos)
	for range farthest {
		if start >= len(p.text) || strings.HasPrefix(p.raw(start, start+5), "task ") {
			return 0
		}
		for at, end := start, p.lineEnd(start); at < end; at++ {
			to, whole := p.textEnd(at)
			if whole {
				at = to - 1
				continue
			}
			if p.at(at) == '"' && strings.TrimSpace(p.raw(at+1, end)) == "" {
				return start
			}
		}
		start = p.nextLine(start)
	}
	return 0
}

// partList collects the parts of a text, of a pattern or of a word. Fixed pieces that touch become one part.
type partList struct {
	p        *parser
	parts    []Part
	fixed    strings.Builder
	quoted   bool
	from, to int
}

func (l *partList) add(text string, quoted bool, from, to int) {
	if l.fixed.Len() > 0 && l.quoted != quoted {
		l.flush()
	}
	if l.fixed.Len() == 0 {
		l.from, l.quoted = from, quoted
	}
	l.fixed.WriteString(text)
	l.to = to
}

func (l *partList) addPart(part Part) {
	l.flush()
	l.parts = append(l.parts, part)
}

func (l *partList) flush() {
	if l.fixed.Len() == 0 {
		return
	}
	l.parts = append(l.parts, Part{Node: l.p.node(l.from, l.to), Text: l.fixed.String(), Quoted: l.quoted})
	l.fixed.Reset()
}

func (l *partList) all() []Part {
	l.flush()
	return l.parts
}

var escapes = map[rune]string{'"': `"`, '\\': `\`, '$': "$", 'n': "\n", 't': "\t"}

// addText adds a piece of the file that is inside quotes, and gives where it stopped. A \ at the end takes the
// character after the piece too.
func (l *partList) addText(from, to int) int {
	for from < to {
		switch l.p.at(from) {
		case '\\':
			l.add(l.p.escaped(from), true, from, from+2)
			from += 2
		case '$':
			d := l.addDollar(from, to, true)
			if d.spread {
				l.p.report(diagnostic.New(diagnostic.WholeArgument, d.name.At, d.name.Name))
			}
			from += d.length
		default:
			l.add(string(l.p.at(from)), true, from, from+1)
			from++
		}
	}
	return from
}

func (p *parser) escaped(at int) string {
	text, ok := escapes[p.at(at+1)]
	if !ok && p.isLineBreak(at+1) {
		p.report(diagnostic.New(diagnostic.BadEscape, p.place(at, at+1), `\`).Because(`inside a text, a \ does not join two lines`))
	}
	if !ok {
		p.report(diagnostic.New(diagnostic.BadEscape, p.place(at, at+2), p.piece(at, at+2)))
	}
	return text
}

// addLong adds the text between two """. It takes out the line break after the first quotes, the one before the last
// quotes if they are alone in their line, and the indentation that all the lines have. The line of the first quotes
// does not count for the indentation, because its text starts after the quotes. A mix with no clear common part is an
// error only in a file with tabs, because version 0.1.0 already took the same text in a file with spaces.
func (l *partList) addLong(from, to int) {
	p := l.p
	first := min(p.lineEnd(from), to)
	at := l.addText(from, first)
	indent, mixed := p.commonIndent(first, to)
	if line := p.lineStarts[p.lineOf(from)-1]; mixed >= 0 && strings.Contains(p.raw(line, p.skipBlanks(line)), "\t") {
		p.report(diagnostic.New(diagnostic.MixedIndent, p.place(mixed+indent, p.skipBlanks(mixed))))
	}
	for end := first; end < to; {
		start := p.nextLine(end)
		next := min(p.lineEnd(start), to)
		if next == to && p.skipBlanks(start) >= to {
			return
		}
		if at == end && end > from {
			l.add("\n", true, end, end+1)
		}
		at, end = l.addText(min(start+indent, next), next), next
	}
}

// commonIndent counts the blanks that start each line with text and the last line, in the lines after the one of pos. If
// a tab in one line and a space in another one end the common part, and no line has only that part, mixed is the start of
// a line that differs. If not, it is -1.
func (p *parser) commonIndent(pos, to int) (count, mixed int) {
	indent, found := "", false
	mixed = -1
	for pos < to {
		start := p.nextLine(pos)
		pos = min(p.lineEnd(start), to)
		textStart := min(p.skipBlanks(start), pos)
		if textStart == pos && pos != to {
			continue
		}
		blanks := p.raw(start, textStart)
		if !found {
			indent, found = blanks, true
		}
		for !strings.HasPrefix(blanks, indent) {
			indent, mixed = indent[:len(indent)-1], start
		}
		if blanks == indent {
			mixed = -1
		}
	}
	return len(indent), mixed
}

// addDollar adds what the $ at a place starts, up to the end of the text or of the file. A ${name...} outside quotes
// stays out, because it is a whole argument.
func (l *partList) addDollar(at, to int, quoted bool) dollar {
	place := inWord
	if quoted {
		place = inText
	}
	d := l.p.dollar(l.p.text[at:to], at, place)
	if d.length == 0 {
		l.add("$", quoted, at, at+1)
		d.length = 1
	}
	if d.name != nil && (quoted || !d.spread) {
		l.addPart(Part{Node: d.name.Node, Name: d.name, Quoted: quoted})
	}
	return d
}

// dollar is what a $ starts: ${name}, ${name...}, or a form of the shell, which already has its error and has no
// name here. With a length of 0, the $ is a common character.
type dollar struct {
	name   *Name
	spread bool
	length int
}

// dollarPlace is where a $ is, because the words after -- have another form in each place.
type dollarPlace int

const (
	inWord dollarPlace = iota
	inText
	asPlainValue
)

// plainDollar says how to write a $ that is not for dale, as in a script in a long text.
func plainDollar(where dollarPlace) string {
	if where == inText {
		return `. For a $ that is only text, write \$`
	}
	return `. For a $ that is only text, write \$ in quotes`
}

func (p *parser) dollar(runes []rune, at int, where dollarPlace) dollar {
	r := runeAt(runes, 1)
	if r == '{' {
		return p.braces(runes, at, where)
	}
	if r == '(' {
		length := closing(runes, '(', ')')
		if runeAt(runes, 2) == '(' {
			p.report(shellMath(p.place(at, at+length), where))
			return dollar{length: length}
		}
		p.report(diagnostic.New(diagnostic.ShellSign, p.place(at, at+length), "$( )").
			WithCause(diagnostic.Concat(diagnostic.Say("there is no shell here, and run calls the program"), diagnostic.Outside(plainDollar(where)))).Suggest("name = run …"))
		return dollar{length: length}
	}
	isReady := r == '@' && isLetter(runeAt(runes, 2))
	if isDigit(r) || !isReady && r != 0 && strings.ContainsRune("?@$!#*", r) {
		p.report(shellWord(diagnostic.New(diagnostic.ShellVariable, p.place(at, at+2), string(r)), r, where))
		return dollar{length: 2}
	}
	if !isLetter(r) && r != '_' && !isReady {
		return dollar{}
	}
	length := 2
	for isNamed(runeAt(runes, length)) && runes[length] != '-' {
		length++
	}
	p.countMistake(p.lineOf(at))
	if p.takesError() {
		p.shellNames = append(p.shellNames, shellName{string(runes[1:length]), p.place(at, at+length), p.scope, false, where, p.making})
	}
	return dollar{length: length}
}

// shellMath is the error of $((1 + 1)).
func shellMath(at diagnostic.Place, where dollarPlace) diagnostic.Problem {
	return diagnostic.New(diagnostic.ShellSign, at, "$(( ))").
		WithCause(diagnostic.Outside(Advice("a calculation has its own line, as in total = 1 + 1", FormMath) + plainDollar(where)))
}

// shellWord completes the error of $1, $@ or $?. Only the words after -- have another form in dale. The others are values of a
// shell, or a $ that is for the program, as in awk "{print $1}", so they have only the cause.
func shellWord(d diagnostic.Problem, r rune, where dollarPlace) diagnostic.Problem {
	d = d.WithCause(diagnostic.Outside(d.Cause + plainDollar(where))).Suggest("")
	switch {
	case r == '?':
		return d.WithCause(diagnostic.Outside(shellSigns["||"] + plainDollar(where)))
	case r != '@' && r != '*':
		return d
	case where == inText:
		return d.WithCause(diagnostic.Concat(diagnostic.Say("the words after -- are a list, and a list goes outside the quotes"), diagnostic.Outside(plainDollar(where)))).Suggest("${@args...}")
	case where == asPlainValue:
		return d.Suggest("@args")
	}
	return d.Suggest("${@args...}")
}

func (p *parser) braces(runes []rune, at int, where dollarPlace) dollar {
	length := closing(runes, '{', '}')
	place := p.place(at, at+length)
	inside, isClosed := strings.CutSuffix(string(runes[2:length]), "}")
	name, spread := strings.CutSuffix(inside, "...")
	if !isClosed || !isValueName(name) {
		d := diagnostic.New(diagnostic.OnlyNameInBraces, place).WithCause(diagnostic.Outside(causeInBraces(inside, where)))
		if right := withoutSpaces(inside); isClosed && right != "" && where == asPlainValue {
			d = d.Because("the name goes without spaces, and here also without ${ }").Suggest(strings.TrimSuffix(right, "..."))
		} else if isClosed && right != "" {
			d = d.Because("the name goes without spaces inside ${ }").Suggest("${" + right + "}")
		}
		p.report(d)
		return dollar{length: length}
	}
	return dollar{name: &Name{At: place, Name: name}, spread: spread, length: length}
}

// withoutSpaces gives the name of ${ name } or of ${ name ... }, or "" if something else is inside.
func withoutSpaces(inside string) string {
	words := strings.Fields(inside)
	if len(words) == 2 && words[1] == "..." {
		words = []string{words[0] + "..."}
	}
	if len(words) != 1 || !isValueName(strings.TrimSuffix(words[0], "...")) {
		return ""
	}
	return words[0]
}

func causeInBraces(inside string, where dollarPlace) string {
	words := strings.Fields(inside)
	if len(words) == 0 {
		return "the name of a value goes there, as in ${name}"
	}
	if len(words) > 2 && slices.Contains(Verbs(words[0]), words[2]) {
		return words[0] + " " + words[2] + " gives back a value, so give it a name first"
	}
	return "a value that is not a name yet gets one in the line before" + plainDollar(where)
}

// closing gives the length up to the sign that closes the one at 1, or up to the end of the line or of the text. Outside
// quotes, the piece can have whole texts inside, as in ${folder "src" glob "*"}.
func closing(runes []rune, open, shut rune) int {
	depth := 0
	if length := closingAfterTexts(runes, open, shut); length > 0 {
		return length
	}
	for i := 1; i < len(runes); i++ {
		switch runes[i] {
		case open:
			depth++
		case shut:
			depth--
			if depth == 0 {
				return i + 1
			}
		case '\n', '\r', '"':
			return i
		}
	}
	return len(runes)
}

// closingAfterTexts goes over each whole text in quotes. It gives 0 if a text or the piece does not end in the line, because
// the quote then ends the text around the piece, as in "${name".
func closingAfterTexts(runes []rune, open, shut rune) int {
	depth, isInText := 0, false
	for i := 1; i < len(runes) && runes[i] != '\n' && runes[i] != '\r'; i++ {
		switch {
		case runes[i] == '"':
			isInText = !isInText
		case isInText:
		case runes[i] == open:
			depth++
		case runes[i] == shut:
			depth--
			if depth == 0 {
				return i + 1
			}
		}
	}
	return 0
}

func isAnyName(text string) bool {
	for i, r := range text {
		if i == 0 && !isLetter(r) && r != '_' || !isNamed(r) {
			return false
		}
	}
	return text != ""
}

// IsWord tells whether a text can be an option without quotes.
func IsWord(text string) bool { return isAnyName(text) }

// isValueName tells whether a text can be the name of a value, also of a ready one such as @root.
func isValueName(text string) bool { return isAnyName(strings.TrimPrefix(text, "@")) }

// readPattern reads the /.../ that comes next.
func (p *parser) readPattern() *Pattern {
	p.cross()
	from := p.pos
	to := p.patternEnd(from)
	if to < 0 {
		p.fail(diagnostic.New(diagnostic.OpenPattern, p.place(from, p.lineEnd(from))))
		return nil
	}
	if whole := p.wholePattern(from, to); whole > to {
		inside := strings.ReplaceAll(strings.ReplaceAll(p.raw(from+1, whole), `\/`, "/"), "/", `\/`)
		p.fail(diagnostic.Unexpected(p.place(to, to+1), "/").
			Because(`a / inside a pattern is written \/`).Suggest("/" + inside + "/" + p.patternLetters(whole+1)))
		return nil
	}
	p.pos = to + 1
	for isNamed(p.at(p.pos)) {
		p.pos++
	}
	if to == from+1 {
		p.report(diagnostic.New(diagnostic.EmptyPattern, p.place(from, to+1)))
	}
	p.refuseNUL(from, to)
	p.checkLetters(to+1, p.pos)
	parts := partList{p: p}
	parts.addPattern(from+1, to)
	return &Pattern{
		Node:    p.node(from, p.pos),
		Parts:   parts.all(),
		Letters: p.raw(to+1, p.pos),
		Raw:     p.raw(from, p.pos),
	}
}

func (p *parser) patternEnd(from int) int {
	to := p.findSign('/', from+1)
	if p.at(to) != '/' {
		return -1
	}
	return to
}

// wholePattern gives the last / of a pattern that has a / without \, such as /[^/]+/ or /a/b/. to is its first /.
func (p *parser) wholePattern(from, to int) int {
	inSet, last := false, to
	for pos := from + 1; !p.isLineBreak(pos) && pos < len(p.text); pos++ {
		switch r := p.at(pos); {
		case r == '\\':
			pos++
		case r == '[':
			inSet = true
		case r == ']':
			inSet = false
		case r == '/' && !inSet:
			last = max(last, pos)
		}
		if pos > to && !inSet && isBlank(p.at(pos)) {
			break
		}
	}
	return last
}

func (p *parser) patternLetters(from int) string {
	to := from
	for isLetter(p.at(to)) {
		to++
	}
	return p.raw(from, to)
}

func (p *parser) checkLetters(from, to int) {
	for pos := from; pos < to; pos++ {
		letter := string(p.at(pos))
		if !strings.Contains("gims", letter) {
			p.report(diagnostic.New(diagnostic.PatternLetter, p.place(pos, pos+1), letter))
			return
		}
		if strings.Contains(p.raw(from, pos), letter) {
			p.report(diagnostic.New(diagnostic.NotExpected, p.place(pos, pos+1), letter).Because("each letter of a pattern appears once"))
			return
		}
	}
}

// addPattern adds the inside of a pattern. Only a $ that starts a whole ${name} is a value, because any other one is the
// end of the text.
func (l *partList) addPattern(from, to int) {
	for from < to {
		if l.p.raw(from, from+2) == `\/` {
			l.add("/", true, from, from+2)
			from += 2
			continue
		}
		if l.p.at(from) == '\\' {
			l.add(l.p.raw(from, min(from+2, to)), true, from, from+2)
			from += 2
			continue
		}
		if l.p.isValue(from) {
			from += l.addDollar(from, to, true).length
			continue
		}
		l.add(string(l.p.at(from)), true, from, from+1)
		from++
	}
}

// isValue tells whether a whole ${name} starts at pos.
func (p *parser) isValue(pos int) bool {
	if p.at(pos) != '$' || p.at(pos+1) != '{' {
		return false
	}
	to := pos + 2
	for isNamed(p.at(to)) || p.at(to) == '@' {
		to++
	}
	return p.at(to) == '}' && isValueName(p.raw(pos+2, to))
}

// readSingleQuotes reads '...' as a text, so that the rest of the line is still checked.
func (p *parser) readSingleQuotes(asPattern bool) *Text {
	p.cross()
	from := p.pos
	to := from + 1
	for to < len(p.text) && !p.isLineBreak(to) && p.at(to) != '\'' {
		to++
	}
	if p.at(to) != '\'' {
		p.fail(diagnostic.New(diagnostic.SingleQuote, p.place(from, from+1)))
		return &Text{Node: p.node(from, to)}
	}
	inside := p.raw(from+1, to)
	to++
	d := diagnostic.New(diagnostic.SingleQuote, p.place(from, to), inOtherQuotes(inside, asPattern))
	if isInWord(p.at(from-1)) || isInWord(p.at(to)) {
		d = d.Because(`a text with a ' goes whole in " "`).Suggest("")
	}
	p.report(d)
	p.pos = to
	return &Text{Node: p.node(from, to), Raw: p.raw(from, to)}
}

// isInWord tells whether a ' next to this sign is a piece of a word, as in don't, and not the start or the end of a text.
func isInWord(r rune) bool {
	return unicode.IsLetter(r) || unicode.IsDigit(r) || r == '\'' || r == '\\'
}

func inOtherQuotes(inside string, asPattern bool) string {
	if asPattern {
		return "/" + strings.ReplaceAll(inside, "/", `\/`) + "/"
	}
	escaped := strings.NewReplacer(`\`, `\\`, "$", `\$`).Replace(inside)
	if strings.Contains(inside, `"`) {
		return `"""` + escaped + `"""`
	}
	return `"` + escaped + `"`
}
