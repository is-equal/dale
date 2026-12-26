package jsondoc

import (
	"encoding/base64"
	"encoding/hex"
	"encoding/json/jsontext"
	"io"
	"math"
	"slices"
	"strconv"
	"strings"
)

// Pieces answers which texts of a secret dale hides wherever they appear. A JSON object or list gives its texts and
// its numbers. Another secret gives each line, and a line that is a JSON object or list gives what is in it. Each text
// also comes in hex and in base64.
// Only an empty line, or one with only spaces, has no piece. A piece can come twice.
func Pieces(secret string) []string {
	if strings.TrimSpace(secret) == "" {
		return nil
	}
	return append(plainPieces(secret), encoded(secret)...)
}

func plainPieces(secret string) []string {
	if pieces, ok := inDocument(secret); ok {
		return pieces
	}
	var pieces []string
	for line := range strings.SplitSeq(secret, "\n") {
		if line = strings.TrimSpace(line); line == "" {
			continue
		}
		if inside, ok := inDocument(line); ok {
			pieces = append(pieces, inside...)
			continue
		}
		pieces = append(append(pieces, line), encoded(line)...)
	}
	return pieces
}

// inDocument gives the pieces of the texts and the numbers of a JSON object or list. ok is false for another text.
// A name that comes twice is accepted, because its two values are secret.
func inDocument(text string) (pieces []string, ok bool) {
	text = strings.TrimSpace(strings.TrimPrefix(text, string(bom)))
	if text == "" || text[0] != '{' && text[0] != '[' {
		return nil, false
	}
	decoder := jsontext.NewDecoder(strings.NewReader(text), jsontext.AllowDuplicateNames(true), jsontext.AllowInvalidUTF8(true))
	for first := true; first || decoder.StackDepth() > 0; first = false {
		container, read := decoder.StackIndex(decoder.StackDepth())
		isName := container == '{' && read%2 == 0
		kind := decoder.PeekKind()
		if kind != '"' && kind != '0' {
			if _, err := decoder.ReadToken(); err != nil {
				return nil, false
			}
			continue
		}
		raw, err := decoder.ReadValue()
		if err != nil {
			return nil, false
		}
		if isName {
			continue
		}
		if kind == '0' {
			pieces = append(pieces, numberPieces(string(raw))...)
		} else {
			pieces = append(pieces, stringPieces(string(raw))...)
		}
	}
	_, err := decoder.ReadToken()
	return pieces, err == io.EOF
}

// numberPieces has the number as written and in its shortest decimal form, because a program reads 1e3 and writes 1000.
func numberPieces(raw string) []string {
	pieces := append(encoded(raw), raw)
	number, err := strconv.ParseFloat(raw, 64)
	if err != nil || math.IsInf(number, 0) {
		return pieces
	}
	if short := strconv.FormatFloat(number, 'f', -1, 64); short != raw {
		pieces = append(append(pieces, short), encoded(short)...)
	}
	return pieces
}

func stringPieces(raw string) []string { return Pieces(unquote([]byte(raw))) }

func encoded(text string) []string {
	lower := hex.EncodeToString([]byte(text))
	forms := others(text, append([]string{lower, strings.ToUpper(lower)}, inBase64(text)...))
	return append(forms, linesOfBase64(text)...)
}

var base64URL = strings.NewReplacer("+", "-", "/", "_")

// smallestInside is the size of a secret whose part inside a larger base64, such as user:password, has at least 4
// letters in each of its 3 places. A shorter part, such as MQ, is common in other texts.
const smallestInside = 4

func inBase64(text string) []string {
	forms := wholeBase64(text)
	for _, padded := range forms {
		forms = append(forms, strings.TrimRight(padded, "="))
	}
	if len(text) >= smallestInside {
		for before := range 3 {
			all := base64.RawStdEncoding.EncodeToString([]byte(strings.Repeat(" ", before) + text))
			// The first and the last letter can also have bits of the other texts.
			forms = append(forms, all[(before*8+5)/6:(before+len(text))*8/6])
		}
	}
	return inBothAlphabets(forms)
}

// wholeBase64 is also for echo, which puts a line break after the secret.
func wholeBase64(text string) []string {
	return []string{base64.StdEncoding.EncodeToString([]byte(text)), base64.StdEncoding.EncodeToString([]byte(text + "\n"))}
}

// linesOfBase64 is for a base64 that is too long for one line of PEM, 64 letters, or of MIME, 76.
func linesOfBase64(text string) []string {
	var lines []string
	for _, whole := range wholeBase64(text) {
		for _, size := range []int{64, 76} {
			for rest := whole; len(whole) > size && len(rest) > 0; rest = rest[min(size, len(rest)):] {
				lines = append(lines, rest[:min(size, len(rest))])
			}
		}
	}
	return inBothAlphabets(lines)
}

func inBothAlphabets(forms []string) []string {
	for _, form := range forms {
		if strings.ContainsAny(form, "+/") {
			forms = append(forms, base64URL.Replace(form))
		}
	}
	return forms
}

// others leaves out the forms that are the text itself, and the ones that come twice.
func others(text string, forms []string) []string {
	var different []string
	for _, form := range forms {
		if form != text && !slices.Contains(different, form) {
			different = append(different, form)
		}
	}
	return different
}
