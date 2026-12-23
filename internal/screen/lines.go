package screen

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
		l.emit(l.secrets.mask(cleanLine(string(line))))
		rest = after
	}
	l.buf = append(l.buf[:0], rest...)
	if len(l.buf) > maxPartial {
		l.divide()
	}
}

// divide shows a long line that did not end. It keeps a code or a secret that can go on.
func (l *lines) divide() {
	code := bytes.LastIndexByte(l.buf, '\x1b')
	if code <= 0 || len(l.buf)-code > maxCode {
		code = len(l.buf)
	}
	shown, rest := l.secrets.maskOpen(cleanLine(string(l.buf[:code])))
	l.emit(shown)
	l.buf = append([]byte(rest), l.buf[code:]...)
}

// partial reads only the start of the line, because a program can write a long line in small pieces.
func (l *lines) partial() string {
	line := bytes.TrimRight(l.buf, "\r")
	line = line[bytes.LastIndexByte(line, '\r')+1:]
	shown, _ := l.secrets.maskOpen(cleanLine(string(line[:min(len(line), maxCode)])))
	return shown
}

// flush gives the last line when the program ends without a line end.
func (l *lines) flush() {
	if len(l.buf) > 0 {
		l.emit(l.secrets.mask(cleanLine(string(l.buf))))
		l.buf = nil
	}
}

var (
	colorCode = regexp.MustCompile(`^\x1b\[[0-9;:]*m$`)
	linkCode  = regexp.MustCompile(`^\x1b\]8;[^\x00-\x1f\x7f-\x{9f}]*(\x07|\x1b\\)$`)
	keptCode  = regexp.MustCompile(`\x1b\[[0-9;:]*m|\x1b\]8;[^\x00-\x1f\x7f-\x{9f}]*(\x07|\x1b\\)`)
	// anyCode has no code that ends later, because it would take the text of dale that follows.
	anyCode = regexp.MustCompile(`\x1b\[[0-?]*[@-~]`)
)

// seen is a clean line, divided into its text and its codes.
type seen struct {
	text  string
	codes []code
}

type code struct {
	at   int // the place in the text
	text string
}

func visible(line string) seen {
	var text strings.Builder
	var codes []code
	pos := 0
	for _, place := range keptCode.FindAllStringIndex(line, -1) {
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
	s = strings.ToValidUTF8(anyCode.ReplaceAllString(s, ""), "\uFFFD")
	return strings.Map(func(r rune) rune {
		if r != '\n' && r != '\t' && isControl(r) || unicode.Is(unicode.Bidi_Control, r) {
			return -1
		}
		return r
	}, s)
}

// cleanLine keeps the text, the colors and the links of a line. It drops the codes that move the
// cursor, because they would write over the live line, and keeps only what the last carriage
// return left on the screen.
func cleanLine(s string) string {
	s = strings.TrimRight(s, "\r")
	if i := strings.LastIndexByte(s, '\r'); i >= 0 {
		s = s[i+1:]
	}
	if utf8.ValidString(s) && !strings.ContainsFunc(s, isControl) {
		return s
	}
	var out strings.Builder
	var state byte
	colored, linked := false, false
	for len(s) > 0 {
		seq, _, n, next := ansi.DecodeSequence(s, state, nil)
		s, state = s[n:], next
		switch {
		case colorCode.MatchString(seq):
			colored = true
			out.WriteString(seq)
		case linkCode.MatchString(seq):
			linked = true
			out.WriteString(seq)
		case seq == "\t" || !hasControl(seq):
			out.WriteString(strings.ToValidUTF8(seq, "\uFFFD"))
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

func isControl(r rune) bool { return r < 0x20 || r >= 0x7f && r <= 0x9f }

// hasControl also finds a single byte from 0x80 to 0x9f, because some terminals read it as a
// control code.
func hasControl(seq string) bool {
	return strings.ContainsFunc(seq, isControl) || seq[0] >= 0x80 && seq[0] <= 0x9f
}
