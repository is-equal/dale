package terminal

import (
	"index/suffixarray"
	"slices"
	"sort"
	"strings"
)

// alphabet is one way to write bytes in letters: hexadecimal or base64. dale reads the letters of a line back to their
// bytes and does not write the secret in letters, because the letters of a secret change with the text before it and
// with the size of the lines.
type alphabet struct {
	bits  int       // that one letter has
	group int       // how many letters end at the end of a byte
	value [256]int8 // of a letter, or -1
}

var alphabets = []alphabet{
	lettersOf(4, 2, "0123456789abcdef", "0123456789ABCDEF"),
	lettersOf(6, 4, base64Letters+"+/", base64Letters+"-_"),
}

const base64Letters = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789"

func lettersOf(bits, group int, forms ...string) alphabet {
	a := alphabet{bits: bits, group: group}
	for i := range a.value {
		a.value[i] = -1
	}
	for _, letters := range forms {
		for value := range len(letters) {
			a.value[letters[value]] = int8(value)
		}
	}
	return a
}

// words gives the places of the letters that stand together.
func (a *alphabet) words(text string) []span {
	var all []span
	for from := 0; from < len(text); from++ {
		to := from
		for to < len(text) && a.value[text[to]] >= 0 {
			to++
		}
		if to > from {
			all = append(all, span{from, to})
			from = to
		}
	}
	return all
}

// bytes reads the letters. rest is not 0 if the last letter has a part of one more byte.
func (a *alphabet) bytes(letters string) (all string, rest int) {
	out := make([]byte, 0, len(letters)*a.bits/8)
	bits := 0
	for i := range len(letters) {
		rest = rest<<a.bits | int(a.value[letters[i]])
		if bits += a.bits; bits >= 8 {
			bits -= 8
			out = append(out, byte(rest>>bits))
			rest &= 1<<bits - 1
		}
	}
	return string(out), rest
}

// smallestPart is the size of the smallest part of a secret that dale looks for inside a longer text in letters. A
// smaller one, or a smaller secret, is there by chance too often, so it must be all that the letters say.
const smallestPart = 4

// encoded gives the parts of a text that write a secret in letters, and open as find does.
func (k known) encoded(text string) (parts []span, open int) {
	open = len(text)
	for i := range alphabets {
		a := &alphabets[i]
		for _, word := range a.words(text) {
			for skip := range a.group {
				from := word.from + skip
				if skip > 0 && (word.to-from)*a.bits/8 < smallestPart {
					break // most words of an output are small
				}
				decoded, rest := a.bytes(text[from:word.to])
				found, start := k.inBytes(decoded, skip == 0 && rest == 0)
				for _, part := range found {
					parts = append(parts, a.letters(text, word, from, part, len(decoded)))
				}
				if word.to == len(text) && start < len(decoded) {
					open = min(open, from+start*8/a.bits)
				}
			}
		}
	}
	return parts, open
}

// letters gives the place of the letters of some bytes. At an end of the word it takes all the letters that are left,
// because they can have some bits of the secret.
func (a *alphabet) letters(text string, word span, from int, part span, size int) span {
	place := span{from + part.from*8/a.bits, from + (part.to*8+a.bits-1)/a.bits}
	if part.from == 0 {
		place.from = word.from
	}
	if part.to == size {
		place.to = word.to
		for a.bits == 6 && place.to < len(text) && text[place.to] == '=' {
			place.to++
		}
	}
	return place
}

// inBytes finds the whole pieces, and what a line break cut: the part of a secret at the start and at the end.
func (k known) inBytes(text string, isAll bool) (found []span, open int) {
	if isAll && k.pieces.has(strings.TrimSuffix(text, "\n")) { // echo writes the line break
		return []span{{0, len(text)}}, len(text)
	}
	if k.parts == nil {
		return nil, len(text)
	}
	found, open = k.long.find(text)
	if len(text) < smallestPart {
		return found, open
	}
	if head := longest(len(text), func(size int) bool { return k.hasPart(text[:size]) }); head > 0 {
		found = append(found, span{0, head})
	}
	if tail := longest(len(text), func(size int) bool { return k.hasPart(text[len(text)-size:]) }); tail > 0 {
		found = append(found, span{len(text) - tail, len(text)})
	}
	return found, open
}

// longest gives the largest size that has the part, or 0 if the smallest one has none.
func longest(most int, has func(size int) bool) int {
	if !has(smallestPart) {
		return 0
	}
	return smallestPart + sort.Search(most-smallestPart, func(i int) bool { return !has(smallestPart + i + 1) })
}

func (k known) hasPart(text string) bool { return len(k.parts.Lookup([]byte(text), 1)) > 0 }

// known is what dale looks for in a line.
type known struct {
	pieces pieces
	long   pieces             // the ones that can be a part of a longer text in letters
	parts  *suffixarray.Index // finds any part of a secret, or nil if all of them are small
}

// newKnown takes the pieces in order. The whole secrets are there for a line break inside the letters.
func newKnown(all pieces, whole []string) known {
	k := known{pieces: all}
	for _, piece := range all {
		if len(piece) >= smallestPart {
			k.long = append(k.long, piece)
		}
	}
	texts := slices.Clone([]string(k.long))
	for _, secret := range whole {
		if len(secret) >= smallestPart && !k.long.has(secret) {
			texts = append(texts, secret)
		}
	}
	if len(texts) > 0 {
		k.parts = suffixarray.New([]byte(strings.Join(texts, "\x00")))
	}
	return k
}
