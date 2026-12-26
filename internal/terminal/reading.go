package terminal

import (
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"unicode/utf8"

	"github.com/charmbracelet/x/ansi"
)

var (
	colorCode = regexp.MustCompile(`^\x1b\[[0-9;:]*m$`)
	linkCode  = regexp.MustCompile(`^\x1b\]8;[^\x00-\x1f\x7f-\x{9f}]*(\x07|\x1b\\)$`)
	keptCode  = regexp.MustCompile(`\x1b\[[0-9;:]*m|\x1b\]8;[^\x00-\x1f\x7f-\x{9f}]*(\x07|\x1b\\)`)
	// quotedSign has what diagnostic.Quoted writes for a character that nobody sees, and quotedCode has the whole code
	// that such a character begins: a color, a title and the short ones. The first part is a \ of the text.
	quotedSign = regexp.MustCompile(quotedText + signInQuotes)
	quotedCode = regexp.MustCompile(quotedText + quotedColor + `|` + quotedTitle + `(…|.*?\\(a|x9c|u009c|x1b\\\\))|` + quotedShort + `|` + signInQuotes)
	// quotedOpen is quotedCode for the rest of a line that has no end of a title.
	quotedOpen = sync.OnceValue(func() *regexp.Regexp {
		return regexp.MustCompile(quotedText + quotedColor + `|` + quotedTitle + `…|` + quotedShort + `|` + signInQuotes)
	})
	quotedText = `\\\\|` + keptCode.String() + `|`
	quotedEnds = []string{`\a`, `\x9c`, `\u009c`, `\x1b\\`}
)

const (
	quotedColor  = `\\(x1b\[|x9b|u009b)[0-?]*[ -/]*[@-~]`
	quotedTitle  = `\\(x1b[\]PX^_]|(x9|u009)[08def])`
	quotedShort  = `\\x1b[ -/]*[0-~]`
	signInQuotes = `\\([abfrv]|x[0-9a-f]{2}|u[0-9a-f]{4}|U[0-9a-f]{8})`
)

// reading is a line without its codes and its signs, and the way back to the places in the line.
type reading struct {
	text string
	cuts []cut
}

// cut is a place of the text where the line has more. gone has the bytes that are missing until here.
type cut struct{ at, gone int }

func without(line string, places []span) reading {
	if len(places) == 0 {
		return reading{text: line}
	}
	var text strings.Builder
	var cuts []cut
	pos, gone := 0, 0
	for _, place := range places {
		text.WriteString(line[pos:place.from])
		gone += place.to - place.from
		cuts = append(cuts, cut{text.Len(), gone})
		pos = place.to
	}
	text.WriteString(line[pos:])
	return reading{text.String(), cuts}
}

// from gives the place in the line of the first byte of a part, and to gives the one after its last byte.
func (r reading) from(at int) int { return at + r.goneBefore(at+1) }

func (r reading) to(at int) int { return at + r.goneBefore(at) }

func (r reading) goneBefore(at int) int {
	i := sort.Search(len(r.cuts), func(i int) bool { return r.cuts[i].at >= at })
	if i == 0 {
		return 0
	}
	return r.cuts[i-1].gone
}

// readings are the ways to take the codes and the signs out of a line. A program or a person can put one inside a
// secret. A character such as \x9b can be a sign alone, or a code with the letters after it, and diagnostic.Quoted
// writes both in letters.
func readings(line string) []reading {
	codes := keptCodes(line)
	all := []reading{without(line, codes)}
	if strings.ContainsFunc(all[0].text, isSign) {
		all = append(all, without(line, signs(line, codes, false)), without(line, signs(line, codes, true)))
	}
	if strings.Contains(line, `\`) {
		all = append(all, without(line, withoutText(line, matches(line, quotedSign))), without(line, withoutText(line, quotedCodes(line))))
	}
	return all
}

// keptCodes gives the places of the colors and the links.
func keptCodes(line string) []span {
	if strings.IndexByte(line, '\x1b') < 0 {
		return nil
	}
	return matches(line, keptCode)
}

func matches(line string, pattern *regexp.Regexp) []span {
	var places []span
	for _, place := range pattern.FindAllStringIndex(line, -1) {
		places = append(places, span{place[0], place[1]})
	}
	return places
}

// quotedCodes changes the pattern after the last end of a title. Without it, each title that has no end reads the rest
// of the line again, and the work is the square of the size.
func quotedCodes(line string) []span {
	lastEnd := -1
	for _, end := range quotedEnds {
		lastEnd = max(lastEnd, strings.LastIndex(line, end))
	}
	var places []span
	for at, pattern := 0, quotedCode; ; {
		if at > lastEnd {
			pattern = quotedOpen()
		}
		place := pattern.FindStringIndex(line[at:])
		if place == nil {
			return places
		}
		places = append(places, span{at + place[0], at + place[1]})
		at += place[1]
	}
}

// withoutText leaves out the places of a \ of the text.
func withoutText(line string, places []span) []span {
	return slices.DeleteFunc(places, func(place span) bool { return line[place.from:place.to] == `\\` })
}

// signs gives the places of the codes, and of each sign that is not in one: alone, or with the code that it begins.
func signs(line string, codes []span, wholeCode bool) []span {
	var places []span
	for at := 0; at < len(line); {
		if len(codes) > 0 && codes[0].from <= at {
			places = append(places, codes[0])
			at, codes = codes[0].to, codes[1:]
			continue
		}
		r, size := utf8.DecodeRuneInString(line[at:])
		if isSign(r) {
			if wholeCode {
				size = codeSize(line[at:])
			}
			places = append(places, span{at, at + size})
		}
		at += size
		for len(codes) > 0 && codes[0].from < at {
			codes = codes[1:]
		}
	}
	return places
}

// codeSize counts the bytes of the code at the start of the text. The characters from \u0080 to \u009f begin one as
// ESC and a letter do, and some terminals also read the single byte.
func codeSize(text string) int {
	r, size := utf8.DecodeRuneInString(text)
	if r == utf8.RuneError && size == 1 {
		r = rune(text[0])
	}
	isLong := r == '\x1b'
	if !isLong && (r < 0x80 || r > 0x9f) {
		return size
	}
	code := text[:min(len(text), maxCode)]
	shorter := 0
	if !isLong {
		code = "\x1b" + string(r-0x40) + code[size:]
		shorter = 2 - size
	}
	_, _, n, _ := ansi.DecodeSequence(code, ansi.NormalState, nil)
	return max(n-shorter, size)
}

// isSign tells whether nobody sees the character. A byte that is not UTF-8 comes as RuneError.
func isSign(r rune) bool { return r != '\t' && !strconv.IsPrint(r) || r == utf8.RuneError }
