package terminal

import (
	"bytes"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/charmbracelet/x/ansi"

	"github.com/is-equal/dale/internal/diagnostic"
)

// maxPartial limits the memory of a program that never ends its line.
const maxPartial = 1 << 20

// maxCode is longer than the codes of real programs, which are links at most.
const maxCode = 4096

// lines cuts the output of one stream into whole lines, so that the live line and the other tasks
// never enter in the middle of one.
type lines struct {
	secrets *secrets
	emit    func(line shown)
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
		l.emit(l.secrets.output(string(line)))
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
	masked, rest := l.secrets.maskOpen(string(l.buf[:code]))
	l.emit(l.secrets.output(masked))
	l.buf = append([]byte(rest), l.buf[code:]...)
}

// partial reads only the start of the line, because a program can write a long line in small pieces.
func (l *lines) partial() shown {
	line := bytes.TrimRight(l.buf, "\r")
	line = line[bytes.LastIndexByte(line, '\r')+1:]
	masked, _ := l.secrets.maskOpen(string(line[:min(len(line), maxCode)]))
	return l.secrets.output(masked)
}

// flush gives the last line when the program ends without a line end.
func (l *lines) flush() {
	if len(l.buf) > 0 {
		l.emit(l.secrets.output(string(l.buf)))
		l.buf = nil
	}
}

// cut gives the last line of a program that did not end it, and hides what can be the start of a secret.
func (l *lines) cut() {
	if len(l.buf) == 0 {
		return
	}
	masked, rest := l.secrets.maskOpen(string(l.buf))
	l.buf = nil
	line := l.secrets.output(masked)
	if rest != "" {
		line += maskText
	}
	l.emit(line)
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
		seq, n, _ := nextSign(line, ansi.NormalState)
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

// lastWritten keeps what the last carriage return leaves on a terminal, such as the end of a progress bar. A file and
// a pipe get the whole line, because there nothing is written over and the text would be lost.
func lastWritten(line shown) shown {
	return line[strings.LastIndexByte(string(line), '\r')+1:]
}

// cleanLine keeps the text, the colors, the links and the carriage returns of a line. It drops the codes that move the
// cursor, because they would write over the live line.
func cleanLine(line diagnostic.Text) diagnostic.Text {
	s := line.Raw()
	if utf8.ValidString(s) && !strings.ContainsFunc(s, unicode.IsControl) {
		return line
	}
	var kept []diagnostic.Text
	var state byte
	colored, linked := false, false
	start := 0 // of what goes on without a change
	for at := 0; at < len(s); {
		seq, n, next := nextSign(s[at:], state)
		state = next
		stays := false
		switch {
		// The text comes first, because the patterns are slow and most of a line is text.
		case seq == "\t" || seq == "\r" || !hasControl(seq):
			stays = true
		case colorCode().MatchString(seq):
			colored, stays = true, true
		case linkCode().MatchString(seq):
			linked, stays = true, true
		}
		if !stays || !utf8.ValidString(seq) {
			kept = append(kept, line.Slice(start, at))
			start = at + n
		}
		if !utf8.ValidString(seq) && (stays || n == 1) {
			kept = append(kept, line.Slice(at, at+n).Instead(strings.ToValidUTF8(seq, "\uFFFD")))
		}
		at += n
	}
	kept = append(kept, line.Slice(start, len(s)))
	if linked {
		kept = append(kept, diagnostic.Outside(ansi.ResetHyperlink()))
	}
	if colored {
		kept = append(kept, diagnostic.Outside(ansi.ResetStyle))
	}
	return diagnostic.Concat(kept...)
}

// nextSign gives the first letter or code of a text. A single byte from 0x80 to 0x9f is a sign alone and not the start of
// a code, because it is almost always a letter of an old encoding, and a code takes the rest of the line with it.
func nextSign(text string, state byte) (seq string, size int, next byte) {
	if state == ansi.NormalState && text[0] >= 0x80 && text[0] <= 0x9f {
		return text[:1], 1, state
	}
	seq, _, size, next = ansi.DecodeSequence(text, state, nil)
	return seq, size, next
}

// hasControl also finds a single byte from 0x80 to 0x9f, because some terminals read it as a
// control code.
func hasControl(seq string) bool {
	return strings.ContainsFunc(seq, unicode.IsControl) || seq[0] >= 0x80 && seq[0] <= 0x9f
}
