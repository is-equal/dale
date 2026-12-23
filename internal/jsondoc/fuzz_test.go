package jsondoc

import (
	"bytes"
	"slices"
	"strings"
	"testing"
)

// shape writes the data of a tree, without its layout.
func shape(d *Doc, n *node) string {
	if n.kind != Object && n.kind != List {
		return d.value(n).Text + string(n.kind)
	}
	var b strings.Builder
	b.WriteByte(byte(n.kind))
	for _, kid := range n.kids {
		b.WriteString(member(n, kid.name, shape(d, kid)))
	}
	return b.String()
}

func member(parent *node, name, value string) string {
	if parent.kind == Object {
		return "(" + name + "=" + value + ")"
	}
	return "(" + value + ")"
}

func subsequence(small, big []byte) bool {
	for _, c := range big {
		if len(small) > 0 && small[0] == c {
			small = small[1:]
		}
	}
	return len(small) == 0
}

// paths lists the path of every value below n, up to a limit.
func paths(n *node, at []step, found *[]Path) {
	for i, kid := range n.kids {
		if len(*found) >= 30 {
			return
		}
		s := step{kind: index, index: i}
		if n.kind == Object {
			s = step{kind: field, name: kid.name}
		}
		child := append(slices.Clip(at), s)
		*found = append(*found, Path{steps: child})
		paths(kid, child, found)
	}
}

func FuzzChangeTouchesOnlyItsPart(f *testing.F) {
	for _, seed := range []string{
		"{}", "[]", "[ /* c */ ]", "{\n}", "[1]", "[1,2,]", `{"a":{"b":[1,{"c":null}]},"d":"x"}`,
		"{\n  // a\n  \"a\": 1, // b\n  \"b\": [\n    true,\n  ],\n}\n",
		"[1 /* a */ , /* b\n */ 2 // c\r\n, 3]", "\uFEFF{\"a\"//x\n:/*y*/1}", "[\n1, 2]", "{\"a\":[\n],\"b\":{ //z\n}}",
	} {
		f.Add([]byte(seed))
	}
	f.Fuzz(func(t *testing.T, src []byte) {
		if len(src) > 4096 {
			return
		}
		doc, err := ParseFile(src)
		if err != nil {
			return
		}
		found := []Path{{}}
		paths(doc.root, nil, &found)
		for _, p := range found {
			n, err := doc.find(doc.root, nil, p.steps)
			if err != nil {
				t.Fatalf("%q: find %s: %v", src, p, err)
			}
			checkSet(t, src, p, n)
			checkInsert(t, src, p, n)
			checkRemove(t, src, p)
		}
	})
}

func parsed(t *testing.T, src []byte) *Doc {
	doc, err := ParseFile(src)
	if err != nil {
		t.Fatalf("%q: %v", src, err)
	}
	return doc
}

func checkSet(t *testing.T, src []byte, p Path, n *node) {
	if len(p.steps) == 0 {
		return
	}
	doc := parsed(t, src)
	if err := doc.Set(p, NullJSON); err != nil {
		t.Fatalf("%q: set %s: %v", src, p, err)
	}
	want := slices.Concat(src[:n.start], []byte("null"), src[n.end:])
	if !bytes.Equal(doc.src, want) {
		t.Fatalf("%q: set %s gave %q", src, p, doc.src)
	}
}

func checkInsert(t *testing.T, src []byte, p Path, n *node) {
	if n.kind != Object && n.kind != List {
		return
	}
	doc := parsed(t, src)
	before := shape(doc, n)
	var err error
	added := member(n, "", "70")
	if n.kind == List {
		err = doc.Add(p, "7")
	} else {
		name := "new"
		for n.child(step{name: name}) >= 0 {
			name += "w"
		}
		added = member(n, name, "70")
		err = doc.Set(Path{steps: append(slices.Clip(p.steps), step{name: name})}, "7")
	}
	if err != nil {
		t.Fatalf("%q: insert in %s: %v", src, p, err)
	}
	after, err := doc.find(doc.root, nil, p.steps)
	if err != nil || shape(doc, after) != before+added || !subsequence(src, doc.src) {
		t.Fatalf("%q: insert in %s gave %q", src, p, doc.src)
	}
}

func checkRemove(t *testing.T, src []byte, p Path) {
	if len(p.steps) == 0 {
		return
	}
	doc := parsed(t, src)
	parent, last, err := doc.parent(p)
	if err != nil {
		t.Fatalf("%q: parent of %s: %v", src, p, err)
	}
	want := string(parent.kind)
	for i, kid := range parent.kids {
		if i != parent.child(last) {
			want += member(parent, kid.name, shape(doc, kid))
		}
	}
	if err := doc.Remove(p); err != nil {
		t.Fatalf("%q: remove %s: %v", src, p, err)
	}
	after, err := doc.find(doc.root, nil, p.steps[:len(p.steps)-1])
	if err != nil || shape(doc, after) != want || !subsequence(doc.src, src) {
		t.Fatalf("%q: remove %s gave %q", src, p, doc.src)
	}
}

func FuzzPath(f *testing.F) {
	for _, seed := range []string{"a.b[0]", "a['x.y'][].c", `['\'\\']`, "[-1]"} {
		f.Add(seed, "v.[']")
	}
	f.Fuzz(func(t *testing.T, text, value string) {
		p, err := ParsePath(Part{Text: text}, Part{Text: value, Value: true})
		if err != nil || p.String() == "" {
			return
		}
		again, err := ParsePath(Part{Text: p.String()})
		if err != nil || !slices.Equal(again.steps, p.steps) {
			t.Fatalf("%q %q: %q does not read back: %v", text, value, p, err)
		}
	})
}
