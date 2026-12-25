package terminal

import (
	"regexp"
	"slices"
	"strconv"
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
			s.addLine(visible(cleanLine(line), keptCode).text)
			for _, codes := range readings {
				s.addLine(visible(inQuotes[1:len(inQuotes)-1], codes).text)
			}
		}
	}
}

func (s *secrets) addLine(line string) {
	text := strings.TrimSpace(line)
	if text == "" {
		return
	}
	// A short secret with a space at one end is long enough only with the space.
	if utf8.RuneCountInString(text) >= minSecret {
		line = text
	}
	if utf8.RuneCountInString(line) >= minSecret && !slices.Contains(s.values, line) {
		s.values = append(s.values, line)
	}
}

// readings are the ways to take the codes out of a line. A program or a person can put one inside a secret, and
// a character such as \x9b can be a code alone or with the letters after it.
var readings = []*regexp.Regexp{keptCode, quotedCode, signCode}

// mask hides the secrets of a line that cleanLine or diagnostic.Quoted gave, also one with codes inside. Every
// text of dale goes through it.
func (s *secrets) mask(line string) string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if len(s.values) == 0 {
		return line
	}
	for _, codes := range readings {
		line, _ = s.hide(visible(line, codes), func(text string) int { return len(text) })
		if !strings.Contains(line, `\`) {
			break
		}
	}
	return line
}

// seal hides the secrets of a line that still has its codes. Without a code, a secret can lose a letter, and then
// mask does not find it: a terminal reads \x9bt as one code.
func (s *secrets) seal(line string) string {
	quoted := strconv.Quote(line)
	if sealed, err := strconv.Unquote(s.mask(quoted)); err == nil {
		return sealed
	}
	return line
}

// clean is cleanLine for a line that can have a secret. Only a line with a sign pays for seal.
func (s *secrets) clean(line string) string {
	if s.none() {
		return cleanLine(line)
	}
	line = strings.TrimRight(line, "\r")
	if signAt(line) < len(line) {
		return cleanLine(s.seal(line))
	}
	// Without a sign and a code, cleanLine has nothing to take out, and it would read the line again.
	if strings.IndexByte(line, '\x1b') < 0 {
		return line
	}
	return cleanLine(line)
}

func (s *secrets) none() bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return len(s.values) == 0
}

// signAt is the place of the first sign that can break a secret, or the end of the line. It skips the start of a
// color and of a link, because cleanLine and mask know them.
func signAt(line string) int {
	for i, r := range line {
		if ' ' <= r && r <= '~' {
			continue
		}
		isCode := r == '\x1b' && i+1 < len(line) && strings.IndexByte(`[]\`, line[i+1]) >= 0
		if isSign(r) && !isCode {
			return i
		}
	}
	return len(line)
}

// isSign tells whether nobody sees the character. A byte that is not UTF-8 comes as RuneError.
func isSign(r rune) bool { return r != '\t' && !strconv.IsPrint(r) || r == utf8.RuneError }

// plain is plainText for a text that can have a secret.
func (s *secrets) plain(text string) string {
	lines := strings.Split(text, "\n")
	for i, line := range lines {
		lines[i] = s.seal(line)
	}
	return plainText(strings.Join(lines, "\n"))
}

// show gives a value for a message, and masks it before a narrow line can cut a secret.
func (s *secrets) show(value string) string { return s.mask(diagnostic.Clear(value)) }

// maskOpen is mask for a line that goes on. The rest can be the start of a secret.
func (s *secrets) maskOpen(line string) (shown, rest string) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.hide(visible(line, keptCode), s.safe)
}

func (s *secrets) hide(seen seen, endOf func(text string) int) (shown, rest string) {
	end := endOf(seen.text)
	var out strings.Builder
	pos, codes := 0, seen.codes
	// The real codes inside a secret stay, because a color can go on after it.
	advance := func(to int, show bool) {
		for len(codes) > 0 && codes[0].at <= to {
			if show {
				out.WriteString(seen.text[pos:codes[0].at])
			}
			if show || codes[0].text[0] == '\x1b' {
				out.WriteString(s.replace(codes[0].text))
			}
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
