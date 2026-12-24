package value

import (
	"strings"
	"unicode/utf8"

	"github.com/is-equal/dale/internal/diagnostic"
)

func Contains(text, search Value) (Value, error) {
	if search.Reveal() == "" {
		return Value{}, failure(diagnostic.EmptySearch, search)
	}
	return derive(NewBool(strings.Contains(text.Reveal(), search.Reveal())), text, search), nil
}

// Lines splits at \n and \r\n. The line break at the end adds no item.
func Lines(text Value) Value {
	return derive(textList(splitLines(text.Reveal())), text)
}

func splitLines(s string) []string {
	var lines []string
	for line := range strings.Lines(s) {
		// A \r at the end of the text has no \n, so it is not a line break.
		if text, ended := strings.CutSuffix(line, "\n"); ended {
			line = strings.TrimSuffix(text, "\r")
		}
		lines = append(lines, line)
	}
	return lines
}

func textList(texts []string) Value {
	items := make([]Value, len(texts))
	for i, t := range texts {
		items[i] = NewText(t)
	}
	return NewList(items...)
}

func Split(text, separator Value) (Value, error) {
	if separator.Reveal() == "" {
		return Value{}, failure(diagnostic.EmptySearch, separator)
	}
	if text.Reveal() == "" {
		return NewList(), nil
	}
	return derive(textList(strings.Split(text.Reveal(), separator.Reveal())), text, separator), nil
}

// Find gives the whole lines that contain the exact text.
func Find(text, search Value) (Value, error) {
	if search.Reveal() == "" {
		return Value{}, failure(diagnostic.EmptySearch, search)
	}
	return findLines(text, search, func(line string) bool {
		return strings.Contains(line, search.Reveal())
	}), nil
}

func findLines(text, search Value, matches func(string) bool) Value {
	var found []string
	for _, line := range splitLines(text.Reveal()) {
		if matches(line) {
			found = append(found, line)
		}
	}
	return derive(textList(found), text, search)
}

// Replace changes every occurrence of the exact text.
func Replace(text, old, with Value) (Value, error) {
	if old.Reveal() == "" {
		return Value{}, failure(diagnostic.EmptySearch, old)
	}
	if !strings.Contains(text.Reveal(), old.Reveal()) {
		return Value{}, failure(diagnostic.NothingReplaced, text)
	}
	replaced := strings.ReplaceAll(text.Reveal(), old.Reveal(), with.Reveal())
	return derive(NewText(replaced), text, old, with), nil
}

func Upper(text Value) Value { return derive(NewText(strings.ToUpper(text.Reveal())), text) }

func Lower(text Value) Value { return derive(NewText(strings.ToLower(text.Reveal())), text) }

func Trim(text Value) Value {
	return derive(NewText(strings.Trim(text.Reveal(), blanks)), text)
}

// Floor drops the decimals of a number that has a dot.
func Floor(text Value) (Value, error) {
	whole, decimals, dotted := strings.Cut(strings.Trim(text.Reveal(), blanks), ".")
	if !isDigits(whole) || (dotted && !isDigits(decimals)) {
		return Value{}, failure(diagnostic.NotNumber, text)
	}
	n, err := parseNumber(NewText(whole))
	if err != nil {
		return Value{}, failure(diagnostic.TooBig, text)
	}
	return derive(NewNumber(n), text), nil
}

type Side uint8

const (
	Left Side = iota
	Right
)

// A wider text only fills the memory.
const maxPad = 1 << 20

func Pad(text Value, side Side, width, filler Value) (Value, error) {
	if utf8.RuneCountInString(filler.Reveal()) != 1 {
		return Value{}, failure(diagnostic.OneCharacter, filler)
	}
	if width.Number() > maxPad {
		return Value{}, failure(diagnostic.TooBig, width)
	}
	s := text.Reveal()
	missing := max(int(width.Number())-utf8.RuneCountInString(s), 0)
	fill := strings.Repeat(filler.Reveal(), missing)
	if side == Left {
		return derive(NewText(fill+s), text, filler, width), nil
	}
	return derive(NewText(s+fill), text, filler, width), nil
}
