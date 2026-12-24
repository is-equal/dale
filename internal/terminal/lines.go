package terminal

import (
	"bytes"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/charmbracelet/x/ansi"
)

// maxPartial limits the memory of a program that never ends its line.
const maxPartial = 1 << 20

// maxCode is longer than the codes of real programs, which are links at most.
const maxCode = 4096

// lines cuts the output of one stream into whole lines, so that the live line and the other tasks
// never enter in the middle of one.
type lines struct {
	secrets *secrets
	emit    func(line string)
	buf     []byte
}

func (l *lines) write(b []byte) {
	l.buf = append(l.buf, b...)
	rest := l.buf
	for {
		line, after, found := bytes.Cut(rest, []byte{'\n'})
		if !found {
			break
		}
		l.emit(l.secrets.mask(l.secrets.clean(string(line))))
		rest = after
	}
	l.buf = append(l.buf[:0], rest...)
	if len(l.buf) > maxPartial {
		l.divide()
	}
}

// divide shows a long line that did not end. It keeps a code or a secret that can go on.
func (l *lines) divide() {
	code := bytes.LastIndexFunc(l.buf, isSign)
	if code <= 0 || len(l.buf)-code > maxCode {
		code = len(l.buf)
	}
	shown, rest := l.secrets.maskOpen(l.secrets.clean(string(l.buf[:code])))
	l.emit(shown)
	l.buf = append([]byte(rest), l.buf[code:]...)
}

// partial reads only the start of the line, because a program can write a long line in small pieces. It stops at a
// sign, because the start of a secret can lose a letter there.
func (l *lines) partial() string {
	line := bytes.TrimRight(l.buf, "\r")
	line = line[bytes.LastIndexByte(line, '\r')+1:]
	text := string(line[:min(len(line), maxCode)])
	if !l.secrets.none() {
		text = text[:signAt(text)]
	}
	shown, _ := l.secrets.maskOpen(cleanLine(text))
	return shown
}

// flush gives the last line when the program ends without a line end.
func (l *lines) flush() {
	if len(l.buf) > 0 {
		l.emit(l.secrets.mask(l.secrets.clean(string(l.buf))))
		l.buf = nil
	}
}

var (
	colorCode = regexp.MustCompile(`^\x1b\[[0-9;:]*m$`)
	linkCode  = regexp.MustCompile(`^\x1b\]8;[^\x00-\x1f\x7f-\x{9f}]*(\x07|\x1b\\)$`)
	keptCode  = regexp.MustCompile(`\x1b\[[0-9;:]*m|\x1b\]8;[^\x00-\x1f\x7f-\x{9f}]*(\x07|\x1b\\)`)
	// signCode has also what diagnostic.Quoted writes for a character that nobody sees, and quotedCode has the
	// whole code that such a character begins: a color, a title and the short ones.
	signCode   = regexp.MustCompile(keptCode.String() + `|` + quotedSign)
	quotedCode = regexp.MustCompile(keptCode.String() + `|\\(x1b\[|x9b|u009b)[0-?]*[ -/]*[@-~]|` +
		`\\(x1b[\]PX^_]|(x9|u009)[08def])(…|.*?\\(a|x9c|u009c|x1b\\\\))|\\x1b[ -/]*[0-~]|` + quotedSign)
)

const quotedSign = `\\([abfrv]|x[0-9a-f]{2}|u[0-9a-f]{4}|U[0-9a-f]{8})`

// seen is a clean line, divided into its text and its codes.
type seen struct {
	text  string
	codes []code
}

type code struct {
	at   int // the place in the text
	text string
}

func visible(line string, codesOf *regexp.Regexp) seen {
	var text strings.Builder
	var codes []code
	pos := 0
	for _, place := range codesOf.FindAllStringIndex(line, -1) {
		text.WriteString(line[pos:place[0]])
		codes = append(codes, code{text.Len(), line[place[0]:place[1]]})
		pos = place[1]
	}
	text.WriteString(line[pos:])
	return seen{text.String(), codes}
}

// plainText is for the messages of dale. A value inside them can come from a program, so it keeps
// no color, no code and nothing that turns the direction of the text.
func plainText(s string) string {
	lines := strings.Split(s, "\n")
	for i, line := range lines {
		lines[i] = strings.Map(func(r rune) rune {
			if unicode.Is(unicode.Bidi_Control, r) {
				return -1
			}
			return r
		}, withoutCodes(line))
	}
	return strings.Join(lines, "\n")
}

// withoutCodes takes out also the text of a code that never ends. A mark at the end of the line says so,
// because this code can take a part of a question with it.
func withoutCodes(line string) string {
	if utf8.ValidString(line) && !strings.ContainsFunc(line, unicode.IsControl) {
		return line
	}
	var out strings.Builder
	mark := ""
	for len(line) > 0 {
		seq, _, n, _ := ansi.DecodeSequence(line, ansi.NormalState, nil)
		line = line[n:]
		if isOpen(seq) {
			mark = "…"
			if end := strings.IndexFunc(seq[1:], unicode.IsControl); end >= 0 {
				line = seq[1+end:] + line
			}
			continue
		}
		if seq == "\t" || !hasControl(seq) {
			out.WriteString(strings.ToValidUTF8(seq, "\uFFFD"))
		}
	}
	return out.String() + mark
}

// isOpen tells whether this is a code with a text, such as a title, that has no end.
func isOpen(seq string) bool {
	if len(seq) < 2 || seq[0] != '\x1b' || strings.IndexByte("]PX^_", seq[1]) < 0 {
		return false
	}
	return !strings.HasSuffix(seq, "\a") && !strings.HasSuffix(seq, "\x1b\\")
}

// cleanLine keeps the text, the colors and the links of a line. It drops the codes that move the
// cursor, because they would write over the live line, and keeps only what the last carriage
// return left on the screen.
func cleanLine(s string) string {
	s = strings.TrimRight(s, "\r")
	if i := strings.LastIndexByte(s, '\r'); i >= 0 {
		s = s[i+1:]
	}
	if utf8.ValidString(s) && !strings.ContainsFunc(s, unicode.IsControl) {
		return s
	}
	var out strings.Builder
	var state byte
	colored, linked := false, false
	for len(s) > 0 {
		seq, _, n, next := ansi.DecodeSequence(s, state, nil)
		s, state = s[n:], next
		switch {
		// The text comes first, because the patterns are slow and most of a line is text.
		case seq == "\t" || !hasControl(seq):
			out.WriteString(strings.ToValidUTF8(seq, "\uFFFD"))
		case colorCode.MatchString(seq):
			colored = true
			out.WriteString(seq)
		case linkCode.MatchString(seq):
			linked = true
			out.WriteString(seq)
		}
	}
	if linked {
		out.WriteString(ansi.ResetHyperlink())
	}
	if colored {
		out.WriteString(ansi.ResetStyle)
	}
	return out.String()
}

// hasControl also finds a single byte from 0x80 to 0x9f, because some terminals read it as a
// control code.
func hasControl(seq string) bool {
	return strings.ContainsFunc(seq, unicode.IsControl) || seq[0] >= 0x80 && seq[0] <= 0x9f
}
