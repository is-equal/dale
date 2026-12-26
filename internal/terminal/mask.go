package terminal

import (
	"slices"
	"sort"
	"strings"
	"sync"

	"github.com/is-equal/dale/internal/diagnostic"
	"github.com/is-equal/dale/internal/language/jsondoc"
)

const maskText = "***"

// shown is a text that can go to the screen: words of this package, or what secrets gave for a text from outside.
// A constant becomes one by itself and a string does not, so the compiler finds a text that nobody looked at. Write
// shown(…) only for a name of the file, a number, or a text that is already shown.
type shown string

type secrets struct {
	mu     sync.Mutex
	known  map[string]bool // each secret, because a for can keep the same one many times
	pieces pieces
	added  []string // the ones that are not in pieces yet
}

// add holds the lock for all of its work, because no text can appear between a secret that is known and its pieces.
func (s *secrets) add(values []string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.known == nil {
		s.known = map[string]bool{}
	}
	for _, value := range values {
		if !s.known[value] {
			s.known[value] = true
			s.added = append(s.added, hiddenForms(value)...)
		}
	}
}

// hiddenForms gives each piece of a secret also without the signs that nobody sees, and as diagnostic.Quoted writes it.
func hiddenForms(secret string) []string {
	var forms []string
	for _, piece := range jsondoc.Pieces(secret) {
		if !strings.ContainsFunc(piece, isSign) {
			forms = append(forms, piece)
		}
		if strings.ContainsFunc(piece, isSign) || strings.ContainsAny(piece, `"\`) {
			forms = append(forms, looksOf(piece)...)
			forms = append(forms, looksOf(diagnostic.FromOutsideEscaped.Written(piece))...)
		}
	}
	return forms
}

func looksOf(piece string) []string {
	var looks []string
	for _, reading := range readings(piece) {
		if text := strings.TrimSpace(reading.text); text != "" && !strings.ContainsFunc(text, isSign) {
			looks = append(looks, text)
		}
	}
	return looks
}

// all puts the pieces in order only when a text needs them, because a for can add thousands of secrets.
func (s *secrets) all() pieces {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.added) > 0 {
		all := slices.Concat(s.pieces, s.added)
		slices.Sort(all)
		s.pieces, s.added = slices.Compact(all), nil
	}
	return s.pieces
}

// show gives a text for a message.
func (s *secrets) show(text diagnostic.Text) shown {
	var out strings.Builder
	for origin, part := range s.maskLines(text).Parts() {
		cleaned := part
		if origin == diagnostic.FromDale || origin == diagnostic.FromOutside {
			cleaned = plainText(part)
		}
		// Without a code, two parts of a secret can come together.
		if origin == diagnostic.FromOutside && cleaned != part {
			cleaned = s.maskLines(diagnostic.Outside(cleaned)).Raw()
		}
		out.WriteString(origin.Written(cleaned))
	}
	return shown(out.String())
}

// output gives a line of a program.
func (s *secrets) output(line string) shown { return s.line(diagnostic.Outside(line)) }

// line gives a line that a program writes or that a task prints. It also looks for the secrets in the clean line,
// because without a code two parts of one can come together.
func (s *secrets) line(line diagnostic.Text) shown {
	masked := s.mask(line.Slice(0, len(strings.TrimRight(line.Raw(), "\r"))))
	if cleaned := cleanLine(masked); cleaned != masked {
		masked = s.mask(cleaned)
	}
	return shown(masked.String())
}

// maskLines is mask for a text with line breaks, because a secret never goes over one.
func (s *secrets) maskLines(text diagnostic.Text) diagnostic.Text {
	if len(s.all()) == 0 {
		return text
	}
	var out []diagnostic.Text
	at := 0
	for line := range strings.Lines(text.Raw()) {
		end := at + len(strings.TrimSuffix(line, "\n"))
		out = append(out, s.mask(text.Slice(at, end)), text.Slice(end, at+len(line)))
		at += len(line)
	}
	return diagnostic.Concat(out...)
}

// mask hides the secrets of a line, also with codes or signs inside. A secret can begin in a word of dale and end in a
// value. Then only the value is hidden, because a word of dale that is missing says what the secret is.
func (s *secrets) mask(line diagnostic.Text) diagnostic.Text {
	pieces := s.all()
	if len(pieces) == 0 {
		return line
	}
	parts, _ := pieces.in(line.Raw())
	parts = fromOutside(line, parts)
	codes := keptCodes(line.Raw())
	if len(parts)+len(codes) == 0 {
		return line
	}
	out := make([]diagnostic.Text, 0, 2*(len(parts)+len(codes))+1)
	pos := 0
	advance := func(to int, isSecret bool) {
		for len(codes) > 0 && codes[0].from < to {
			if !isSecret && pos < codes[0].from {
				out = append(out, line.Slice(pos, codes[0].from))
			}
			// The codes inside a secret stay, because a color can go on after it.
			code := line.Slice(codes[0].from, codes[0].to)
			out = append(out, code.Instead(s.maskLink(code.Raw())))
			pos, codes = codes[0].to, codes[1:]
		}
		if !isSecret && pos < to {
			out = append(out, line.Slice(pos, to))
		}
		pos = max(pos, to)
	}
	for _, part := range parts {
		advance(part.from, false)
		out = append(out, line.Slice(part.from, part.to).Instead(maskText))
		advance(part.to, true)
	}
	advance(len(line.Raw()), false)
	return diagnostic.Concat(out...)
}

// fromOutside takes the words of dale out of the parts.
func fromOutside(line diagnostic.Text, parts []span) []span {
	var outside []span
	for _, part := range parts {
		from := part.from
		for at := part.from; at < part.to; at++ {
			if line.OriginAt(at) != diagnostic.FromDale {
				continue
			}
			if from < at {
				outside = append(outside, span{from, at})
			}
			from = at + 1
		}
		if from < part.to {
			outside = append(outside, span{from, part.to})
		}
	}
	return outside
}

func (s *secrets) maskOutside(text string) string { return s.mask(diagnostic.Outside(text)).Raw() }

// maskLink hides the secrets in the address of a link, and leaves a color as it is.
func (s *secrets) maskLink(code string) string {
	const start = "\x1b]8;"
	if !strings.HasPrefix(code, start) {
		return code
	}
	body := strings.TrimSuffix(strings.TrimSuffix(code[len(start):], "\a"), "\x1b\\")
	params, address, _ := strings.Cut(body, ";")
	return start + s.maskOutside(params) + ";" + s.maskOutside(address) + code[len(start)+len(body):]
}

// maskOpen is mask for a line that goes on. The rest can be the start of a secret.
func (s *secrets) maskOpen(line string) (masked, rest string) {
	parts, end := s.all().in(line)
	for _, part := range parts {
		if part.from < end {
			end = max(end, part.to)
		}
	}
	return s.maskOutside(line[:end]), line[end:]
}

type span struct{ from, to int }

// together puts the parts in order, and makes one of the ones that touch.
func together(parts []span) []span {
	slices.SortFunc(parts, func(a, b span) int { return a.from - b.from })
	var groups []span
	for _, next := range parts {
		last := len(groups) - 1
		if last >= 0 && next.from <= groups[last].to {
			groups[last].to = max(groups[last].to, next.to)
			continue
		}
		groups = append(groups, next)
	}
	return groups
}

// pieces are the texts to hide, in order and each one once. The ones with the same start are together, so they are a
// tree of prefixes without its nodes. Nobody changes the slice, so a reader needs no lock.
type pieces []string

// in gives the parts of a line that are secret, and open, the first byte that can begin a secret that is not complete.
func (p pieces) in(line string) (parts []span, open int) {
	open = len(line)
	if len(p) == 0 {
		return nil, open
	}
	for _, reading := range readings(line) {
		found, start := p.find(reading.text)
		for _, part := range found {
			parts = append(parts, span{reading.from(part.from), reading.to(part.to)})
		}
		if start < len(reading.text) {
			open = min(open, reading.from(start))
		}
	}
	return together(parts), open
}

// find follows the text from each of its bytes, while a piece has the same start.
func (p pieces) find(text string) (found []span, open int) {
	open = len(text)
	for from := range len(text) {
		same, to := p, from
		for size := 0; len(same) > 0; size++ {
			size += same.shared(size, text[from+size:])
			if len(same[0]) == size {
				to = from + size
				if same = same[1:]; len(same) == 0 {
					break
				}
			}
			if from+size == len(text) {
				open = min(open, from)
				break
			}
			same = same.with(size, text[from+size])
		}
		if to == from {
			continue
		}
		if last := len(found) - 1; last >= 0 && from <= found[last].to {
			found[last].to = max(found[last].to, to)
		} else {
			found = append(found, span{from, to})
		}
	}
	return found, open
}

// shared counts, in large steps, the letters from a place on that the text and all the pieces have. The ones between
// the first and the last piece also have what these two share. Without it, a long secret that repeats itself costs the
// square of its size.
func (p pieces) shared(at int, text string) int {
	const step = 64
	first, last := p[0][at:], p[len(p)-1][at:]
	size := 0
	for most := min(len(first), len(last), len(text)); size+step <= most; size += step {
		if next := text[size : size+step]; first[size:size+step] != next || last[size:size+step] != next {
			break
		}
	}
	return size
}

// with keeps the pieces that have this letter at a place. All of them are longer, and have the same letters before.
func (p pieces) with(at int, letter byte) pieces {
	p = p[sort.Search(len(p), func(i int) bool { return p[i][at] >= letter }):]
	return p[:sort.Search(len(p), func(i int) bool { return p[i][at] > letter })]
}
