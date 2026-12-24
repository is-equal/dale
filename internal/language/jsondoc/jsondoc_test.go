package jsondoc_test

import (
	"errors"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/is-equal/dale/internal/language/jsondoc"
)

func path(t *testing.T, text string) jsondoc.Path {
	t.Helper()
	if text == "" {
		return jsondoc.Path{}
	}
	p, err := jsondoc.ParsePath(jsondoc.Part{Text: text})
	if err != nil {
		t.Fatalf("path %q: %v", text, err)
	}
	return p
}

func file(t *testing.T, text string) *jsondoc.Doc {
	t.Helper()
	doc, err := jsondoc.ParseFile([]byte(text))
	if err != nil {
		t.Fatalf("parse %q: %v", text, err)
	}
	return doc
}

func failure(t *testing.T, err error) *jsondoc.Error {
	t.Helper()
	var e *jsondoc.Error
	if !errors.As(err, &e) {
		t.Fatalf("want a *jsondoc.Error, got %v", err)
	}
	return e
}

func texts(values []jsondoc.Value) []string {
	out := []string{}
	for _, v := range values {
		out = append(out, v.Text)
	}
	return out
}

const release = `{
  "tagName": "v1.2.0",
  "draft": false,
  "big": 9007199254740993,
  "ratio": 1.0,
  "author": {"login": "ana", "email": null},
  "labels": {"app.kubernetes.io/name": "web", "it's": "x"},
  "assets": [
    {"name": "a", "url": "u1", "size": 50, "state": "uploaded"},
    {"name": "b", "url": "u2", "size": 500, "isDraft": true},
    {"name": "c", "url": "u3"}
  ],
  "empty": []
}`

func TestGetGivesTheTextOfAValue(t *testing.T) {
	doc := file(t, release)
	for _, c := range []struct{ path, want string }{
		{"tagName", "v1.2.0"},
		{"draft", "false"},
		{"big", "9007199254740993"},
		{"ratio", "1.0"},
		{"author", `{"login": "ana", "email": null}`},
		{"assets[0].name", "a"},
		{"assets[-1].name", "c"},
		{"labels['app.kubernetes.io/name']", "web"},
		{`labels['it\'s']`, "x"},
	} {
		got, err := doc.Get(path(t, c.path))
		if err != nil || got.Text != c.want {
			t.Errorf("%s: got %q %v, want %q", c.path, got.Text, err, c.want)
		}
	}
}

func TestAPathWithListGivesEveryItem(t *testing.T) {
	for _, c := range []struct {
		doc, path string
		want      []string
	}{
		{release, "assets[].url", []string{"u1", "u2", "u3"}},
		{release, "empty[]", []string{}},
		{`[{"a":[1,2]},{"a":[3]}]`, "[].a[]", []string{"1", "2", "3"}},
	} {
		got, err := file(t, c.doc).List(path(t, c.path), nil)
		if err != nil || !slices.Equal(texts(got), c.want) {
			t.Errorf("%s: got %v %v, want %v", c.path, texts(got), err, c.want)
		}
	}
}

func TestDefaultCoversOnlyWhatIsMissingOrNull(t *testing.T) {
	for _, c := range []struct {
		path    string
		code    jsondoc.Code
		missing bool
	}{
		{"nothing", jsondoc.NoField, true},
		{"author.nothing", jsondoc.NoField, true},
		{"author.email", jsondoc.Null, true},
		{"author.email.host", jsondoc.Null, true},
		{"assets[5]", jsondoc.NoPosition, true},
		{"tagName.x", jsondoc.WrongKind, false},
		{"assets.name", jsondoc.WrongKind, false},
	} {
		_, err := file(t, release).Get(path(t, c.path))
		if e := failure(t, err); e.Code != c.code || e.Missing() != c.missing {
			t.Errorf("%s: got code %d missing %v", c.path, e.Code, e.Missing())
		}
	}
}

func TestDefaultCoversTheWholeListAndNotOneItem(t *testing.T) {
	for _, c := range []struct {
		path    string
		code    jsondoc.Code
		at      string
		missing bool
	}{
		{"nothing[]", jsondoc.NoField, "", true},
		{"assets[].size", jsondoc.NoField, "assets[2]", false},
		{"tags[]", jsondoc.NullItem, "tags[1]", false},
	} {
		doc := file(t, strings.Replace(release, `"empty": []`, `"tags": ["a", null]`, 1))
		_, err := doc.List(path(t, c.path), nil)
		if e := failure(t, err); e.Code != c.code || e.Path != c.at || e.Missing() != c.missing {
			t.Errorf("%s: got code %d path %q missing %v", c.path, e.Code, e.Path, e.Missing())
		}
	}
}

func TestAMissingFieldSaysWhichNamesExist(t *testing.T) {
	_, err := file(t, `{"é": {"version": 1, "name": 2}}`).Get(path(t, "é.verison"))
	e := failure(t, err)
	if e.Path != "é" || e.Name != "verison" || !slices.Equal(e.Names, []string{"version", "name"}) {
		t.Errorf("got %+v", e)
	}
}

func compareNumber(right int) func(string) (int, error) {
	return func(field string) (int, error) {
		n, err := strconv.Atoi(field)
		return n - right, err
	}
}

func TestWhereKeepsTheItemsThatMatch(t *testing.T) {
	field := func(name string) jsondoc.Path { return path(t, name) }
	nameIs := func(text string) *jsondoc.Where {
		return &jsondoc.Where{Field: field("name"), Op: jsondoc.Is, Text: text}
	}
	big := &jsondoc.Where{Field: field("size"), Op: jsondoc.Greater, Compare: compareNumber(100)}
	for name, c := range map[string]struct {
		where *jsondoc.Where
		want  []string
	}{
		"is":                         {nameIs("b"), []string{"u2"}},
		"is not":                     {&jsondoc.Where{Field: field("name"), Op: jsondoc.IsNot, Text: "b"}, []string{"u1", "u3"}},
		"item without field, is not": {&jsondoc.Where{Field: field("state"), Op: jsondoc.IsNot, Text: "uploaded"}, []string{"u2", "u3"}},
		"item without field, order":  {big, []string{"u2"}},
		"is nil":                     {&jsondoc.Where{Field: field("size"), Op: jsondoc.Is, Nil: true}, []string{"u3"}},
		"is not nil":                 {&jsondoc.Where{Field: field("size"), Op: jsondoc.IsNot, Nil: true}, []string{"u1", "u2"}},
		"yes finds true":             {&jsondoc.Where{Field: field("isDraft"), Op: jsondoc.Is, YesNo: true, Text: "yes"}, []string{"u2"}},
		"a number is equal to text":  {&jsondoc.Where{Field: field("size"), Op: jsondoc.Is, Text: "50"}, []string{"u1"}},
		"and":                        {&jsondoc.Where{All: []*jsondoc.Where{big, nameIs("b")}}, []string{"u2"}},
		"or":                         {&jsondoc.Where{Any: []*jsondoc.Where{nameIs("a"), nameIs("c")}}, []string{"u1", "u3"}},
		"not":                        {&jsondoc.Where{Not: nameIs("a")}, []string{"u2", "u3"}},
		"nothing matches":            {nameIs("z"), []string{}},
	} {
		got, err := file(t, release).List(path(t, "assets[].url"), c.where)
		if err != nil || !slices.Equal(texts(got), c.want) {
			t.Errorf("%s: got %v %v, want %v", name, texts(got), err, c.want)
		}
	}
}

func TestWhereStopsOnAFieldThatCannotBeRead(t *testing.T) {
	doc := file(t, `[{"size": "big"}]`)
	_, err := doc.List(path(t, "[]"), &jsondoc.Where{Field: path(t, "size"), Op: jsondoc.Less, Compare: compareNumber(1)})
	e := failure(t, err)
	if e.Code != jsondoc.CannotRead || e.Path != "[0].size" || e.Value != "big" || e.Missing() {
		t.Errorf("got %+v", e)
	}
	if strings.Contains(e.Error(), "big") {
		t.Errorf("the message shows a value: %s", e)
	}
}

func TestKeysComeInTheOrderOfTheText(t *testing.T) {
	doc := file(t, `{"dependencies": {"z": 1, "@astrojs/mdx": 2, "a": 3}, "files": []}`)
	got, err := doc.Keys(path(t, "dependencies"))
	if err != nil || !slices.Equal(got, []string{"z", "@astrojs/mdx", "a"}) {
		t.Errorf("got %v %v", got, err)
	}
	_, err = doc.Keys(path(t, "files"))
	if e := failure(t, err); e.Code != jsondoc.WrongKind || e.Got != jsondoc.List {
		t.Errorf("got %+v", e)
	}
}

func TestAValueInAPathIsAlwaysOneName(t *testing.T) {
	lit := func(s string) jsondoc.Part { return jsondoc.Part{Text: s} }
	val := func(s string) jsondoc.Part { return jsondoc.Part{Text: s, Value: true} }
	doc := file(t, `{"services": {"a.b[0]'": {"port": 1}, "x-web": {"port": 2}}, "list": [7, 8]}`)
	for _, c := range []struct {
		parts []jsondoc.Part
		want  string
	}{
		{[]jsondoc.Part{lit("services."), val("a.b[0]'"), lit(".port")}, "1"},
		{[]jsondoc.Part{lit("services['"), val("a.b[0]'"), lit("'].port")}, "1"},
		{[]jsondoc.Part{lit("services."), val("x"), lit("-web.port")}, "2"},
		{[]jsondoc.Part{lit("list["), val("1"), lit("]")}, "8"},
	} {
		p, err := jsondoc.ParsePath(c.parts...)
		if err != nil {
			t.Fatal(err)
		}
		if got, err := doc.Get(p); err != nil || got.Text != c.want {
			t.Errorf("%v: got %q %v", p, got.Text, err)
		}
	}
	if _, err := jsondoc.ParsePath(lit("list["), val("]"), lit("]")); err == nil {
		t.Error("a value closed a bracket")
	}
}

func TestABadPathIsRefused(t *testing.T) {
	for _, text := range []string{"", ".a", "a.", "a..b", "a[", "a[x]", "a[01]", "a[-0]", "a[*]", "a['b]", "a['b'", "a]", "a[0]b"} {
		if _, err := jsondoc.ParsePath(jsondoc.Part{Text: text}); err == nil {
			t.Errorf("%q was accepted", text)
		}
	}
	_, err := jsondoc.ParsePath(jsondoc.Part{Text: ".tagName"})
	if e := failure(t, err); e.Suggest != "tagName" {
		t.Errorf("suggestion %q", e.Suggest)
	}
}

func TestCommentsAndTrailingCommasAreOnlyForAFile(t *testing.T) {
	for _, text := range []string{"{\"a\": 1,}", "[1, /* two */ 2]", "// head\n{}", "\uFEFF{}"} {
		file(t, text)
		if _, err := jsondoc.ParseValue([]byte(text)); err == nil {
			t.Errorf("a value accepted %q", text)
		}
	}
}

func TestTextThatIsNotJSONSaysWhere(t *testing.T) {
	for _, c := range []struct {
		text         string
		line, column int
		reason       string
	}{
		{"", 1, 1, "the text is empty"},
		{"<html>", 1, 1, "it starts with <"},
		{"{\"a\": 1,\n \"b\": }", 2, 7, "a value is missing before }"},
		{"{\"a\": 1", 1, 8, "the text ends too soon"},
		{"[,]", 1, 2, "a value is missing before ,"},
		{"[1,,]", 1, 4, "a value is missing before ,"},
		{"\uFEFF{\"a\": }", 1, 7, "a value is missing before }"},
		{"\n <html>", 2, 2, "it starts with <"},
		{"/* open", 1, 1, "a comment has no end"},
		{"{} // c\n{}", 2, 1, "there is more text after the value"},
		{"{\"é日\": x}", 1, 8, ""},
		{"{\"a\":\"l1\nl2\"}", 1, 9, ""},
		{"{\"a\": 1]", 1, 8, ""},
	} {
		_, err := jsondoc.ParseFile([]byte(c.text))
		e := failure(t, err)
		rightReason := e.Reason == c.reason || c.reason == "" && !strings.HasPrefix(e.Reason, "a value is missing")
		if e.Code != jsondoc.NotJSON || e.Line != c.line || e.Column != c.column || !rightReason {
			t.Errorf("%q: got %d:%d %q", c.text, e.Line, e.Column, e.Reason)
		}
	}
	for _, text := range []string{"{\"a\":\"\xff\"}", strings.Repeat("[", 100_000)} {
		if _, err := jsondoc.ParseFile([]byte(text)); err == nil {
			t.Errorf("%.20q was accepted", text)
		}
	}
}

func TestARepeatedNameIsRefused(t *testing.T) {
	_, err := jsondoc.ParseFile([]byte("{\"a\": 1,\n \"a\": 2}"))
	if e := failure(t, err); e.Code != jsondoc.DuplicateKey || e.Name != "a" || e.Line != 2 {
		t.Errorf("got %+v", e)
	}
}

func change(t *testing.T, doc *jsondoc.Doc, action, at string, value jsondoc.JSON) error {
	t.Helper()
	switch action {
	case "set":
		return doc.Set(path(t, at), value)
	case "add":
		return doc.Add(path(t, at), value)
	}
	return doc.Remove(path(t, at))
}

func TestAChangeKeepsTheRestOfTheFile(t *testing.T) {
	for _, c := range []struct {
		name, before, action, path string
		value                      jsondoc.JSON
		after                      string
	}{
		{"set one value", "{\r\n\t\"v\" :  \"1\", // v\r\n\t\"n\": 1.0\r\n}\r\n", "set", "v", `"2"`,
			"{\r\n\t\"v\" :  \"2\", // v\r\n\t\"n\": 1.0\r\n}\r\n"},
		{"set the same text", `{"a": "\u00e9"}`, "set", "a", `"é"`, `{"a": "\u00e9"}`},
		{"set null to any kind", `{"a": null}`, "set", "a", `[1]`, `{"a": [1]}`},
		{"set any kind to null", `{"a": {}}`, "set", "a", `null`, `{"a": null}`},
		{"new name", "{\n  \"a\": 1\n}\n", "set", "b", `2`, "{\n  \"a\": 1,\n  \"b\": 2\n}\n"},
		{"new name, one line", `{"a":1}`, "set", "b", `2`, `{"a":1,"b":2}`},
		{"new name after comments", "{\n  \"a\": 1 // one\n  // end\n}", "set", "b", `2`,
			"{\n  \"a\": 1, // one\n  \"b\": 2\n  // end\n}"},
		{"new name with trailing comma", "{\n  \"a\": 1, /* one */\n}", "set", "b", `2`,
			"{\n  \"a\": 1, /* one */\n  \"b\": 2,\n}"},
		{"new name in empty object", "{\n  \"a\": {}\n}", "set", "a.b", `1`, "{\n  \"a\": {\n    \"b\": 1\n  }\n}"},
		{"new name after a comment in the last one", "{\n  \"a\" /* c */ : 1\n}", "set", "b", `2`, "{\n  \"a\" /* c */ : 1,\n  \"b\": 2\n}"},
		{"new object", "{\r\n\t\"a\": 1\r\n}", "set", "b", `{"p":[1],"q":{}}`,
			"{\r\n\t\"a\": 1,\r\n\t\"b\": {\r\n\t\t\"p\": [\r\n\t\t\t1\r\n\t\t],\r\n\t\t\"q\": {}\r\n\t}\r\n}"},
		{"new object after a list on one line", "{\n  \"a\": [1]\n}", "set", "b", `{"p":1}`, "{\n  \"a\": [1],\n  \"b\": {\n    \"p\": 1\n  }\n}"},
		{"another object", "{\n  \"a\": {\n    \"p\": 1\n  }\n}", "set", "a", `{"p":2}`, "{\n  \"a\": {\n    \"p\": 2\n  }\n}"},
		{"another list on one line", "{\n  \"a\": [1]\n}", "set", "a", `[1,2]`, "{\n  \"a\": [1,2]\n}"},
		{"object beside one on one line", "[\n  {\"a\": 1}\n]", "add", "", `{"a":2}`, "[\n  {\"a\": 1},\n  {\"a\":2}\n]"},
		{"object in an empty list", "{\n  \"f\": []\n}", "add", "f", `{"a":1}`, "{\n  \"f\": [\n    {\n      \"a\": 1\n    }\n  ]\n}"},
		{"add to a list", `{"f": ["a"]}`, "add", "f", `"b"`, `{"f": ["a","b"]}`},
		{"add to a pretty list", "{\n\t\"f\": [\n\t\t\"a\"\n\t]\n}", "add", "f", `"b"`,
			"{\n\t\"f\": [\n\t\t\"a\",\n\t\t\"b\"\n\t]\n}"},
		{"add to an inline list", "{\n  \"f\": [\"a\"]\n}", "add", "f", `"b"`, "{\n  \"f\": [\"a\", \"b\"]\n}"},
		{"add to an empty list", "{\n  \"f\": []\n}", "add", "f", `"b"`, "{\n  \"f\": [\"b\"]\n}"},
		{"add after a line comment", "[1, 2 // two\n]", "add", "", `3`, "[1, 2, // two\n3\n]"},
		{"remove the first line", "{\n  \"a\": 1, // a\n  \"b\": 2\n}", "remove", "a", "", "{\n  \"b\": 2\n}"},
		{"remove the last line", "{\n  \"a\": 1, // a\n  \"b\": 2\n}", "remove", "b", "", "{\n  \"a\": 1 // a\n}"},
		{"remove keeps the comment above", "{\n  // b\n  \"b\": 2,\n  \"c\": 3,\n}", "remove", "b", "", "{\n  // b\n  \"c\": 3,\n}"},
		{"remove in one line", `[1, 2, 3]`, "remove", "[1]", "", `[1, 3]`},
		{"remove the last in one line", `[1, 2, 3]`, "remove", "[-1]", "", `[1, 2]`},
		{"remove the only one", "{\n  \"a\": 1\n}", "remove", "a", "", `{}`},
		{"remove what is missing", `{"a": null}`, "remove", "a.b.c", "", `{"a": null}`},
	} {
		doc := file(t, c.before)
		if err := change(t, doc, c.action, c.path, c.value); err != nil {
			t.Errorf("%s: %v", c.name, err)
			continue
		}
		if got := string(doc.Bytes()); got != c.after {
			t.Errorf("%s:\n got %q\nwant %q", c.name, got, c.after)
		}
	}
}

func TestARefusedChangeLeavesTheTextAsItWas(t *testing.T) {
	const text = `{"replicas": 3, "a": [1], "s": "x", "none": null}`
	for _, c := range []struct {
		action, path string
		value        jsondoc.JSON
		code         jsondoc.Code
	}{
		{"set", "replicas", `"3"`, jsondoc.ChangeKind},
		{"set", "a", `{}`, jsondoc.ChangeKind},
		{"set", "server.port", `1`, jsondoc.NoField},
		{"set", "a[1]", `1`, jsondoc.NoPosition},
		{"set", "s.x", `1`, jsondoc.WrongKind},
		{"set", "a[]", `1`, jsondoc.BadPath},
		{"add", "s", `1`, jsondoc.WrongKind},
		{"add", "tags", `1`, jsondoc.NoField},
		{"add", "none", `1`, jsondoc.Null},
		{"remove", "s.x", ``, jsondoc.WrongKind},
		{"remove", "a[]", ``, jsondoc.BadPath},
	} {
		doc := file(t, text)
		e := failure(t, change(t, doc, c.action, c.path, c.value))
		if e.Code != c.code || string(doc.Bytes()) != text {
			t.Errorf("%s %s: got code %d and %s", c.action, c.path, e.Code, doc.Bytes())
		}
	}
}

func TestANewDocumentIsOneLine(t *testing.T) {
	must := func(v jsondoc.JSON, err error) jsondoc.JSON {
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
	got := must(jsondoc.NewObject(
		jsondoc.Field{Name: "title", Value: must(jsondoc.FromText("say \"hi\"\n"))},
		jsondoc.Field{Name: "port", Value: must(jsondoc.FromNumber("0080"))},
		jsondoc.Field{Name: "big", Value: must(jsondoc.FromNumber("9223372036854775807"))},
		jsondoc.Field{Name: "draft", Value: jsondoc.FromBool(true)},
		jsondoc.Field{Name: "base", Value: jsondoc.NullJSON},
		jsondoc.Field{Name: "config", Value: must(jsondoc.FromJSON([]byte("{\n \"r\": 1.50, \"e\": \"\\u00e9\"\n}")))},
		jsondoc.Field{Name: "labels", Value: jsondoc.NewList(must(jsondoc.FromText("fix")))},
	))
	const want = `{"title":"say \"hi\"\n","port":80,"big":9223372036854775807,"draft":true,"base":null,"config":{"r":1.50,"e":"\u00e9"},"labels":["fix"]}`
	if string(got) != want {
		t.Errorf("got %s", got)
	}
	if _, err := jsondoc.FromText("\xff"); err == nil {
		t.Error("text that is not UTF-8 was accepted")
	}
	if _, err := jsondoc.NewObject(jsondoc.Field{Name: "a", Value: "1"}, jsondoc.Field{Name: "a", Value: "2"}); err == nil {
		t.Error("a repeated name was accepted")
	}
}

// A cost that grows with the square of the items makes this test run for minutes.
func TestALongAnswerOnOneLineIsFiltered(t *testing.T) {
	doc := file(t, "["+strings.Repeat(`{"name":"a"},`, 200_000)+`{"name":"b","state":"x"}]`)
	where := &jsondoc.Where{Field: path(t, "state"), Op: jsondoc.Is, Text: "x"}
	got, err := doc.List(path(t, "[].name"), where)
	if err != nil || !slices.Equal(texts(got), []string{"b"}) {
		t.Fatalf("got %d values, %v", len(got), err)
	}
}
