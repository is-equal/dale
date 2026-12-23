package jsondoc

import (
	"bytes"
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
		return d.fail(parent, &Error{Code: NoPosition, Path: p.String(), Count: len(parent.kids)})
	}
	old := parent.kids[at]
	if old.kind != kind && old.kind != NullKind && kind != NullKind {
		return d.fail(old, &Error{Code: ChangeKind, Path: p.String(), Got: old.kind, Want: kind})
	}
	// The same text keeps its bytes, such as \u00e9.
	if kind == String && old.kind == String && unquote(d.src[old.start:old.end]) == unquote([]byte(value)) {
		return nil
	}
	return d.apply(edit{old.start, old.end, string(value)})
}

// Add puts a value at the end of a list that exists.
func (d *Doc) Add(p Path, value JSON) error {
	list, err := d.find(d.root, nil, p.steps)
	if err != nil {
		return err
	}
	if list.kind != List {
		return d.fail(list, &Error{Code: WrongKind, Path: p.String(), Got: list.kind, Want: List})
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
	before := p.steps[:len(p.steps)-1]
	n, err := d.find(d.root, nil, before)
	if err != nil {
		return nil, last, err
	}
	want := Object
	if last.kind == index {
		want = List
	}
	if n.kind == NullKind {
		return nil, last, d.fail(n, &Error{Code: Null, Path: render(before)})
	}
	if n.kind != want {
		return nil, last, d.fail(n, &Error{Code: WrongKind, Path: render(before), Got: n.kind, Want: want})
	}
	return n, last, nil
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
	newline := "\n"
	if bytes.Contains(d.src, []byte("\r\n")) {
		newline = "\r\n"
	}
	multiline := bytes.ContainsRune(bytes.TrimSpace(d.src), '\n')
	member := func(colon string) string {
		if parent.kind == List {
			return string(value)
		}
		quoted, _ := FromText(name)
		return string(quoted) + colon + string(value)
	}
	if len(parent.kids) == 0 {
		return []edit{d.insertFirst(parent, member, newline, multiline)}
	}

	last := parent.kids[len(parent.kids)-1]
	colon := ":"
	if parent.kind == Object {
		colon = string(d.clean[last.nameEnd:last.start])
		if strings.ContainsAny(colon, "\r\n") {
			colon = ": "
		}
	}
	spaceFrom := len(bytes.TrimRight(d.clean[:last.at], " \t\r\n"))
	separator := string(d.clean[spaceFrom:last.at])
	ownLine := strings.ContainsRune(separator, '\n')
	if separator == "" && len(parent.kids) == 1 && multiline {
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
		separator = newline + d.indent(last.at)
	}
	text := separator + member(colon)
	if trailing {
		return []edit{{end, end, text + ","}}
	}
	if end == last.end {
		return []edit{{end, end, "," + text}}
	}
	return []edit{{last.end, last.end, ","}, {end, end, text}}
}

func (d *Doc) insertFirst(parent *node, member func(colon string) string, newline string, multiline bool) edit {
	inside := d.src[parent.start+1 : parent.end-1]
	// A list stays on its line. An object opens in a file that has lines.
	open := bytes.ContainsRune(inside, '\n') || multiline && parent.kind == Object
	hasComment := len(bytes.TrimSpace(inside)) > 0
	if !open && !hasComment {
		at := parent.start + 1
		return edit{at, at, member(":")}
	}
	at := parent.start + 1 + len(bytes.TrimRight(inside, " \t\r\n"))
	outer := d.indent(parent.start)
	text := newline + outer + d.unit() + member(": ")
	if !bytes.ContainsRune(d.src[at:parent.end-1], '\n') {
		text += newline + outer
	}
	return edit{at, at, text}
}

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

	lineStart := bytes.LastIndexByte(d.src[:kid.at], '\n') + 1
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
	line := d.src[bytes.LastIndexByte(d.src[:i], '\n')+1 : i]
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
