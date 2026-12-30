package value

import (
	"regexp"
	"regexp/syntax"
	"slices"
	"strings"

	"github.com/is-equal/dale/internal/diagnostic"
)

// Pattern is a /.../ with its letters, on the RE2 engine of Go.
type Pattern struct {
	re        *regexp.Regexp
	source    Value
	all       bool
	multiline bool
}

// Quote protects the signs of a ${ } value that goes into a pattern. QuoteMeta leaves the "-",
// which makes a range inside [ ].
func Quote(v Value) Value {
	quoted := strings.ReplaceAll(regexp.QuoteMeta(v.Reveal()), "-", `\-`)
	return derive(NewText(quoted), v)
}

// CompilePattern takes the text between the two slashes and the letters after them.
func CompilePattern(source Value, letters string) (*Pattern, error) {
	if source.Reveal() == "" {
		return nil, failure(diagnostic.EmptyPattern, source)
	}
	p := &Pattern{source: source}
	seen := map[rune]bool{}
	for _, letter := range letters {
		if !strings.ContainsRune("gims", letter) || seen[letter] {
			return nil, &Error{ID: diagnostic.PatternLetter, Detail: string(letter)}
		}
		seen[letter] = true
	}
	p.all, p.multiline = seen['g'], seen['m']
	expression := source.Reveal()
	if flags := strings.ReplaceAll(letters, "g", ""); flags != "" {
		expression = "(?" + flags + ")" + expression
	}
	re, err := regexp.Compile(expression)
	if err != nil {
		return nil, badPattern(source, err)
	}
	p.re = re
	return p, nil
}

// The message of RE2 quotes a piece of the pattern. Only a pattern that tasks.dale has shows it: a value inside has a \
// before each sign, so the screen does not find a secret in it.
func badPattern(source Value, err error) error {
	e := failure(diagnostic.BadPattern, source)
	e.Detail = strings.TrimPrefix(err.Error(), "error parsing regexp: ")
	if source.isWritten() {
		return e
	}
	e.Detail = ""
	if reason, ok := err.(*syntax.Error); ok {
		e.Detail = string(reason.Code)
	}
	return e
}

func (p *Pattern) All() bool { return p.all }

// Groups is the number of ( ) that keep a piece.
func (p *Pattern) Groups() int { return p.re.NumSubexp() }

func Matches(text Value, p *Pattern) Value {
	return derive(NewBool(len(p.find(text.Reveal(), 1)) > 0), text, p.source)
}

// FindPattern gives the whole lines that match. Each line is searched alone.
func FindPattern(text Value, p *Pattern) Value {
	return findLines(text, p.source, p.re.MatchString)
}

// Extract gives the first part that matches, or a list of all of them with g. With one ( ), only
// the piece in it comes back.
func Extract(text Value, p *Pattern) (Value, error) {
	if p.Groups() > 1 {
		return Value{}, failure(diagnostic.TwoGroups, p.source)
	}
	s := text.Reveal()
	matches := p.find(s, p.limit())
	found := make([]string, 0, len(matches))
	for _, m := range matches {
		piece := m[len(m)-2:]
		if piece[0] < 0 {
			found = append(found, "")
			continue
		}
		found = append(found, s[piece[0]:piece[1]])
	}
	if p.all {
		return textList(found, text, p.source), nil
	}
	if len(found) == 0 {
		return Value{}, failure(diagnostic.NothingExtracted, text)
	}
	return derive(NewText(found[0]), text, p.source), nil
}

// ReplacePattern changes the first match, or all of them with g. The new text is plain text.
func ReplacePattern(text Value, p *Pattern, with Value) (Value, error) {
	s := text.Reveal()
	matches := p.find(s, p.limit())
	if len(matches) == 0 {
		return Value{}, failure(diagnostic.NothingReplaced, text)
	}
	var b strings.Builder
	done := 0
	for _, m := range matches {
		b.WriteString(s[done:m[0]])
		b.WriteString(with.Reveal())
		done = m[1]
	}
	b.WriteString(s[done:])
	return derive(NewText(b.String()), text, p.source, with), nil
}

func (p *Pattern) limit() int {
	if p.all {
		return -1
	}
	return 1
}

// find gives the places of the matches in s. With m, the \r of a \r\n is not part of a line, so
// the search runs without it and the places move back to s.
func (p *Pattern) find(s string, limit int) [][]int {
	if !p.multiline || !strings.Contains(s, "\r\n") {
		return p.re.FindAllStringSubmatchIndex(s, limit)
	}
	pieces := strings.Split(s, "\r\n")
	var cuts []int // where a \r left, as a place in the text without it
	at := 0
	for _, piece := range pieces[:len(pieces)-1] {
		at += len(piece)
		cuts = append(cuts, at)
		at++
	}
	matches := p.re.FindAllStringSubmatchIndex(strings.Join(pieces, "\n"), limit)
	for _, m := range matches {
		for i := 0; i < len(m); i += 2 {
			if m[i] < 0 {
				continue
			}
			// At a line break, a start goes after the \r. An end, or an empty match, goes before it.
			beforeStart, _ := slices.BinarySearch(cuts, m[i]+1)
			beforeEnd, _ := slices.BinarySearch(cuts, m[i+1])
			if m[i] == m[i+1] {
				beforeStart = beforeEnd
			}
			m[i] += beforeStart
			m[i+1] += beforeEnd
		}
	}
	return matches
}
