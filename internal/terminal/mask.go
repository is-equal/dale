package terminal

import (
	"maps"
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
	mu    sync.Mutex
	whole map[string]bool // each secret, because a for can keep the same one many times
	known known
	added []string // the pieces that are not in known yet
}

// add holds the lock for all of its work, because no text can appear between a secret that is known and its pieces.
func (s *secrets) add(values []string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.whole == nil {
		s.whole = map[string]bool{}
	}
	for _, value := range values {
		if !s.whole[value] {
			s.whole[value] = true
			s.added = append(s.added, hiddenForms(value)...)
		}
	}
}

// count grows with each new secret, so the same number says that a text from before still hides all of them.
func (s *secrets) count() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.whole)
}

// hiddenForms gives each piece of a secret as it is, for a line with escapes, and also without the signs that nobody
// sees, and as diagnostic.Quoted and system.ShellWord write it.
func hiddenForms(secret string) []string {
	var forms []string
	for _, piece := range jsondoc.Pieces(secret) {
		forms = append(forms, piece)
		if strings.Contains(piece, "'") {
			forms = append(forms, strings.ReplaceAll(piece, "'", `'\''`))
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
	for _, reading := range cleanReadings(piece) {
		if text := strings.TrimSpace(reading.text); text != "" && !strings.ContainsFunc(text, isSign) {
			looks = append(looks, text)
		}
	}
	return looks
}

// all puts the pieces in order only when a text needs them, because a for can add thousands of secrets.
func (s *secrets) all() known {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.added) > 0 {
		all := slices.Concat(s.known.pieces, s.added)
		slices.Sort(all)
		s.known, s.added = newKnown(slices.Compact(all), slices.Collect(maps.Keys(s.whole))), nil
	}
	return s.known
}

// show gives a text for a message.
func (s *secrets) show(text diagnostic.Text) shown {
	return s.showWith(text, func(value shown) shown { return value })
}

// showWith is show, and changes each value after its secrets are hidden. The words of dale and of the file stay.
func (s *secrets) showWith(text diagnostic.Text, change func(shown) shown) shown {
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
		if origin != diagnostic.FromDale {
			cleaned = string(change(shown(cleaned)))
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

// has tells whether a message with this text shows less than all of it.
func (s *secrets) has(text diagnostic.Text) bool { return s.maskLines(text) != text }

// maskLines is mask for a message, which can have line breaks. A secret never goes over one. A command to copy goes away
// with its line if it has a secret.
func (s *secrets) maskLines(text diagnostic.Text) diagnostic.Text {
	if len(s.all().pieces) == 0 {
		return text
	}
	var out []diagnostic.Text
	at := 0
	for row := range strings.SplitSeq(text.Raw(), "\n") {
		start, line := at, text.Slice(at, at+len(row))
		at += len(row) + 1
		masked := s.replace(line, false)
		if masked != line && line.HasCommand() {
			continue
		}
		if len(out) > 0 {
			out = append(out, text.Slice(start-1, start))
		}
		out = append(out, masked)
	}
	return diagnostic.Concat(out...)
}

// mask hides the secrets of a line, also with codes or signs inside. A secret can begin in a word of dale and end in a
// value. Then only the value is hidden, because a word of dale that is missing says what the secret is.
func (s *secrets) mask(line diagnostic.Text) diagnostic.Text { return s.replace(line, true) }

// replace is mask, and says what happens to a code inside a secret. In the output of a program it stays, because a color
// can go on after the secret. A message has no colors of a value, so there the code is only a part of the secret.
func (s *secrets) replace(line diagnostic.Text, keepsCodes bool) diagnostic.Text {
	known := s.all()
	if len(known.pieces) == 0 {
		return line
	}
	parts, _ := known.in(line.Raw())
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
			if !isSecret || keepsCodes {
				code := line.Slice(codes[0].from, codes[0].to)
				out = append(out, code.Instead(s.maskLink(code.Raw())))
			}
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
func (k known) in(line string) (parts []span, open int) {
	open = len(line)
	if len(k.pieces) == 0 {
		return nil, open
	}
	for _, reading := range readings(line) {
		found, start := k.pieces.find(reading.text)
		encoded, first := k.encoded(reading.text)
		found, start = append(found, encoded...), min(start, first)
		for _, part := range found {
			parts = append(parts, reading.place(part))
		}
		if start < len(reading.text) {
			open = min(open, reading.place(span{start, len(reading.text)}).from)
		}
	}
	return together(parts), open
}

func (p pieces) has(text string) bool {
	_, found := slices.BinarySearch(p, text)
	return found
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
