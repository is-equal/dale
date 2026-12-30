package terminal

import (
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/charmbracelet/x/ansi"
)

// Most calls show no color of a program and have no secret, so only the first use compiles an expression.
var (
	colorCode = compiled(`^` + colorForm + `$`)
	linkCode  = compiled(`^` + linkForm + `$`)
	keptCode  = compiled(keptForm)
	// quotedSign has what diagnostic.Quoted writes for a character that nobody sees, and quotedCode has the whole code
	// that such a character begins: a color, a title and the short ones. The first part is a \ of the text.
	quotedSign = compiled(quotedText + signInQuotes)
	quotedCode = compiled(quotedText + quotedColor + `|` + quotedTitle + `(…|.*?\\(a|x9c|u009c|x1b\\\\))|` + quotedShort + `|` + signInQuotes)
	// quotedOpen is quotedCode for the rest of a line that has no end of a title.
	quotedOpen = compiled(quotedText + quotedColor + `|` + quotedTitle + `…|` + quotedShort + `|` + signInQuotes)
	quotedEnds = []string{`\a`, `\x9c`, `\u009c`, `\x1b\\`}
)

const (
	colorForm    = `\x1b\[[0-9;:]*m`
	linkForm     = `\x1b\]8;[^\x00-\x1f\x7f-\x{9f}]*(\x07|\x1b\\)`
	keptForm     = colorForm + `|` + linkForm
	quotedText   = `\\\\|` + keptForm + `|`
	quotedColor  = `\\(x1b\[|x9b|u009b)[0-?]*[ -/]*[@-~]`
	quotedTitle  = `\\(x1b[\]PX^_]|(x9|u009)[08def])`
	quotedShort  = `\\x1b[ -/]*[0-~]`
	signInQuotes = `\\([abfrv]|x[0-9a-f]{2}|u[0-9a-f]{4}|U[0-9a-f]{8})`
)

// reading is a line in another form, such as without its codes and its signs, and the way back to the places in the line.
type reading struct {
	text string
	cuts []cut
	of   *reading // the one that it was made from, or nil for the line itself
}

// cut is a part of the text that the line writes in another way: size bytes from at on, and none for a code that is
// gone. from and to are the place in the line.
type cut struct{ at, size, from, to int }

func without(line string, places []span) reading {
	return replaced(line, places, func(string) string { return "" })
}

// replaced puts another text in each of the places.
func replaced(line string, places []span, other func(part string) string) reading {
	if len(places) == 0 {
		return reading{text: line}
	}
	var text strings.Builder
	cuts := make([]cut, 0, len(places))
	pos := 0
	for _, place := range places {
		text.WriteString(line[pos:place.from])
		part := other(line[place.from:place.to])
		cuts = append(cuts, cut{text.Len(), len(part), place.from, place.to})
		text.WriteString(part)
		pos = place.to
	}
	text.WriteString(line[pos:])
	return reading{text: text.String(), cuts: cuts}
}

// place gives the place in the line of a part of the text. A part of an escape takes the whole escape, and a code that
// touches an end of the part stays out.
func (r reading) place(part span) span {
	if i := sort.Search(len(r.cuts), func(i int) bool { return r.cuts[i].at >= part.to }); i > 0 {
		before := r.cuts[i-1]
		part.to = before.to + max(0, part.to-before.at-before.size)
	}
	if i := sort.Search(len(r.cuts), func(i int) bool { return r.cuts[i].at > part.from }); i > 0 {
		before := r.cuts[i-1]
		if part.from < before.at+before.size {
			part.from = before.from
		} else {
			part.from += before.to - before.at - before.size
		}
	}
	if r.of != nil {
		return r.of.place(part)
	}
	return part
}

// readings are the ways to read a line: without the codes and the signs, and with each escape as the text that it
// writes. The second time is for an escape inside another one, as in the address of a JSON.
func readings(line string) []reading {
	all := cleanReadings(line)
	once := unescaped(all[0])
	all = append(all, once...)
	for _, reading := range once {
		all = append(all, unescaped(reading)...)
	}
	return all
}

// cleanReadings are the ways to take the codes and the signs out of a line. A program or a person can put one inside a
// secret. A character such as \x9b can be a sign alone, or a code with the letters after it, and diagnostic.Quoted
// writes both in letters.
func cleanReadings(line string) []reading {
	codes := keptCodes(line)
	all := []reading{without(line, codes)}
	if strings.ContainsFunc(all[0].text, isSign) {
		all = append(all, without(line, signs(line, codes, false)), without(line, signs(line, codes, true)))
	}
	if strings.Contains(line, `\`) {
		all = append(all, without(line, withoutText(line, matches(line, quotedSign()))), without(line, withoutText(line, quotedCodes(line))))
	}
	return all
}

// keptCodes gives the places of the colors and the links.
func keptCodes(line string) []span {
	if strings.IndexByte(line, '\x1b') < 0 {
		return nil
	}
	return matches(line, keptCode())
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
	for at, pattern := 0, quotedCode(); ; {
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
