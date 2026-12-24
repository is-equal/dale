package terminal

import (
	"slices"
	"strings"
	"sync"
	"unicode/utf8"

	"github.com/is-equal/dale/internal/diagnostic"
)

const (
	maskText = "***"
	// minSecret keeps the output readable: a secret such as "dev" would remove common words.
	minSecret = 4
)

type secrets struct {
	mu     sync.RWMutex
	values []string
}

// add takes each line of a secret, because a program or an error can show one line of a key.
func (s *secrets) add(values []string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, value := range values {
		for line := range strings.SplitSeq(value, "\n") {
			inQuotes := diagnostic.Quoted(line)
			s.addLine(line)
			s.addLine(plainText(line))
			s.addLine(visible(cleanLine(line)).text)
			s.addLine(inQuotes[1 : len(inQuotes)-1])
		}
	}
}

func (s *secrets) addLine(line string) {
	line = strings.TrimSpace(line)
	if utf8.RuneCountInString(line) >= minSecret && !slices.Contains(s.values, line) {
		s.values = append(s.values, line)
	}
}

// mask hides the secrets of a line that cleanLine gave, also one with colors inside.
func (s *secrets) mask(line string) string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if len(s.values) == 0 {
		return line
	}
	shown, _ := s.hide(line, func(text string) int { return len(text) })
	return shown
}

// maskOpen is mask for a line that goes on. The rest can be the start of a secret.
func (s *secrets) maskOpen(line string) (shown, rest string) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.hide(line, s.safe)
}

func (s *secrets) hide(line string, endOf func(text string) int) (shown, rest string) {
	seen := visible(line)
	end := endOf(seen.text)
	var out strings.Builder
	pos, codes := 0, seen.codes
	// The codes inside a secret stay, because a color can go on after it.
	advance := func(to int, show bool) {
		for len(codes) > 0 && codes[0].at <= to {
			if show {
				out.WriteString(seen.text[pos:codes[0].at])
			}
			out.WriteString(s.replace(codes[0].text))
			pos, codes = codes[0].at, codes[1:]
		}
		if show {
			out.WriteString(seen.text[pos:to])
		}
		pos = to
	}
	for _, hidden := range s.spans(seen.text) {
		if hidden.from >= end {
			break
		}
		advance(hidden.from, true)
		out.WriteString(maskText)
		advance(hidden.to, false)
	}
	advance(max(pos, end), true)
	rest = seen.text[pos:]
	advance(len(seen.text), false)
	return out.String(), rest
}

// replace is for a text without codes, such as the address of a link.
func (s *secrets) replace(text string) string {
	var out strings.Builder
	pos := 0
	for _, hidden := range s.spans(text) {
		out.WriteString(text[pos:hidden.from] + maskText)
		pos = hidden.to
	}
	return out.String() + text[pos:]
}

// safe is the first byte that can begin a secret that is not complete.
func (s *secrets) safe(text string) int {
	cut := len(text)
	for _, v := range s.values {
		for from := max(0, len(text)-len(v)+1); from < cut; from++ {
			if strings.HasPrefix(v, text[from:]) {
				cut = from
			}
		}
	}
	return cut
}

type span struct{ from, to int }

// spans gives one part for each group of secrets that touch.
func (s *secrets) spans(text string) []span {
	var all []span
	for _, v := range s.values {
		for from := 0; ; from++ {
			i := strings.Index(text[from:], v)
			if i < 0 {
				break
			}
			from += i
			all = append(all, span{from, from + len(v)})
		}
	}
	slices.SortFunc(all, func(a, b span) int { return a.from - b.from })
	var groups []span
	for _, next := range all {
		last := len(groups) - 1
		if last >= 0 && next.from <= groups[last].to {
			groups[last].to = max(groups[last].to, next.to)
			continue
		}
		groups = append(groups, next)
	}
	return groups
}
