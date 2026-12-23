package syntax

import (
	"strings"

	"github.com/is-equal/dale/internal/diag"
	"github.com/is-equal/dale/internal/lang"
)

// letters is the content of a text or of a pattern, with the position of each character in the file.
type letters struct {
	runes []rune
	at    []int
}

func (l *letters) add(r rune, at int) {
	l.runes = append(l.runes, r)
	l.at = append(l.at, at)
}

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
	for pos++; pos < len(p.text) && !p.isLineBreak(pos); pos++ {
		if p.at(pos) == '\\' && !p.isLineBreak(pos+1) {
			pos++
			continue
		}
		if p.at(pos) == '"' {
			return pos + 1, true
		}
	}
	return min(pos, len(p.text)), false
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
		p.fail(diag.New(diag.OpenLong, p.place(from, from+3)))
		// The rest of the file is inside the text, so an error after this one has no sense.
		p.muted++
		p.pos = to
		return &Text{Node: p.node(from, from+3), Long: true}
	}
	if !whole {
		p.failOpenQuote(from, to)
		return &Text{Node: p.node(from, to)}
	}
	p.pos = to
	if long {
		content := p.longContent(from+3, to-3)
		return &Text{Node: p.node(from, to), Parts: p.textParts(content), Long: true, Raw: p.raw(from, to)}
	}
	content := p.contentOf(from+1, to-1)
	return &Text{Node: p.node(from, to), Parts: p.textParts(content), Raw: p.raw(from, to)}
}

// failOpenQuote tells a text of several lines from a text whose " somebody forgot.
func (p *parser) failOpenQuote(from, to int) {
	to = p.trimmed(from, to)
	if p.at(to-1) == '{' && isBlank(p.at(to-2)) {
		to = p.trimmed(from, to-1)
	}
	if last := p.closingLine(from); last > 0 {
		p.fail(diag.New(diag.OpenQuote, p.place(from, to)))
		p.pos = last
		return
	}
	p.fail(diag.New(diag.OpenQuote, p.place(from, to)).Because("").Suggest(p.piece(from, to) + `"`))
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

func (p *parser) contentOf(from, to int) letters {
	var content letters
	for pos := from; pos < to; pos++ {
		content.add(p.at(pos), pos)
	}
	return content
}

// longContent takes out the line break after the first quotes, the one before the last quotes if they are alone
// in their line, and the indentation that all the lines have. The line of the first quotes does not count for
// the indentation, because its text starts after the quotes.
func (p *parser) longContent(from, to int) letters {
	type line struct{ from, to int }
	lines := []line{{from, min(p.lineEnd(from), to)}}
	for lines[len(lines)-1].to < to {
		start := p.nextLine(lines[len(lines)-1].to)
		lines = append(lines, line{start, min(p.lineEnd(start), to)})
	}

	last := len(lines) - 1
	indent, found := "", false
	for i := 1; i <= last; i++ {
		textStart := min(p.skipBlanks(lines[i].from), lines[i].to)
		if textStart == lines[i].to && i != last {
			continue
		}
		blanks := p.raw(lines[i].from, textStart)
		if !found {
			indent, found = blanks, true
		}
		indent = commonStart(indent, blanks)
	}

	var content letters
	for i, l := range lines {
		if i == last && i > 0 && p.skipBlanks(l.from) >= l.to {
			break
		}
		if i > 1 || i == 1 && lines[0].from < lines[0].to {
			content.add('\n', lines[i-1].to)
		}
		if i > 0 {
			l.from += len(indent)
		}
		for pos := l.from; pos < l.to; pos++ {
			content.add(p.at(pos), pos)
		}
	}
	return content
}

func commonStart(a, b string) string {
	for !strings.HasPrefix(b, a) {
		a = a[:len(a)-1]
	}
	return a
}

// partList collects the parts of a text or of a word. Fixed pieces that touch become one part.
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

var escapes = map[rune]string{'"': `"`, '\\': `\`, '$': "$", 'n': "\n", 't': "\t"}

func (p *parser) textParts(content letters) []Part {
	parts := partList{p: p}
	for i := 0; i < len(content.runes); {
		r, at := content.runes[i], content.at[i]
		if r == '\\' {
			escaped, ok := escapes[runeAt(content.runes, i+1)]
			if !ok && p.isLineBreak(at+1) {
				p.report(diag.New(diag.BadEscape, p.place(at, at+1), `\`).Because(`inside a text, a \ does not join two lines`))
			}
			if !ok {
				p.report(diag.New(diag.BadEscape, p.place(at, at+2), p.piece(at, at+2)))
			}
			parts.add(escaped, true, at, at+2)
			i += 2
			continue
		}
		if r != '$' {
			parts.add(string(r), true, at, at+1)
			i++
			continue
		}
		d := p.dollar(content.runes[i:], at)
		if d.spread {
			p.report(diag.New(diag.WholeArgument, d.name.At, d.name.Name))
		}
		if d.name != nil {
			parts.addPart(Part{Node: d.name.Node, Name: d.name, Quoted: true})
		}
		if d.length == 0 {
			parts.add("$", true, at, at+1)
		}
		i += max(1, d.length)
	}
	parts.flush()
	return parts.parts
}

// dollar is what a $ starts: ${name}, ${name...}, or a form of the shell, which already has its error and has no
// name here. With a length of 0, the $ is a common character.
type dollar struct {
	name   *Name
	spread bool
	length int
}

func (p *parser) dollar(runes []rune, at int) dollar {
	r := runeAt(runes, 1)
	if r == '{' {
		return p.braces(runes, at)
	}
	if r == '(' {
		length := closing(runes, '(', ')')
		p.report(diag.New(diag.ShellSign, p.place(at, at+length), "$( )").
			Because("there is no shell here, and run calls the program").Suggest("name = run …"))
		return dollar{length: length}
	}
	isReady := r == '@' && isLetter(runeAt(runes, 2))
	if isDigit(r) || !isReady && r != 0 && strings.ContainsRune("?@$!#*", r) {
		p.report(diag.New(diag.ShellVariable, p.place(at, at+2), string(r)).Suggest(shellWords[r]))
		return dollar{length: 2}
	}
	if !isLetter(r) && r != '_' && !isReady {
		return dollar{}
	}
	length := 2
	for isNamed(runeAt(runes, length)) && runes[length] != '-' {
		length++
	}
	p.mistakes++
	if p.takesError() {
		p.shellNames = append(p.shellNames, shellName{string(runes[1:length]), p.place(at, at+length), p.scope, false})
	}
	return dollar{length: length}
}

var shellWords = map[rune]string{'@': "${@args...}", '*': "${@args...}", '1': "${@args...}", '?': "@exit_code"}

func (p *parser) braces(runes []rune, at int) dollar {
	length := closing(runes, '{', '}')
	place := p.place(at, at+length)
	inside, isClosed := strings.CutSuffix(string(runes[2:length]), "}")
	name, spread := strings.CutSuffix(inside, "...")
	if !isClosed || !isValueName(name) {
		p.report(diag.New(diag.OnlyNameInBraces, place).Because(causeInBraces(inside)))
		return dollar{length: length}
	}
	return dollar{name: &Name{Node: Node{At: place}, Name: name}, spread: spread, length: length}
}

func causeInBraces(inside string) string {
	words := strings.Fields(inside)
	if len(words) == 0 {
		return "the name of a value goes there, as in ${name}"
	}
	if len(words) > 2 {
		for _, verb := range lang.Verbs(words[0]) {
			if words[2] == verb {
				return words[0] + " " + verb + " gives back a value, so give it a name first"
			}
		}
	}
	return "a value that is not a name yet gets one in the line before"
}

// closing gives the length up to the sign that closes the one at 1, or up to the end of the line or of the text.
func closing(runes []rune, open, shut rune) int {
	depth := 0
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

func isAnyName(text string) bool {
	for i, r := range text {
		if i == 0 && !isLetter(r) && r != '_' || !isNamed(r) {
			return false
		}
	}
	return text != ""
}

// isValueName tells whether a text can be the name of a value, also of a ready one such as @root.
func isValueName(text string) bool { return isAnyName(strings.TrimPrefix(text, "@")) }

// readPattern reads the /.../ that comes next.
func (p *parser) readPattern() *Pattern {
	p.cross()
	from := p.pos
	to := p.patternEnd(from)
	if to < 0 {
		p.fail(diag.New(diag.OpenPattern, p.place(from, p.lineEnd(from))))
		return nil
	}
	if whole := p.wholePattern(from, to); whole > to {
		inside := strings.ReplaceAll(strings.ReplaceAll(p.raw(from+1, whole), `\/`, "/"), "/", `\/`)
		p.fail(diag.New(diag.NotExpected, p.place(to, to+1), "/").
			Because(`a / inside a pattern is written \/`).Suggest("/" + inside + "/" + p.patternLetters(whole+1)))
		return nil
	}
	p.pos = to + 1
	for isNamed(p.at(p.pos)) {
		p.pos++
	}
	if to == from+1 {
		p.report(diag.New(diag.EmptyPattern, p.place(from, to+1)))
	}
	p.checkLetters(to+1, p.pos)
	return &Pattern{
		Node:    p.node(from, p.pos),
		Parts:   p.patternParts(p.contentOf(from+1, to)),
		Letters: p.raw(to+1, p.pos),
		Raw:     p.raw(from, p.pos),
	}
}

func (p *parser) patternEnd(from int) int {
	for pos := from + 1; pos < len(p.text) && !p.isLineBreak(pos); pos++ {
		if p.at(pos) == '\\' && !p.isLineBreak(pos+1) {
			pos++
			continue
		}
		if p.at(pos) == '/' {
			return pos
		}
	}
	return -1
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
			p.report(diag.New(diag.PatternLetter, p.place(pos, pos+1), letter))
			return
		}
		if strings.Contains(p.raw(from, pos), letter) {
			p.report(diag.New(diag.NotExpected, p.place(pos, pos+1), letter).Because("each letter of a pattern appears once"))
			return
		}
	}
}

func (p *parser) patternParts(content letters) []Part {
	parts := partList{p: p}
	for i := 0; i < len(content.runes); {
		r, at := content.runes[i], content.at[i]
		if r == '\\' {
			escaped := string(content.runes[i:min(i+2, len(content.runes))])
			if escaped == `\/` {
				escaped = "/"
			}
			parts.add(escaped, true, at, at+2)
			i += 2
			continue
		}
		if name, length := valueIn(content.runes[i:]); length > 0 {
			node := p.node(at, at+length)
			parts.addPart(Part{Node: node, Name: &Name{Node: node, Name: name}, Quoted: true})
			i += length
			continue
		}
		parts.add(string(r), true, at, at+1)
		i++
	}
	parts.flush()
	return parts.parts
}

// valueIn reads a ${name} at the start. In a pattern, any other $ is the end of the text.
func valueIn(runes []rune) (name string, length int) {
	if runeAt(runes, 0) != '$' || runeAt(runes, 1) != '{' {
		return "", 0
	}
	to := 2
	if runeAt(runes, to) == '@' {
		to++
	}
	for isNamed(runeAt(runes, to)) {
		to++
	}
	name = string(runes[2:to])
	if runeAt(runes, to) != '}' || !isValueName(name) {
		return "", 0
	}
	return name, to + 1
}

// readSingleQuotes reads '...' as a text, so that the rest of the line is still checked.
func (p *parser) readSingleQuotes(asPattern bool) *Text {
	p.cross()
	from, stop := p.pos, p.lineEnd(p.pos)
	to := from + 1
	for to < stop && p.at(to) != '\'' {
		to++
	}
	if p.at(to) != '\'' {
		p.fail(diag.New(diag.SingleQuote, p.place(from, from+1)))
		return &Text{Node: p.node(from, to)}
	}
	inside := p.raw(from+1, to)
	to++
	p.report(diag.New(diag.SingleQuote, p.place(from, to), inOtherQuotes(inside, asPattern)))
	p.pos = to
	return &Text{Node: p.node(from, to), Raw: p.raw(from, to)}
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
