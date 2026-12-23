package jsondoc

import "slices"

// Value is one value of a document.
type Value struct {
	Kind   Kind
	Text   string // a string without quotes; the other kinds as written, without comments
	Line   int
	Column int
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

// Where is a filter over the items of a [] path. Set All, Any, Not or Field.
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
	n, err := d.find(d.root, nil, p.steps)
	if err != nil {
		return Value{}, err
	}
	if n.kind == NullKind {
		return Value{}, d.fail(n, &Error{Code: Null, Path: p.String()})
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
		n, err := d.find(from, done, rest)
		if err != nil {
			return err
		}
		if n.kind == NullKind {
			code := Null
			if len(rest) == 0 {
				code = NullItem
			}
			return d.fail(n, &Error{Code: code, Path: render(slices.Concat(done, rest))})
		}
		*values = append(*values, d.value(n))
		return nil
	}
	list, err := d.find(from, done, rest[:at])
	if err != nil {
		return err
	}
	path := slices.Concat(done, rest[:at])
	if list.kind == NullKind {
		return d.fail(list, &Error{Code: Null, Path: render(path)})
	}
	if list.kind != List {
		return d.fail(list, &Error{Code: WrongKind, Path: render(path), Got: list.kind, Want: List})
	}
	for i, item := range list.kids {
		itemPath := append(slices.Clip(path), step{kind: index, index: i})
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
	n, err := d.find(item, path, w.Field.steps)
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
		return false, d.fail(n, &Error{Code: CannotRead, Path: full, Value: text, Err: err})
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
	n, err := d.find(d.root, nil, p.steps)
	if err != nil {
		return nil, err
	}
	if n.kind == NullKind {
		return nil, d.fail(n, &Error{Code: Null, Path: p.String()})
	}
	if n.kind != Object {
		return nil, d.fail(n, &Error{Code: WrongKind, Path: p.String(), Got: n.kind, Want: Object})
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
func (d *Doc) find(from *node, done, steps []step) (*node, error) {
	n := from
	for i, s := range steps {
		if s.kind == everyItem {
			return nil, badPath("[] does not go here")
		}
		path := func() string { return render(slices.Concat(done, steps[:i])) }
		want := Object
		if s.kind == index {
			want = List
		}
		if n.kind == NullKind {
			return nil, d.fail(n, &Error{Code: Null, Path: path()})
		}
		if n.kind != want {
			return nil, d.fail(n, &Error{Code: WrongKind, Path: path(), Got: n.kind, Want: want})
		}
		at := n.child(s)
		if at >= 0 {
			n = n.kids[at]
			continue
		}
		if s.kind == index {
			full := render(slices.Concat(done, steps[:i+1]))
			return nil, d.fail(n, &Error{Code: NoPosition, Path: full, Count: len(n.kids)})
		}
		names := n.names()
		return nil, d.fail(n, &Error{Code: NoField, Path: path(), Name: s.name, Names: names, Closest: closest(s.name, names)})
	}
	return n, nil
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

func (d *Doc) fail(n *node, e *Error) *Error {
	e.Line, e.Column = place(d.src, d.lines, n.start)
	return e
}

func (d *Doc) value(n *node) Value {
	raw := d.clean[n.start:n.end]
	v := Value{Kind: n.kind, Text: string(raw)}
	if n.kind == String {
		v.Text = unquote(raw)
	}
	v.Line, v.Column = place(d.src, d.lines, n.start)
	return v
}
