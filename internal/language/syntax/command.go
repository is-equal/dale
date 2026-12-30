package syntax

import (
	"slices"
	"strings"
	"time"

	"github.com/is-equal/dale/internal/diagnostic"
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

func after(at diagnostic.Place, characters int) diagnostic.Place {
	at.Column += characters
	at.Width = max(1, at.Width-characters)
	return at
}

// upTo makes a place go on to the end of another one, if both are in the same line.
func upTo(at, last diagnostic.Place) diagnostic.Place {
	if last.Line == at.Line {
		at.Width = last.Column + last.Width - at.Column
	}
	return at
}

// readInRun reads run and its words, with or without "in folder" before it.
func (p *parser) readInRun() (Node, Command) {
	from := p.peek().from
	folder := p.readInFolder()
	if !p.peek().is("run") {
		p.unexpectedOrMissing("run", "run comes after in and its folder")
	}
	return p.readRunWords(from, folder)
}

func (p *parser) readInFolder() Expr {
	if !p.accept("in") {
		return nil
	}
	return p.readOperand("in")
}

// readRunWords reads run and its words. from is where the command starts, and its place goes from there to the end
// of its first word.
func (p *parser) readRunWords(from int, folder Expr) (Node, Command) {
	p.refuseAtTop(p.peek())
	node, words := p.node(from, from+1), p.readCommand(p.next())
	if len(words) > 0 {
		node.At = upTo(node.At, words[0].At)
	}
	return node, Command{folder, words}
}

// readCommand reads the words after run or check.
func (p *parser) readCommand(keyword token) []Word {
	p.hasWrongBlock = false
	words, broken := p.readWords()
	if len(words) == 0 {
		p.fail(diagnostic.New(diagnostic.NoCommand, p.placeOf(keyword), keyword.text))
		return nil
	}
	if name, value, ok := strings.Cut(words[0].Raw, "="); ok && isAnyName(name) {
		p.failAssign(words[0].At, words[0].Raw, name, value)
	}
	p.openAssignInRun(words)
	// A callee is the whole first word, because a part of a path, as deploy in deploy.sh, names no task.
	if isAnyName(words[0].Raw) {
		p.openCall(callee{name: words[0].Raw, onlyFunction: true}, words[1:], broken[1:])
	}
	p.refuseBlockAsWords(words)
	return words
}

// refuseBlockAsWords reports run ./build on error { … }. The program would get the two words, and the block would run also
// after a success. A program that needs them gets them in quotes.
func (p *parser) refuseBlockAsWords(words []Word) {
	last := len(words) - 1
	if p.broken || last < 2 || words[last-1].Raw != "on" || !p.hasBlock() {
		return
	}
	p.failBlockAsWords(upTo(words[last-1].At, words[last].At), words[last].Raw)
}

// failBlockAsWords reports the word after on, if on error or on exit is among the words of a command. It tells whether it
// reported one.
func (p *parser) failBlockAsWords(at diagnostic.Place, word string) bool {
	switch word {
	case "error":
		p.fail(diagnostic.New(diagnostic.OnErrorOutside, at).
			Because("open the { } of the command, and write on error { … } inside it"))
	case "exit":
		p.fail(diagnostic.Unexpected(at, "on exit").
			Because("on exit is a block of the task, in a line of its own"))
	default:
		return false
	}
	p.hasWrongBlock = true
	return true
}

// readWords reads the arguments of a command, up to the end of the line, to the { that opens its block or to the } of a
// block on one line. broken tells for each word whether it has an error, so that only its raw text tells its value.
func (p *parser) readWords() (words []Word, broken []bool) {
	for !p.wordsEnd() {
		if p.cross(); p.broken {
			break
		}
		before := p.mistakes
		words = append(words, p.readWord())
		broken = append(broken, p.mistakes != before)
	}
	return words, broken
}

func (p *parser) wordsEnd() bool {
	pos := p.gap(p.pos)
	return p.broken || p.isEnd(pos) || p.isGap(pos+1) && (p.at(pos) == '{' || p.at(pos) == '}' && p.inline > 0)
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
			d := parts.addDollar(at, len(p.text), false)
			p.pos += d.length
			if d.spread {
				spread = d.name
			}
		case r == '\\' && p.at(at+1) == '$':
			p.reportDollarOutside(at)
		case r == '\\':
			p.report(diagnostic.New(diagnostic.BadEscape, p.place(at, at+2), p.piece(at, at+2)).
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
	w := Word{Node: p.node(from, p.pos), Parts: parts.all(), Spread: spread, Raw: p.raw(from, p.pos)}
	if spread != nil && !(p.isGap(p.pos) && w.isWholeSpread()) {
		p.fail(diagnostic.New(diagnostic.WholeArgument, spread.At, spread.Name))
	}
	return w
}

// reportDollarOutside reports \$5 without quotes, and goes over it.
func (p *parser) reportDollarOutside(at int) {
	to := at
	for !p.isGap(to) && p.at(to) != '"' {
		to++
	}
	plain := strings.ReplaceAll(strings.ReplaceAll(p.raw(at, to), `\$`, "$"), "$", `\$`)
	d := diagnostic.New(diagnostic.BadEscape, p.place(at, to), `\$`).
		WithCause(diagnostic.Concat(diagnostic.Say(`outside quotes, a \ only joins the next line`), diagnostic.Outside(plainDollar(inWord))))
	if strings.Count(plain, `\`) == strings.Count(plain, "$") {
		d = d.Suggest(`"` + plain + `"`)
	}
	p.report(d)
	p.pos = to
}

func (w Word) isWholeSpread() bool {
	if len(w.Parts) == 0 {
		return true
	}
	argument, ok := w.Argument()
	return ok && len(argument.Value.Parts) == 0
}

// shellSigns says what does the work of each sign of a shell.
var shellSigns = map[string]string{
	"|":  "run starts one program. Keep its output with name = run …, and give it to another one with stdin name",
	"&&": "run starts one program, and a failure stops the task. Write one run in each line",
	"||": "on error { }, in the block of the command, says what to do if it fails",
	"&":  Advice("spawn { } starts programs that keep running", FormSpawn),
	";":  "run starts one program. Write one run in each line",
	"<":  `a program reads a file with stdin file "…", in its block`,
	">":  Advice(`a program writes to a file with stdout file "…", in its block`, FormStdoutFile),
	">>": Advice(`file "…" append … adds a text to a file`, FileAppend),
	"*":  `run has no shell to look for the files. folder "…" glob "…" gives them as a list, for ${files...}. A text with * needs quotes`,
	"?":  "run has no shell to look for the files, and glob takes only * and **. A text with ? needs quotes",
	"`":  "name = run … keeps the output of a program",
	"{":  "run has no shell to repeat the word, so write each one. A text with { needs quotes",
	"}":  "run has no shell to repeat the word, so write each one. A text with } needs quotes",
}

// piecesOfWords has the signs of a shell that can also be a piece of a plain word.
const piecesOfWords = "*?{}"

// failShell reports a sign of a shell. word is the whole word around the sign, or "".
func (p *parser) failShell(at diagnostic.Place, found, word string) {
	d := diagnostic.New(diagnostic.ShellSign, at, found).WithCause(diagnostic.Outside(shellSigns[found]))
	if strings.Contains(piecesOfWords, found) {
		d = d.WithMessage(diagnostic.Say("<sign> does not work in run without quotes", diagnostic.FromFile(found)))
		files := p.newName("files")
		inQuotes, glob := withoutShell(word)
		d = d.Suggest(inQuotes)
		if glob != "" {
			// A line in the place of a word would be other words of the program, as in rm -rf files = folder "src".
			d = d.WithCause(diagnostic.Outside("run has no shell to look for the files. Write " + files + " = " + glob + " in the line above, and ${" + files + "...} here. A text with * needs quotes"))
		}
	}
	p.fail(d)
}

// withoutShell gives what does the work of a word that a shell changes: the word in quotes, or the search for its
// files. It gives the word in quotes only if a shell does not look for files or repeat the word either, because
// rm -f "dist/*.js" deletes nothing and gives no error.
func withoutShell(word string) (inQuotes, glob string) {
	hasBraces := strings.ContainsAny(word, "{}")
	switch {
	case word == "" || strings.ContainsAny(word, `"'$…`): // piece cuts a long word with a …, and can cut its * too
		return "", ""
	case hasBraces && (strings.Contains(word, ",") || strings.Contains(word, "..")):
		return "", ""
	case hasBraces || strings.HasPrefix(word, "-") || strings.Contains(word, "://") || strings.Index(word, ":") > 1: // host:path is of another computer
		return `"` + word + `"`, ""
	case strings.ContainsAny(word, "?[]="): // glob does not take the first three, and NAME=src/* is a word of the program
		return "", ""
	}
	folder, pattern := ".", word
	if slash := strings.LastIndex(word[:strings.Index(word, "*")], "/"); slash >= 0 {
		folder, pattern = word[:max(slash, 1)], word[slash+1:]
	}
	return "", `folder "` + folder + `" glob "` + pattern + `"`
}

func (p *parser) shellSignAt(pos int) string {
	for length := 2; length > 0; length-- {
		if text := p.raw(pos, pos+length); shellSigns[text] != "" {
			return text
		}
	}
	return ""
}

// onBefore gives the start of the word on, if it is the word of the line right before wordStart.
func (p *parser) onBefore(wordStart int) (int, bool) {
	line := p.lineStarts[p.lineOf(wordStart)-1]
	before := strings.TrimRight(p.raw(line, wordStart), " \t")
	on := line + len(before) - len("on")
	if !strings.HasSuffix(before, "on") || on > line && !p.isGap(on-1) {
		return 0, false
	}
	return on, true
}

// failShellSign marks the whole word for the signs that are part of one, such as src/*.ts.
func (p *parser) failShellSign(wordStart int, found string) {
	if braces := p.closingBraces(p.pos); p.inline > 0 && braces > 0 {
		p.fail(diagnostic.New(diagnostic.NotExpected, p.place(wordStart, p.pos+braces), p.piece(wordStart, p.pos+braces)).
			Because("each } that closes a block has a space before it. A } of the program needs quotes").
			Suggest(strings.TrimSpace(p.code(wordStart, p.pos) + strings.Repeat(" }", braces))))
		return
	}
	if on, isAfterOn := p.onBefore(wordStart); found == "{" && p.isGap(p.pos+1) && isAfterOn &&
		p.failBlockAsWords(p.place(on, p.pos), p.code(wordStart, p.pos)) {
		return // a space before the { would give that error too
	}
	if found == "{" && p.isGap(p.pos+1) {
		p.fail(diagnostic.New(diagnostic.NotExpected, p.place(wordStart, p.pos+1), p.piece(wordStart, p.pos+1)).
			Because("the { that opens a block has a space before it. A { of the program needs quotes").
			Suggest(p.code(wordStart, p.pos) + " {"))
		return
	}
	if setting := p.scan(p.pos + 1); found == "{" && p.isGap(setting.to) && (slices.Contains(settingWords, setting.text) || setting.is("on") && p.scan(setting.to).is("error")) {
		p.fail(diagnostic.New(diagnostic.NotExpected, p.place(wordStart, setting.to), p.piece(wordStart, setting.to)).
			Because("the { that opens a block has a space on each side. A { of the program needs quotes").
			Suggest(strings.TrimSpace(p.code(wordStart, p.pos) + " { " + setting.text)))
		return
	}
	at, word := p.place(p.pos, p.pos+len(found)), ""
	if strings.Contains(piecesOfWords, found) {
		to := p.pos
		for !p.isGap(to) {
			to++
		}
		at, word = p.place(wordStart, to), p.piece(wordStart, to)
		if found == "}" && p.inline > 0 {
			p.pos = to // this } closes nothing
		}
	}
	if found == "}" && p.isLineOver(p.pos+1) {
		p.closed = true
	}
	p.failShell(at, found, word)
}

// closingBraces counts the } from pos to the end of the word, or gives 0 if the word goes on after them.
func (p *parser) closingBraces(pos int) int {
	to := pos
	for p.at(to) == '}' {
		to++
	}
	if !p.isGap(to) {
		return 0
	}
	return to - pos
}

// unitNames has the full names of the units of dale. Only a whole name counts, because a part of a word is a guess
// (docs/language.md 5.1).
var unitNames = map[string]string{"ms": "ms", "s": "s", "seconds": "s", "m": "m", "min": "m", "h": "h"}

// unitOf gives the unit of dale for a word such as min or seconds, or "".
func unitOf(word string) string {
	return unitNames[strings.ToLower(word)]
}

func (p *parser) readDuration() *Duration {
	t := p.peek()
	value, err := time.ParseDuration(t.text)
	switch {
	case t.kind == number:
		unit, at := p.look(1), p.placeOf(t)
		short := "s"
		if unit.kind == word {
			short, at = unitOf(unit.text), p.place(t.from, unit.to)
		}
		d := diagnostic.New(diagnostic.NoUnit, at, t.text, t.text+short)
		if short == "" {
			d = d.Suggest("")
		}
		p.fail(d)
	case t.kind == quoted && p.scan(t.from+1).kind == duration:
		p.fail(diagnostic.New(diagnostic.NotExpected, p.placeOf(t), t.text).Because("a time has no quotes").Suggest(strings.Trim(t.text, `"`)))
	case t.kind != duration:
		p.unexpectedOrMissing("the time", "a time is a number and a unit, as in 10s")
	case err != nil:
		p.unexpected(t, "this time is too long")
	default:
		p.next()
		return &Duration{Node: p.nodeOf(t), Value: value, Raw: t.text}
	}
	return nil
}
