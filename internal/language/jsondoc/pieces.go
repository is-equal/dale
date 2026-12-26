package jsondoc

import (
	"encoding/json/jsontext"
	"io"
	"math"
	"strconv"
	"strings"
)

// Pieces answers which texts of a secret dale hides wherever they appear. A JSON object or list gives its texts and
// its numbers. Another secret gives each line, and a line that is a JSON object or list gives what is in it.
// Only an empty line, or one with only spaces, has no piece. A piece can come twice.
func Pieces(secret string) []string {
	if strings.TrimSpace(secret) == "" {
		return nil
	}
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
		pieces = append(pieces, line)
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
			pieces = append(pieces, Pieces(unquote(raw))...)
		}
	}
	_, err := decoder.ReadToken()
	return pieces, err == io.EOF
}

// numberPieces has the number as written and in its shortest decimal form, because a program reads 1e3 and writes 1000.
func numberPieces(raw string) []string {
	pieces := []string{raw}
	number, err := strconv.ParseFloat(raw, 64)
	if err != nil || math.IsInf(number, 0) {
		return pieces
	}
	if short := strconv.FormatFloat(number, 'f', -1, 64); short != raw {
		pieces = append(pieces, short)
	}
	return pieces
}
