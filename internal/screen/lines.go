package screen

import (
	"bytes"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/charmbracelet/x/ansi"
)

// maxPartial limits the memory of a program that never ends its line.
const maxPartial = 1 << 20

// lines cuts the output of one stream into whole lines, so that the live line and the other tasks
// never enter in the middle of one.
type lines struct {
	emit func(line string)
	buf  []byte
}

func (l *lines) write(b []byte) {
	l.buf = append(l.buf, b...)
	rest := l.buf
	for {
		line, after, found := bytes.Cut(rest, []byte{'\n'})
		if !found {
			break
		}
		l.emit(cleanLine(string(line)))
		rest = after
	}
	l.buf = append(l.buf[:0], rest...)
	if len(l.buf) > maxPartial {
		l.flush()
	}
}

func (l *lines) partial() string { return cleanLine(string(l.buf)) }

// flush gives the last line when the program ends without a line end.
func (l *lines) flush() {
	if len(l.buf) > 0 {
		l.emit(l.partial())
		l.buf = nil
	}
}

var (
	colorCode = regexp.MustCompile(`^\x1b\[[0-9;:]*m$`)
	linkCode  = regexp.MustCompile(`^\x1b\]8;[^\x00-\x1f\x7f-\x{9f}]*(\x07|\x1b\\)$`)
)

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
