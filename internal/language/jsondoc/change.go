package jsondoc

import (
	"bytes"
	"encoding/json/jsontext"
	"slices"
	"strings"
)

// edit replaces src[from:to] with text.
type edit struct {
	from, to int
	text     string
}

// Set changes the value of a path, or creates the last name of it. The kind of a value stays:
// only null can become anything, and anything can become null.
func (d *Doc) Set(p Path, value JSON) error {
	parent, last, err := d.parent(p)
	if err != nil {
		return err
	}
	kind := kindOf(value)
	at := parent.child(last)
	if at < 0 && last.kind == field {
		return d.apply(d.insert(parent, last.name, value)...)
	}
	if at < 0 {
		return &Error{Code: NoPosition, Path: p.String(), Count: len(parent.kids)}
	}
	old := parent.kids[at]
	if old.kind != kind && old.kind != NullKind && kind != NullKind {
		return &Error{Code: ChangeKind, Path: p.String(), Got: old.kind, Want: kind}
	}
	// The same text keeps its bytes, such as \u00e9.
	if kind == String && old.kind == String && unquote(d.src[old.start:old.end]) == unquote([]byte(value)) {
		return nil
	}
	return d.apply(edit{old.start, old.end, d.layout(value, d.indent(old.at), parent, old)})
}

// Add puts a value at the end of a list that exists.
func (d *Doc) Add(p Path, value JSON) error {
	list, err := findKind(d.root, List, nil, p.steps)
	if err != nil {
		return err
	}
	return d.apply(d.insert(list, "", value)...)
}

// Remove takes a field or an item out. What is already missing is done.
func (d *Doc) Remove(p Path) error {
	parent, last, err := d.parent(p)
	if missing(err) {
		return nil
	}
	if err != nil {
		return err
	}
	at := parent.child(last)
	if at < 0 {
		return nil
	}
	return d.apply(d.cut(parent, at)...)
}

func missing(err error) bool {
	e, ok := err.(*Error)
	return ok && e.Missing()
}

// parent finds the object or list that holds the last step of the path.
func (d *Doc) parent(p Path) (*node, step, error) {
	if len(p.steps) == 0 {
		return nil, step{}, badPath("the path is empty")
	}
	last := p.steps[len(p.steps)-1]
	if p.Lists() > 0 {
		return nil, last, badPath("[] does not go here")
	}
	want := Object
	if last.kind == index {
		want = List
	}
	n, err := findKind(d.root, want, nil, p.steps[:len(p.steps)-1])
	return n, last, err
}

func kindOf(value JSON) Kind {
	switch c := value[0]; c {
	case 't', 'f':
		return Bool
	case 'n', '"', '{', '[':
		return Kind(c)
	}
	return Number
}

// apply makes the edits, which do not overlap, and reads the text again.
func (d *Doc) apply(edits ...edit) error {
	slices.SortStableFunc(edits, func(a, b edit) int { return b.from - a.from })
	src := slices.Clone(d.src)
	for _, e := range edits {
		src = slices.Replace(src, e.from, e.to, []byte(e.text)...)
	}
	changed, err := parse(src, d.file)
	if err != nil {
		return err
	}
	*d = *changed
	return nil
}

// insert puts a new child after the last one, in the style of that neighbor.
func (d *Doc) insert(parent *node, name string, value JSON) []edit {
	if len(parent.kids) == 0 {
		return []edit{d.insertFirst(parent, name, value)}
	}

	last := parent.kids[len(parent.kids)-1]
	colon := string(d.src[last.nameEnd:last.start])
	if strings.Trim(colon, " \t:") != "" {
		colon = ": "
	}
	separator := string(d.src[len(bytes.TrimRight(d.src[:last.at], " \t\r\n")):last.at])
	ownLine := len(bytes.TrimSpace(d.clean[d.lineStart(last.at):last.at])) == 0
	if separator == "" && len(parent.kids) == 1 && d.hasLines() {
		separator = " "
	}

	comma := d.skip(last.end)
	trailing := d.src[comma] == ','
	after := last.end
	if trailing {
		after = comma + 1
	}
	end, lineComment := d.sameLine(after)
	// Nothing can follow a // comment on its line.
	if ownLine || lineComment {
		separator = d.newline() + d.indent(last.at)
	}
	neighbors := []*node{parent}
	if parent.kind == List {
		neighbors = append(neighbors, last)
	}
	text := separator + label(parent, name, colon) + d.layout(value, d.indent(last.at), neighbors...)
	if trailing {
		return []edit{{end, end, text + ","}}
	}
	if end == last.end {
		return []edit{{end, end, "," + text}}
	}
	return []edit{{last.end, last.end, ","}, {end, end, text}}
}

func (d *Doc) insertFirst(parent *node, name string, value JSON) edit {
	inside := d.src[parent.start+1 : parent.end-1]
	outer := d.indent(parent.start)
	inner := outer + d.unit()
	text := d.layout(value, inner)
	// A list with a short item stays on its line, as people write it.
	onLines := d.hasLines() && (parent.kind == Object || strings.Contains(text, "\n"))
	if !onLines && len(bytes.TrimSpace(inside)) == 0 && !bytes.ContainsRune(inside, '\n') {
		at := parent.start + 1
		return edit{at, at, label(parent, name, ":") + text}
	}
	at := parent.start + 1 + len(bytes.TrimRight(inside, " \t\r\n"))
	text = d.newline() + inner + label(parent, name, ": ") + text
	if !bytes.ContainsRune(d.src[at:parent.end-1], '\n') {
		text += d.newline() + outer
	}
	return edit{at, at, text}
}

// label is what comes before the value of a new child: its name, or nothing in a list.
func label(parent *node, name, colon string) string {
	if parent.kind == List {
		return ""
	}
	quoted, _ := FromText(name)
	return string(quoted) + colon
}

// layout opens a value on several lines if the file has lines and no neighbor is on one line.
func (d *Doc) layout(value JSON, indent string, neighbors ...*node) string {
	if !d.hasLines() || slices.ContainsFunc(neighbors, d.onOneLine) {
		return string(value)
	}
	text := jsontext.Value(value)
	if err := text.Indent(jsontext.WithIndentPrefix(indent), jsontext.WithIndent(d.unit())); err != nil {
		return string(value)
	}
	return strings.ReplaceAll(string(text), "\n", d.newline())
}

func (d *Doc) onOneLine(n *node) bool {
	return len(n.kids) > 0 && !bytes.ContainsRune(d.src[n.start:n.end], '\n')
}

func (d *Doc) hasLines() bool { return bytes.ContainsRune(bytes.TrimSpace(d.src), '\n') }

func (d *Doc) newline() string {
	if bytes.Contains(d.src, []byte("\r\n")) {
		return "\r\n"
	}
	return "\n"
}

func (d *Doc) lineStart(i int) int { return bytes.LastIndexByte(d.src[:i], '\n') + 1 }

// cut takes the child out with its comma, and with its line when the line holds nothing else.
func (d *Doc) cut(parent *node, at int) []edit {
	kid := parent.kids[at]
	if len(parent.kids) == 1 && len(bytes.TrimSpace(d.src[parent.start+1:kid.at])) == 0 &&
		len(bytes.Trim(d.src[kid.end:parent.end-1], " \t\r\n,")) == 0 {
		return []edit{{parent.start + 1, parent.end - 1, ""}}
	}

	next := d.skip(kid.end)
	hasNext := d.src[next] == ','
	previous := -1
	if !hasNext && at > 0 {
		previous = d.skip(parent.kids[at-1].end)
	}

	lineStart := d.lineStart(kid.at)
	after := kid.end
	if hasNext {
		after = next + 1
	}
	end, _ := d.sameLine(after)
	for end < len(d.src) && (d.src[end] == ' ' || d.src[end] == '\t' || d.src[end] == '\r') {
		end++
	}
	ownLine := len(bytes.TrimLeft(d.src[lineStart:kid.at], " \t")) == 0 && end < len(d.src) && d.src[end] == '\n'
	if ownLine {
		edits := []edit{{lineStart, end + 1, ""}}
		if previous >= 0 {
			edits = append(edits, edit{previous, previous + 1, ""})
		}
		return edits
	}

	switch {
	case hasNext && len(bytes.TrimSpace(d.src[kid.end:next])) == 0:
		end := next + 1
		for d.src[end] == ' ' || d.src[end] == '\t' {
			end++
		}
		return []edit{{kid.at, end, ""}}
	case hasNext:
		return []edit{{kid.at, kid.end, ""}, {next, next + 1, ""}}
	case previous >= 0 && len(bytes.TrimSpace(d.src[previous+1:kid.at])) == 0:
		return []edit{{previous, kid.end, ""}}
	case previous >= 0:
		return []edit{{previous, previous + 1, ""}, {kid.at, kid.end, ""}}
	}
	return []edit{{kid.at, kid.end, ""}}
}

// skip gives the next byte from i that is not a space or part of a comment.
func (d *Doc) skip(i int) int {
	for i < len(d.src) {
		switch end := commentEnd(d.src, i); {
		case isSpace(d.src[i]):
			i++
		case d.file && end > i:
			i = end
		default:
			return i
		}
	}
	return i
}

// sameLine gives the end of the comments that start on the line of i, or i when there is none.
func (d *Doc) sameLine(i int) (end int, lineComment bool) {
	end = i
	for d.file {
		for i < len(d.src) && (d.src[i] == ' ' || d.src[i] == '\t') {
			i++
		}
		next := commentEnd(d.src, i)
		if next == i {
			break
		}
		lineComment = lineComment || d.src[i+1] == '/'
		i, end = next, next
	}
	return end, lineComment
}

// indent is the space at the start of the line of i.
func (d *Doc) indent(i int) string {
	line := d.src[d.lineStart(i):i]
	return string(line[:len(line)-len(bytes.TrimLeft(line, " \t"))])
}

// unit is one step of indent: that of the first member on its own line.
func (d *Doc) unit() string {
	for _, kid := range d.root.kids {
		if indent := d.indent(kid.at); indent != "" {
			return indent
		}
	}
	return "  "
}
