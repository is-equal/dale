// Package jsondoc reads JSON by path and changes it without touching the rest of the text.
package jsondoc

import (
	"bytes"
	"encoding/json/jsontext"
	"errors"
	"fmt"
	"slices"
	"unicode/utf8"
)

var bom = []byte("\uFEFF")

// Doc is a parsed JSON text.
type Doc struct {
	src   []byte // the text as given, the only one that changes
	clean []byte // src with BOM, comments and trailing commas as spaces, so offsets agree
	root  *node
	file  bool
}

type node struct {
	kind       Kind
	name       string // of a member of an object
	at         int    // first byte of the member: the name in an object, the value in a list
	nameEnd    int    // the start of the value in a list
	start, end int    // the value
	kids       []*node
}

// ParseValue reads strict JSON, such as the answer of a program.
func ParseValue(text []byte) (*Doc, error) { return parse(slices.Clone(text), false) }

// ParseFile reads a JSON file, which can have comments, trailing commas and a BOM.
func ParseFile(data []byte) (*Doc, error) { return parse(slices.Clone(data), true) }

// Bytes is the whole text with its changes.
func (d *Doc) Bytes() []byte { return slices.Clone(d.src) }

func parse(src []byte, file bool) (*Doc, error) {
	clean := src
	if file {
		clean = blank(src)
	}
	if len(bytes.TrimSpace(clean)) == 0 {
		return nil, &Error{Code: NotJSON, Line: 1, Column: 1, Reason: "the text is empty"}
	}
	decoder := jsontext.NewDecoder(bytes.NewReader(clean))
	root, err := read(decoder)
	if err != nil {
		return nil, syntaxError(src, clean, file, int(decoder.InputOffset()), err)
	}
	if after := bytes.TrimLeft(clean[root.end:], " \t\r\n"); len(after) > 0 {
		err := errors.New("there is more text after the value")
		return nil, syntaxError(src, clean, file, len(clean)-len(after), err)
	}
	return &Doc{src: src, clean: clean, root: root, file: file}, nil
}

func read(decoder *jsontext.Decoder) (*node, error) {
	kind := decoder.PeekKind()
	if kind != '{' && kind != '[' {
		raw, err := decoder.ReadValue()
		if err != nil {
			return nil, err
		}
		end := int(decoder.InputOffset())
		n := &node{kind: Kind(raw.Kind()), start: end - len(raw), end: end}
		if n.kind == 'f' {
			n.kind = Bool
		}
		n.at, n.nameEnd = n.start, n.start
		return n, nil
	}
	if _, err := decoder.ReadToken(); err != nil {
		return nil, err
	}
	n := &node{kind: Kind(kind), start: int(decoder.InputOffset()) - 1}
	n.at, n.nameEnd = n.start, n.start
	for next := decoder.PeekKind(); next != '}' && next != ']'; next = decoder.PeekKind() {
		var name string
		var at, nameEnd int
		if n.kind == Object {
			raw, err := decoder.ReadValue()
			if err != nil {
				return nil, err
			}
			nameEnd = int(decoder.InputOffset())
			at = nameEnd - len(raw)
			name = unquote(raw)
		}
		kid, err := read(decoder)
		if err != nil {
			return nil, err
		}
		if n.kind == Object {
			kid.name, kid.at, kid.nameEnd = name, at, nameEnd
		}
		n.kids = append(n.kids, kid)
	}
	if _, err := decoder.ReadToken(); err != nil {
		return nil, err
	}
	n.end = int(decoder.InputOffset())
	return n, nil
}

// unquote takes a string that the decoder already accepted.
func unquote(raw []byte) string {
	text, _ := jsontext.AppendUnquote(nil, raw)
	return string(text)
}

func syntaxError(src, clean []byte, file bool, offset int, err error) *Error {
	var syntactic *jsontext.SyntacticError
	if errors.As(err, &syntactic) {
		offset = int(syntactic.ByteOffset)
	}
	offset = min(offset, len(clean))
	e := &Error{Code: NotJSON}
	e.Line, e.Column = place(src, offset)
	before, rest := bytes.TrimSpace(clean[:offset]), clean[offset:]
	switch {
	case errors.Is(err, jsontext.ErrDuplicateName):
		e.Code = DuplicateKey
		raw, _ := jsontext.NewDecoder(bytes.NewReader(rest)).ReadValue()
		e.Name = unquote(raw)
	case len(rest) == 0:
		e.Reason = "the text ends too soon"
	case len(before) == 0 && rest[0] == '<':
		e.Reason = "it starts with <"
	case file && bytes.HasPrefix(rest, []byte("/*")):
		e.Reason = "a comment has no end"
	case bytes.HasPrefix(rest, []byte("//")) || bytes.HasPrefix(rest, []byte("/*")):
		e.Reason = "a comment is only accepted in a JSON file"
	case bytes.ContainsAny(rest[:1], "}],") && len(before) > 0 && bytes.ContainsAny(before[len(before)-1:], ":,[{"):
		e.Reason = fmt.Sprintf("a value is missing before %c", rest[0])
	case syntactic != nil:
		e.Reason = syntactic.Err.Error()
	default:
		e.Reason = err.Error()
	}
	return e
}

// place gives the 1-based line and column, in characters, of an offset.
func place(src []byte, offset int) (line, column int) {
	start := bytes.LastIndexByte(src[:offset], '\n') + 1
	before := bytes.TrimPrefix(src[start:offset], bom)
	return bytes.Count(src[:start], []byte("\n")) + 1, utf8.RuneCount(before) + 1
}

func isSpace(c byte) bool { return c == ' ' || c == '\t' || c == '\n' || c == '\r' }

// commentEnd gives the offset after the comment that starts at i, or i when none starts there.
// A block comment without an end stays, so that the decoder refuses it.
func commentEnd(src []byte, i int) int {
	switch {
	case bytes.HasPrefix(src[i:], []byte("//")):
		if n := bytes.IndexAny(src[i:], "\r\n"); n >= 0 {
			return i + n
		}
		return len(src)
	case bytes.HasPrefix(src[i:], []byte("/*")):
		if n := bytes.Index(src[i+2:], []byte("*/")); n >= 0 {
			return i + 2 + n + 2
		}
	}
	return i
}

func blank(src []byte) []byte {
	clean := slices.Clone(src)
	wipe := func(from, to int) {
		for i := from; i < to; i++ {
			if clean[i] != '\n' && clean[i] != '\r' {
				clean[i] = ' '
			}
		}
	}
	if bytes.HasPrefix(src, bom) {
		wipe(0, len(bom))
	}
	// comma is trailing if a closing sign comes next.
	comma, previous := -1, byte(0)
	for i := 0; i < len(clean); {
		c := clean[i]
		if end := commentEnd(clean, i); end > i {
			wipe(i, end)
			i = end
			continue
		}
		if isSpace(c) {
			i++
			continue
		}
		if comma >= 0 && (c == '}' || c == ']') {
			clean[comma] = ' '
		}
		comma = -1
		// A comma right after an opening sign or another comma stays an error.
		if c == ',' && previous != '[' && previous != '{' && previous != ',' {
			comma = i
		}
		previous = c
		i++
		if c != '"' {
			continue
		}
		for i < len(clean) && clean[i] != '"' {
			if clean[i] == '\\' {
				i++
			}
			i++
		}
		i++
	}
	return clean
}
