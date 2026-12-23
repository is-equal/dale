package syntax

import (
	"slices"
	"strings"
	"time"

	"github.com/is-equal/dale/internal/diag"
	"github.com/is-equal/dale/internal/lang"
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
		if p.cross(); p.broken {
			return words
		}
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
		case isHidden(r):
			p.reportHidden(at, "Use a common space, or nothing")
			p.broken = true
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
	d := p.dollar(p.text[at:], at)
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

// shellSigns says what does the work of each sign of a shell.
var shellSigns = map[string]string{
	"|":  "run starts one program. Keep its output with name = run …, and give it to another one with stdin name",
	"&&": "run starts one program, and a failure stops the task. Write one run in each line",
	"||": "on error { }, in the block of the command, says what to do if it fails",
	"&":  helps("spawn { } starts programs that keep running", lang.Spawn),
	";":  "run starts one program. Write one run in each line",
	"<":  `a program reads a file with stdin file "…", in its block`,
	">":  helps(`a program writes to a file with stdout file "…", in its block`, lang.StdoutFile),
	">>": helps(`file "…" append … adds a text to a file`, lang.FileAppend),
	"*":  `run has no shell to look for the files. folder "…" glob "…" gives them as a list`,
	"?":  "run has no shell to look for the files",
	"`":  "name = run … keeps the output of a program",
	"{":  "run has no shell to repeat the word",
	"}":  "run has no shell to repeat the word",
}

// failShell reports a sign of a shell. A piece that can also be a plain word gets its quotes.
func (p *parser) failShell(at diag.Place, found, word string) {
	d := diag.New(diag.ShellSign, at, found).Because(shellSigns[found])
	if strings.Contains("*?{}", found) {
		d.Message = found + " does not work in run without quotes"
		if !strings.ContainsAny(word, `"'$`) {
			d = d.Suggest(`"` + word + `"`)
		}
	}
	p.fail(d)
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
	at, word := p.place(p.pos, p.pos+len(found)), ""
	if slices.Contains([]string{"*", "?", "{", "}"}, found) {
		to := p.pos
		for !p.isGap(to) {
			to++
		}
		at, word = p.place(wordStart, to), p.piece(wordStart, to)
	}
	if found == "}" && p.isEnd(p.gap(p.pos+1)) {
		p.closed = true
	}
	p.failShell(at, found, word)
}

func (p *parser) readDuration() *Duration {
	t := p.peek()
	if t.kind == number {
		p.fail(diag.New(diag.NoUnit, p.place(t.from, t.to), t.text, t.text+"s"))
		return nil
	}
	if text := strings.Trim(t.text, `"`); t.kind == quoted && p.scan(t.from+1).kind == duration {
		p.fail(diag.New(diag.NotExpected, p.place(t.from, t.to), t.text).Because("a time has no quotes").Suggest(text))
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
