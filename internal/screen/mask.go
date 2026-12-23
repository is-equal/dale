package screen

import (
	"bytes"
	"slices"
	"sync"
	"unicode/utf8"
)

const (
	maskText = "***"
	// minSecret keeps the output readable: a secret such as "dev" would remove common words.
	minSecret = 4
)

type secrets struct {
	mu     sync.RWMutex
	values [][]byte
}

func (s *secrets) add(values []string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, v := range values {
		if utf8.RuneCountInString(v) >= minSecret {
			s.values = append(s.values, []byte(v))
		}
	}
}

func (s *secrets) mask(text string) string {
	m := masker{secrets: s}
	head := string(m.write([]byte(text)))
	return head + string(m.flush())
}

// masker hides the secrets of one stream, also a secret that is cut between two writes.
type masker struct {
	secrets *secrets
	held    []byte
	// covered is how many bytes of held belong to a secret whose *** is already written.
	covered int
}

type span struct{ from, to int }

func (m *masker) write(b []byte) []byte {
	m.secrets.mu.RLock()
	defer m.secrets.mu.RUnlock()
	if len(m.secrets.values) == 0 && len(m.held) == 0 {
		return b
	}
	m.held = append(m.held, b...)
	return m.release(m.safe())
}

// flush gives what write held back, at the end of the stream.
func (m *masker) flush() []byte {
	m.secrets.mu.RLock()
	defer m.secrets.mu.RUnlock()
	return m.release(len(m.held))
}

// safe is the first held byte that can begin a secret that is not complete.
func (m *masker) safe() int {
	cut := len(m.held)
	for _, v := range m.secrets.values {
		for from := max(0, len(m.held)-len(v)+1); from < cut; from++ {
			if bytes.HasPrefix(v, m.held[from:]) {
				cut = from
			}
		}
	}
	return cut
}

// release writes the bytes before cut, with one *** for each group of secrets that touch.
func (m *masker) release(cut int) []byte {
	var out []byte
	pos := m.covered
	for _, s := range m.spans() {
		if s.from >= cut {
			break
		}
		if s.from > pos || pos == 0 {
			out = append(out, m.held[pos:s.from]...)
			out = append(out, maskText...)
		}
		pos = max(pos, s.to)
	}
	if pos < cut {
		out = append(out, m.held[pos:cut]...)
	}
	m.covered = max(pos-cut, 0)
	m.held = slices.Clone(m.held[cut:])
	return out
}

func (m *masker) spans() []span {
	var spans []span
	for _, v := range m.secrets.values {
		for from := 0; ; from++ {
			i := bytes.Index(m.held[from:], v)
			if i < 0 {
				break
			}
			from += i
			spans = append(spans, span{from, from + len(v)})
		}
	}
	slices.SortFunc(spans, func(a, b span) int { return a.from - b.from })
	return spans
}
