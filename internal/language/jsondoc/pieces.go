package jsondoc

import (
	"encoding/json/jsontext"
	"io"
	"math"
	"strconv"
	"strings"
)

// Pieces answers which texts of a secret dale hides wherever they appear. A JSON object or list gives its texts and
// its numbers. Another secret, or a JSON without any of them, gives each line, and a line follows the same rules.
// Only an empty line, or one with only spaces, has no piece. A piece can come twice.
func Pieces(secret string) []string {
	if strings.TrimSpace(secret) == "" {
		return nil
	}
	if pieces := inDocument(secret); len(pieces) > 0 {
		return pieces
	}
	var pieces []string
	for line := range strings.SplitSeq(secret, "\n") {
		if line = strings.TrimSpace(line); line == "" {
			continue
		}
		if inside := inDocument(line); len(inside) > 0 {
			pieces = append(pieces, inside...)
			continue
		}
		pieces = append(pieces, line)
	}
	return pieces
}

// inDocument gives the pieces of the texts and the numbers of a JSON object or list, and none for another text.
// A name that comes twice is accepted, because its two values are secret.
func inDocument(text string) []string {
	text = strings.TrimSpace(strings.TrimPrefix(text, string(bom)))
	if text == "" || text[0] != '{' && text[0] != '[' {
		return nil
	}
	var pieces []string
	decoder := jsontext.NewDecoder(strings.NewReader(text), jsontext.AllowDuplicateNames(true), jsontext.AllowInvalidUTF8(true))
	for first := true; first || decoder.StackDepth() > 0; first = false {
		container, read := decoder.StackIndex(decoder.StackDepth())
		isName := container == '{' && read%2 == 0
		kind := decoder.PeekKind()
		if kind != '"' && kind != '0' {
			if _, err := decoder.ReadToken(); err != nil {
				return nil
			}
			continue
		}
		raw, err := decoder.ReadValue()
		if err != nil {
			return nil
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
	if _, err := decoder.ReadToken(); err != io.EOF {
		return nil
	}
	return pieces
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
