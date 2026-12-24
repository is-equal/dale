package jsondoc_test

import (
	"bytes"
	"encoding/json"
	"maps"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/is-equal/dale/internal/language/jsondoc"
)

// decoded reads the document with the standard library, as a second opinion.
func decoded(t *testing.T, doc *jsondoc.Doc) any {
	t.Helper()
	text, err := doc.Get(jsondoc.Path{})
	if err != nil {
		t.Fatal(err)
	}
	decoder := json.NewDecoder(strings.NewReader(text.Text))
	decoder.UseNumber()
	var v any
	if err := decoder.Decode(&v); err != nil {
		t.Fatalf("%q: %v", text.Text, err)
	}
	return v
}

// place is a value and the names and positions that lead to it.
type place struct {
	steps []any
	value any
}

func places(p place) []place {
	found := []place{p}
	switch v := p.value.(type) {
	case map[string]any:
		for _, name := range slices.Sorted(maps.Keys(v)) {
			found = append(found, places(place{append(slices.Clip(p.steps), name), v[name]})...)
		}
	case []any:
		for i, item := range v {
			found = append(found, places(place{append(slices.Clip(p.steps), i), item})...)
		}
	}
	return found
}

// with copies v and puts the result of change at the end of the steps.
func with(v any, steps []any, change func(any) any) any {
	if len(steps) == 0 {
		return change(v)
	}
	if name, ok := steps[0].(string); ok {
		object := maps.Clone(v.(map[string]any))
		object[name] = with(object[name], steps[1:], change)
		return object
	}
	list, at := slices.Clone(v.([]any)), steps[0].(int)
	list[at] = with(list[at], steps[1:], change)
	return list
}

func without(container, last any) any {
	if name, ok := last.(string); ok {
		object := maps.Clone(container.(map[string]any))
		delete(object, name)
		return object
	}
	at := last.(int)
	return slices.Delete(slices.Clone(container.([]any)), at, at+1)
}

func pathTo(t *testing.T, steps []any) jsondoc.Path {
	t.Helper()
	if len(steps) == 0 {
		return jsondoc.Path{}
	}
	parts := []jsondoc.Part{}
	for _, s := range steps {
		if name, ok := s.(string); ok {
			parts = append(parts, jsondoc.Part{Text: "['"}, jsondoc.Part{Text: name, Value: true}, jsondoc.Part{Text: "']"})
			continue
		}
		parts = append(parts, jsondoc.Part{Text: "[" + strconv.Itoa(s.(int)) + "]"})
	}
	p, err := jsondoc.ParsePath(parts...)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func subsequence(small, big []byte) bool {
	for _, c := range big {
		if len(small) > 0 && small[0] == c {
			small = small[1:]
		}
	}
	return len(small) == 0
}

// oneChange says whether after is before with one part replaced by text.
func oneChange(before, after []byte, text string) bool {
	for i := 0; i <= len(after)-len(text); i++ {
		if bytes.HasPrefix(after[i:], []byte(text)) && bytes.HasPrefix(before, after[:i]) &&
			bytes.HasSuffix(before[i:], after[i+len(text):]) {
			return true
		}
	}
	return false
}

func FuzzAChangeTouchesOnlyItsPart(f *testing.F) {
	for _, seed := range []string{
		"{}", "[]", "[ /* c */ ]", "{\n}", "[1]", "[1,2,]", `{"a":{"b":[1,{"c":null}]},"d":"x"}`,
		"{\n  // a\n  \"a\": 1, // b\n  \"b\": [\n    true,\n  ],\n}\n",
		"[1 /* a */ , /* b\n */ 2 // c\r\n, 3]", "\uFEFF{\"a\"//x\n:/*y*/1}", "[\n1, 2]", "{\"a\":[\n],\"b\":{ //z\n}}",
	} {
		f.Add([]byte(seed))
	}
	const added = jsondoc.JSON(`{"k":[1,{}]}`)
	addedValue := func(any) any {
		return map[string]any{"k": []any{json.Number("1"), map[string]any{}}}
	}

	f.Fuzz(func(t *testing.T, src []byte) {
		if len(src) > 1024 {
			return
		}
		doc, err := jsondoc.ParseFile(src)
		if err != nil {
			return
		}
		if whole, err := doc.Get(jsondoc.Path{}); err != nil || whole.Kind != jsondoc.Object && whole.Kind != jsondoc.List {
			return
		}
		root := decoded(t, doc)
		after := func(change func(*jsondoc.Doc) error, want any) []byte {
			t.Helper()
			doc, _ := jsondoc.ParseFile(src)
			if err := change(doc); err != nil {
				t.Fatalf("%q: %v", src, err)
			}
			if !reflect.DeepEqual(decoded(t, doc), want) {
				t.Fatalf("%q became %q, want the data %v", src, doc.Bytes(), want)
			}
			return doc.Bytes()
		}

		for i, p := range places(place{nil, root}) {
			if i == 30 {
				return
			}
			path := pathTo(t, p.steps)
			grown := src
			switch v := p.value.(type) {
			case []any:
				want := with(root, p.steps, func(any) any { return append(slices.Clip(v), addedValue(nil)) })
				grown = after(func(d *jsondoc.Doc) error { return d.Add(path, added) }, want)
			case map[string]any:
				name := strings.Join(slices.Collect(maps.Keys(v)), "") + "new"
				child := append(slices.Clip(p.steps), name)
				grown = after(func(d *jsondoc.Doc) error { return d.Set(pathTo(t, child), added) }, with(root, child, addedValue))
			}
			if !subsequence(src, grown) {
				t.Fatalf("%q lost bytes in %q", src, grown)
			}
			if i == 0 {
				continue
			}

			toNull := with(root, p.steps, func(any) any { return nil })
			if got := after(func(d *jsondoc.Doc) error { return d.Set(path, jsondoc.NullJSON) }, toNull); !oneChange(src, got, "null") {
				t.Fatalf("%q changed in more than one place: %q", src, got)
			}

			parent, last := p.steps[:len(p.steps)-1], p.steps[len(p.steps)-1]
			removed := with(root, parent, func(v any) any { return without(v, last) })
			if got := after(func(d *jsondoc.Doc) error { return d.Remove(path) }, removed); !subsequence(got, src) {
				t.Fatalf("%q got new bytes: %q", src, got)
			}
		}
	})
}

func FuzzAPathReadsBackFromItsText(f *testing.F) {
	for _, seed := range []string{"a.b[0]", "a['x.y'][].c", `['\'\\']`, "[-1]"} {
		f.Add(seed, "v.[']")
	}
	f.Fuzz(func(t *testing.T, text, value string) {
		p, err := jsondoc.ParsePath(jsondoc.Part{Text: text}, jsondoc.Part{Text: value, Value: true})
		if err != nil {
			return
		}
		again, err := jsondoc.ParsePath(jsondoc.Part{Text: p.String()})
		if err != nil || !reflect.DeepEqual(again, p) {
			t.Fatalf("%q %q: %q does not read back: %v", text, value, p, err)
		}
	})
}
