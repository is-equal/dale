package jsondoc

import "slices"

// Value is one value of a document.
type Value struct {
	Kind Kind
	Text string // a string without quotes; the other kinds as written, without comments
}

type Op int

const (
	Is Op = iota + 1
	IsNot
	Less
	LessOrEqual
	Greater
	GreaterOrEqual
)

// Where is a filter over the items of a [] path. Set only one of All, Any, Not and Field.
type Where struct {
	All []*Where // and
	Any []*Where // or
	Not *Where

	Field Path
	Op    Op
	// The right side of Is and IsNot: nil, yes or no, or a text.
	Nil   bool
	YesNo bool // Text is "yes" or "no"
	Text  string
	// Compare gives the sign of field minus the right side. It is required for an order and
	// optional for Is and IsNot, for a right side that is not equal as a text, such as 22.x.
	Compare func(field string) (int, error)
}

// Get gives the one value of a path without [].
func (d *Doc) Get(p Path) (Value, error) {
	n, err := find(d.root, nil, p.steps)
	if err != nil {
		return Value{}, err
	}
	if n.kind == NullKind {
		return Value{}, &Error{Code: Null, Path: p.String()}
	}
	return d.value(n), nil
}

// List gives the values of a path with [], in the order of the text. A filter needs exactly one [].
func (d *Doc) List(p Path, where *Where) ([]Value, error) {
	if p.Lists() == 0 || where != nil && p.Lists() != 1 {
		return nil, badPath("the path needs a [], and only one with where")
	}
	values := []Value{}
	err := d.collect(&values, d.root, nil, p.steps, where)
	if err != nil {
		return nil, err
	}
	return values, nil
}

func (d *Doc) collect(values *[]Value, from *node, done, rest []step, where *Where) error {
	at := slices.IndexFunc(rest, func(s step) bool { return s.kind == everyItem })
	if at < 0 {
		n, err := find(from, done, rest)
		if err != nil {
			return err
		}
		if n.kind == NullKind {
			code := Null
			if len(rest) == 0 {
				code = NullItem
			}
			return &Error{Code: code, Path: render(slices.Concat(done, rest))}
		}
		*values = append(*values, d.value(n))
		return nil
	}
	list, err := findKind(from, List, done, rest[:at])
	if err != nil {
		return err
	}
	for i, item := range list.kids {
		itemPath := slices.Concat(done, rest[:at], []step{{kind: index, index: i}})
		keep := true
		if where != nil {
			keep, err = d.matches(item, itemPath, where)
		}
		if err == nil && keep {
			err = d.collect(values, item, itemPath, rest[at+1:], nil)
		}
		if err != nil {
			err.(*Error).InItem = true
			return err
		}
	}
	return nil
}

func (d *Doc) matches(item *node, path []step, w *Where) (bool, error) {
	switch {
	case w.Not != nil:
		ok, err := d.matches(item, path, w.Not)
		return !ok, err
	case w.All != nil:
		for _, part := range w.All {
			if ok, err := d.matches(item, path, part); !ok || err != nil {
				return false, err
			}
		}
		return true, nil
	case w.Any != nil:
		for _, part := range w.Any {
			if ok, err := d.matches(item, path, part); ok || err != nil {
				return ok, err
			}
		}
		return false, nil
	}
	return d.test(item, path, w)
}

func (d *Doc) test(item *node, path []step, w *Where) (bool, error) {
	n, err := find(item, path, w.Field.steps)
	if err != nil && !err.(*Error).Missing() {
		return false, err
	}
	if err != nil || n.kind == NullKind {
		if w.Op == Is {
			return w.Nil, nil
		}
		return w.Op == IsNot && !w.Nil, nil
	}
	if w.Nil {
		return w.Op == IsNot, nil
	}
	text := d.value(n).Text
	if w.Compare == nil {
		equal := text == w.Text
		// JSON writes yes as true, and a text "yes" also reads as yes.
		if w.YesNo {
			equal = equal || w.Text == "yes" && text == "true" || w.Text == "no" && text == "false"
		}
		return equal == (w.Op == Is), nil
	}
	sign, err := w.Compare(text)
	if err != nil {
		full := render(slices.Concat(path, w.Field.steps))
		return false, &Error{Code: CannotRead, Path: full, Value: text, Err: err}
	}
	switch w.Op {
	case Is:
		return sign == 0, nil
	case IsNot:
		return sign != 0, nil
	case Less:
		return sign < 0, nil
	case LessOrEqual:
		return sign <= 0, nil
	case Greater:
		return sign > 0, nil
	default:
		return sign >= 0, nil
	}
}

// Keys gives the names of an object, in the order of the text. The zero Path is the whole document.
func (d *Doc) Keys(p Path) ([]string, error) {
	n, err := findKind(d.root, Object, nil, p.steps)
	if err != nil {
		return nil, err
	}
	return n.names(), nil
}

func (n *node) names() []string {
	names := make([]string, len(n.kids))
	for i, kid := range n.kids {
		names[i] = kid.name
	}
	return names
}

// find walks the steps, none of them [], from a node that is at the path done.
func find(from *node, done, steps []step) (*node, error) {
	n := from
	for i, s := range steps {
		if s.kind == everyItem {
			return nil, badPath("[] does not go here")
		}
		want := Object
		if s.kind == index {
			want = List
		}
		if err := n.expect(want, done, steps[:i]); err != nil {
			return nil, err
		}
		at := n.child(s)
		if at >= 0 {
			n = n.kids[at]
			continue
		}
		if s.kind == index {
			full := render(slices.Concat(done, steps[:i+1]))
			return nil, &Error{Code: NoPosition, Path: full, Count: len(n.kids)}
		}
		return nil, &Error{Code: NoField, Path: render(slices.Concat(done, steps[:i])), Name: s.name, Names: n.names()}
	}
	return n, nil
}

func findKind(from *node, want Kind, done, steps []step) (*node, error) {
	n, err := find(from, done, steps)
	if err != nil {
		return nil, err
	}
	return n, n.expect(want, done, steps)
}

// expect refuses a node of another kind. The node is at the path done and steps.
func (n *node) expect(want Kind, done, steps []step) error {
	if n.kind == want {
		return nil
	}
	path := render(slices.Concat(done, steps))
	if n.kind == NullKind {
		return &Error{Code: Null, Path: path}
	}
	return &Error{Code: WrongKind, Path: path, Got: n.kind, Want: want}
}

// child gives the position of the step among the children, or -1.
func (n *node) child(s step) int {
	if s.kind == field {
		return slices.IndexFunc(n.kids, func(kid *node) bool { return kid.name == s.name })
	}
	at := s.index
	if at < 0 {
		at += len(n.kids)
	}
	if at < 0 || at >= len(n.kids) {
		return -1
	}
	return at
}

func (d *Doc) value(n *node) Value {
	raw := d.clean[n.start:n.end]
	if n.kind == String {
		return Value{Kind: String, Text: unquote(raw)}
	}
	return Value{Kind: n.kind, Text: string(raw)}
}
