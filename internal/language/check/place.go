package check

import (
	"strings"

	"github.com/is-equal/dale/internal/diagnostic"
	"github.com/is-equal/dale/internal/language/syntax"
)

// through gives the place that goes from the start of one piece to the end of another one of the same line.
func through(from, to diagnostic.Place) diagnostic.Place {
	if from.Line != to.Line || to.Column < from.Column {
		return from
	}
	from.Width = to.Column + to.Width - from.Column
	return from
}

func (c *checker) line(at diagnostic.Place) []rune {
	lines := c.lines[at.File]
	if at.Line < 1 || at.Line > len(lines) {
		return nil
	}
	return []rune(strings.TrimSuffix(lines[at.Line-1], "\r"))
}

// raw gives the text of a piece as the file has it. A piece of several lines gives its first line.
func (c *checker) raw(at diagnostic.Place) string {
	line := c.line(at)
	if at.Column < 1 || at.Column > len(line) {
		return ""
	}
	return strings.TrimSpace(string(line[at.Column-1 : min(at.Column-1+at.Width, len(line))]))
}

// wordIn gives the place of a word of the line of a piece, or the piece itself if the word is not there.
func (c *checker) wordIn(at diagnostic.Place, word string) diagnostic.Place {
	before, _, found := strings.Cut(string(c.line(at)), word)
	if !found {
		return at
	}
	at.Column = len([]rune(before)) + 1
	at.Width = len([]rune(word))
	return at
}

// questionText says a question as a statement, such as "watch is yes" for "if watch".
func (c *checker) questionText(q syntax.Question) string {
	if asked, ok := q.(*syntax.Asked); ok && isName(asked.Value) {
		return c.raw(asked.At) + " is yes"
	}
	if not, ok := q.(*syntax.Not); ok {
		if asked, ok := not.Question.(*syntax.Asked); ok && isName(asked.Value) {
			return c.raw(asked.At) + " is no"
		}
	}
	return c.raw(q.Place())
}

func isName(e syntax.Expr) bool {
	_, ok := e.(*syntax.Name)
	return ok
}
