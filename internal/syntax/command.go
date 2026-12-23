package syntax

import (
	"slices"
	"strings"
	"time"

	"github.com/is-equal/dale/internal/diag"
)

// Argument gives the name and the value of a word such as env=staging, for the call of a function. ok is false
// if the word does not have this form.
func (w Word) Argument() (argument Argument, ok bool) {
	if len(w.Parts) == 0 || w.Parts[0].Name != nil || w.Parts[0].Quoted {
		return Argument{}, false
	}
	first := w.Parts[0]
	name, rest, found := strings.Cut(first.Text, "=")
	if !found || !isAnyName(name) || name[0] == '_' {
		return Argument{}, false
	}
	skipped := len(name) + 1
	nameAt := first.At
	nameAt.Width = len(name)
	value := Word{Node: Node{after(w.At, skipped)}, Parts: w.Parts[1:], Spread: w.Spread, Raw: w.Raw[skipped:]}
	if rest != "" {
		first.Text, first.At = rest, after(first.At, skipped)
		value.Parts = append([]Part{first}, w.Parts[1:]...)
	}
	return Argument{Node: w.Node, Name: Name{Node{nameAt}, name}, Value: value}, true
}

func after(at diag.Place, characters int) diag.Place {
	at.Column += characters
	at.Width = max(1, at.Width-characters)
	return at
}

// readCommand reads the words after run or check.
func (p *parser) readCommand(keyword token) []Word {
	words := p.readWords()
	if p.broken {
		return nil
	}
	if len(words) == 0 {
		p.fail(diag.New(diag.NoCommand, p.place(keyword.from, keyword.to), keyword.text))
		return nil
	}
	if name, value, ok := strings.Cut(words[0].Raw, "="); ok && isAnyName(name) {
		if !strings.HasPrefix(value, `"`) {
			value = `"` + value + `"`
		}
		p.fail(diag.New(diag.AssignInRun, words[0].At, words[0].Raw, "env "+name+" = "+value))
	}
	return words
}

// commandNode gives the place of a command: from its start to the end of its first word.
func (p *parser) commandNode(from int, words []Word) Node {
	node := p.node(from, from+1)
	if len(words) > 0 && words[0].At.Line == node.At.Line {
		node.At.Width = words[0].At.Column + words[0].At.Width - node.At.Column
	}
	return node
}

// readWords reads the arguments of a command, up to the end of the line or to the { that opens its block.
func (p *parser) readWords() []Word {
	var words []Word
	for !p.broken && !p.wordsEnd() {
		p.cross()
		words = append(words, p.readWord())
	}
	return words
}

func (p *parser) wordsEnd() bool {
	pos := p.gap(p.pos)
	return p.isEnd(pos) || p.at(pos) == '{' && p.isEnd(p.gap(pos+1))
}

func (p *parser) readWord() Word {
	from := p.pos
	parts := partList{p: p}
	var spread *Name
	for spread == nil && !p.broken && !p.isGap(p.pos) {
		at := p.pos
		shellSign := p.shellSignAt(at)
		switch r := p.at(at); {
		case r == '"':
			for _, part := range p.readText().Parts {
				parts.addPart(part)
			}
		case r == '\'':
			p.readSingleQuotes(false)
		case r == '$':
			spread = p.readValue(&parts)
		case r == '\\':
			p.report(diag.New(diag.BadEscape, p.place(at, at+2), p.piece(at, at+2)).
				Because(`outside quotes, a \ only joins the next line. In quotes, a \ is written \\`))
			p.pos = min(at+2, len(p.text))
		case shellSign != "":
			p.failShellSign(from, shellSign)
		default:
			parts.add(string(r), false, at, at+1)
			p.pos++
		}
	}
	parts.flush()
	w := Word{Node: p.node(from, p.pos), Parts: parts.parts, Spread: spread, Raw: p.raw(from, p.pos)}
	if spread != nil && !(p.isGap(p.pos) && w.isWholeSpread()) {
		p.fail(diag.New(diag.WholeArgument, spread.At, spread.Name))
	}
	return w
}

func (w Word) isWholeSpread() bool {
	if len(w.Parts) == 0 {
		return true
	}
	argument, ok := w.Argument()
	return ok && len(argument.Value.Parts) == 0
}

// readValue reads what a $ starts in a word. It gives the name if it is a ${list...}.
func (p *parser) readValue(parts *partList) (spread *Name) {
	at := p.pos
	d := p.dollar(p.text[at:p.lineEnd(at)], at)
	p.pos += max(1, d.length)
	if d.spread {
		return d.name
	}
	if d.name != nil {
		parts.addPart(Part{Node: d.name.Node, Name: d.name})
	}
	if d.length == 0 {
		parts.add("$", false, at, at+1)
	}
	return nil
}

// shellSigns has what each sign of a shell becomes in dale.
var shellSigns = map[string]string{
	"|":  "name = run …, and then text name find …, or stdin name",
	"&&": "one run in each line",
	"||": "on error { }, in the block of the command",
	"&":  "spawn { }",
	";":  "one run in each line",
	"<":  `stdin file "…", in the block of the command`,
	">":  `stdout file "…", in the block of the command`,
	">>": `file "…" append …`,
	"*":  `folder "…" glob "…", or the word in quotes`,
	"?":  "the word in quotes",
	"`":  "name = run …",
	"{":  "the word in quotes",
	"}":  "the word in quotes",
}

func (p *parser) shellSignAt(pos int) string {
	for length := 2; length > 0; length-- {
		if text := p.raw(pos, pos+length); shellSigns[text] != "" {
			return text
		}
	}
	return ""
}

// failShellSign marks the whole word for the signs that are part of one, such as src/*.ts.
func (p *parser) failShellSign(wordStart int, found string) {
	at := p.place(p.pos, p.pos+len(found))
	if slices.Contains([]string{"*", "?", "{", "}"}, found) {
		at = p.place(wordStart, p.looseEnd(p.pos))
	}
	if found == "}" && p.isEnd(p.gap(p.pos+1)) {
		p.closed = true
	}
	p.fail(diag.New(diag.ShellSign, at, found).Suggest(shellSigns[found]))
}

func (p *parser) readDuration() *Duration {
	t := p.peek()
	if t.kind == number {
		p.unexpected(t, "a time has a unit, as in 500ms, 10s, 5m or 1h")
		return nil
	}
	if t.kind != duration {
		p.unexpectedOrMissing("the time", "a time is a number and a unit, as in 10s")
		return nil
	}
	value, err := time.ParseDuration(t.text)
	if err != nil {
		p.unexpected(t, "this time is too long")
		return nil
	}
	p.next()
	return &Duration{Node: p.node(t.from, t.to), Value: value, Raw: t.text}
}
