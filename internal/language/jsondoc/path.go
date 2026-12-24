package jsondoc

import (
	"slices"
	"strconv"
	"strings"
)

// Part is a piece of a path: text written in the task file, or the value of a ${ }.
type Part struct {
	Text  string
	Value bool // a value is always plain characters of one name, never path syntax
}

type stepKind int

const (
	field stepKind = iota
	index
	everyItem
)

type step struct {
	kind  stepKind
	name  string
	index int // negative counts from the end
}

// Path is a parsed path. The zero Path is the whole document.
type Path struct{ steps []step }

// Lists counts the [] of the path.
func (p Path) Lists() int {
	n := 0
	for _, s := range p.steps {
		if s.kind == everyItem {
			n++
		}
	}
	return n
}

func (p Path) String() string { return render(p.steps) }

func render(steps []step) string {
	var b strings.Builder
	for _, s := range steps {
		switch {
		case s.kind == everyItem:
			b.WriteString("[]")
		case s.kind == index:
			b.WriteString("[" + strconv.Itoa(s.index) + "]")
		case s.name == "" || strings.ContainsAny(s.name, ".[]'"):
			b.WriteString("['" + strings.NewReplacer(`\`, `\\`, `'`, `\'`).Replace(s.name) + "']")
		default:
			if b.Len() > 0 {
				b.WriteByte('.')
			}
			b.WriteString(s.name)
		}
	}
	return b.String()
}

type pathReader struct {
	text    string
	isValue []bool
	at      int
}

// syntax says whether the next byte is the given sign, written in the task file.
func (r *pathReader) syntax(sign byte) bool {
	return r.at < len(r.text) && r.text[r.at] == sign && !r.isValue[r.at]
}

func (r *pathReader) take(sign byte) bool {
	if !r.syntax(sign) {
		return false
	}
	r.at++
	return true
}

func badPath(reason string) *Error { return &Error{Code: BadPath, Reason: reason} }

// ParsePath reads a path such as results[0].name or assets[].url.
func ParsePath(parts ...Part) (Path, error) {
	var r pathReader
	for _, part := range parts {
		r.text += part.Text
		r.isValue = append(r.isValue, slices.Repeat([]bool{part.Value}, len(part.Text))...)
	}
	if r.text == "" {
		return Path{}, badPath("the path is empty")
	}
	if r.syntax('.') {
		err := badPath("a path does not start with a dot")
		err.Suggest = r.text[1:]
		return Path{}, err
	}
	var p Path
	for r.at < len(r.text) {
		var s step
		var err error
		switch {
		case r.take('['):
			s, err = r.bracket()
		case len(p.steps) > 0 && !r.take('.'):
			err = badPath("a dot or a [ is missing")
		default:
			s, err = r.name()
		}
		if err != nil {
			return Path{}, err
		}
		p.steps = append(p.steps, s)
	}
	return p, nil
}

func (r *pathReader) name() (step, error) {
	start := r.at
	for r.at < len(r.text) && !r.syntax('.') && !r.syntax('[') && !r.syntax(']') {
		r.at++
	}
	if r.at == start {
		return step{}, badPath("a name is missing")
	}
	return step{kind: field, name: r.text[start:r.at]}, nil
}

func (r *pathReader) bracket() (step, error) {
	if r.take(']') {
		return step{kind: everyItem}, nil
	}
	if r.take('\'') {
		return r.quoted()
	}
	start := r.at
	for r.at < len(r.text) && !r.syntax(']') {
		r.at++
	}
	digits := r.text[start:r.at]
	if !r.take(']') {
		return step{}, badPath("a ] is missing")
	}
	n, err := strconv.Atoi(digits)
	if err != nil || strconv.Itoa(n) != digits {
		return step{}, badPath("[ ] takes a position, as in [0] or [-1], a ['name'] or nothing")
	}
	return step{kind: index, index: n}, nil
}

func (r *pathReader) quoted() (step, error) {
	var name []byte
	for r.at < len(r.text) {
		if r.take('\'') {
			if !r.take(']') {
				return step{}, badPath("a ] is missing")
			}
			return step{kind: field, name: string(name)}, nil
		}
		// \' and \\ stand for the sign itself.
		if r.syntax('\\') && r.at+1 < len(r.text) && (r.text[r.at+1] == '\'' || r.text[r.at+1] == '\\') {
			r.at++
		}
		name = append(name, r.text[r.at])
		r.at++
	}
	return step{}, badPath("a ' is missing")
}
