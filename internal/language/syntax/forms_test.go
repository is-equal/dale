package syntax

import (
	"fmt"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/is-equal/dale/internal/diagnostic"
)

// shape writes a tree without the places, the comments, the text of the file and the error that an option can have, so that two forms of the same file have
// the same shape.
func shape(v reflect.Value) string {
	switch v.Kind() {
	case reflect.Interface, reflect.Pointer:
		if v.IsNil() {
			return "nil"
		}
		return shape(v.Elem())
	case reflect.Slice:
		var all strings.Builder
		for i := range v.Len() {
			all.WriteString(shape(v.Index(i)) + ", ")
		}
		return "[" + all.String() + "]"
	case reflect.Struct:
		var all strings.Builder
		for i := range v.NumField() {
			name := v.Type().Field(i).Name
			if !v.Type().Field(i).IsExported() { // what the parser keeps for later, and no part of the tree
				continue
			}
			_, isPlace := v.Field(i).Interface().(diagnostic.Place)
			if !isPlace && !slices.Contains([]string{"Node", "End", "Comments", "Source", "Path", "Wrong"}, name) {
				all.WriteString(name + ":" + shape(v.Field(i)) + " ")
			}
		}
		return v.Type().Name() + "{" + all.String() + "}"
	}
	return fmt.Sprintf("%#v", v.Interface())
}

// expectSameTree wants no error in either form, except for a word of a later version.
func expectSameTree(t *testing.T, form, lines string) {
	t.Helper()
	shapes := [2]string{}
	for i, source := range []string{form, lines} {
		file, found := Parse("tasks.dale", source)
		if left := withoutLaterForms(found, diagnostic.NotExpected); len(left) > 0 {
			t.Errorf("%s\n%s", source, texts(left, source))
			return
		}
		shapes[i] = shape(reflect.ValueOf(*file))
	}
	if shapes[0] != shapes[1] {
		t.Errorf("%s\ngot  %s\nwant %s", form, shapes[0], shapes[1])
	}
}

// inLines are pairs: a step with its blocks on one line, and the same step with each one on its own lines.
var inLines = [][2]string{
	{`if x { print "yes" }`, "if x {\nprint \"yes\"\n}"},
	{`if x {print "yes"}`, "if x {\nprint \"yes\"\n}"},
	{`if x { print "}" } # }`, "if x {\nprint \"}\"\n}"},
	{"if x {\tprint y\t}\t", "if x {\nprint y\n}"},
	{`if x { run true }`, "if x {\nrun true\n}"},
	{`if x { run awk "{print}" "}" a:b }`, "if x {\nrun awk \"{print}\" \"}\" a:b\n}"},
	{`if x { run echo ${y} ${z...} }`, "if x {\nrun echo ${y} ${z...}\n}"},
	{"if x { run echo a \\\n    b \\\n  }", "if x {\nrun echo a b\n}"},
	{"if x { \\\n    run echo a }", "if x {\nrun echo a\n}"},
	{"if x { print \"\"\"\n    a }\n    \"\"\" }", "if x {\nprint \"\"\"\n    a }\n    \"\"\"\n}"},
	{`if x { y = z }`, "if x {\ny = z\n}"},
	{`if x { y = run a b }`, "if x {\ny = run a b\n}"},
	{`if x { y = "a" if z else "b" }`, "if x {\ny = \"a\" if z else \"b\"\n}"},
	{`if x { y = ["a", "b"] }`, "if x {\ny = [\"a\", \"b\"]\n}"},
	{`if x { y = text z extract /{(a)}/ }`, "if x {\ny = text z extract /{(a)}/\n}"},
	{`if x { env Y = "a" }`, "if x {\nenv Y = \"a\"\n}"},
	{`if x { return }`, "if x {\nreturn\n}"},
	{`if x { skip }`, "if x {\nskip\n}"},
	{`if x { fail "no" } else { print "b" }`, "if x {\nfail \"no\"\n} else {\nprint \"b\"\n}"},
	{`if x { run a } else if y { run b } else { run c }`, "if x {\nrun a\n} else if y {\nrun b\n} else {\nrun c\n}"},
	{"if x { run a } else {\nrun b\nrun c\n}", "if x {\nrun a\n} else {\nrun b\nrun c\n}"},
	{"if x {\nrun a\nrun b\n} else { run c }", "if x {\nrun a\nrun b\n} else {\nrun c\n}"},
	{`if x { if y { run a } else { run b } }`, "if x {\nif y {\nrun a\n} else {\nrun b\n}\n}"},
	{`for x in y { run echo ${x} }`, "for x in y {\nrun echo ${x}\n}"},
	{`for x in ["a"] { in x { run ls } }`, "for x in [\"a\"] {\nin x {\nrun ls\n}\n}"},
	{`in "web" { run ls }`, "in \"web\" {\nrun ls\n}"},
	{`run a { timeout 5m }`, "run a {\ntimeout 5m\n}"},
	{`run a b { stdin "c" }`, "run a b {\nstdin \"c\"\n}"},
	{`run a { on error { fail "no" } }`, "run a {\non error {\nfail \"no\"\n}\n}"},
	{"run a {\ntimeout 5m\non error { print @output }\n}", "run a {\ntimeout 5m\non error {\nprint @output\n}\n}"},
	{`x = run a b { timeout 5m }`, "x = run a b {\ntimeout 5m\n}"},
	{`x = run a { on error { x = "c" } }`, "x = run a {\non error {\nx = \"c\"\n}\n}"},
	{`check curl a { timeout 1m }`, "check curl a {\ntimeout 1m\n}"},
	{`on exit { run a }`, "on exit {\nrun a\n}"},
	{`needs parallel { a b=c }`, "needs parallel {\na b=c\n}"},
	{`spawn { in "web" run a { name "b" } }`, "spawn {\nin \"web\" run a {\nname \"b\"\n}\n}"},
	{`x = json { a { b = 1 } }`, "x = json {\na {\nb = 1\n}\n}"},
	{`x = json { }`, "x = json {\n}"},
}

func TestABlockOnOneLineHasTheTreeOfItsLines(t *testing.T) {
	for _, pair := range inLines {
		source, lines := "task t {\n  "+pair[0]+"\n  run last\n}\n", "task t {\n"+pair[1]+"\nrun last\n}\n"
		expectSameTree(t, source, lines)
		expectSameTree(t, strings.ReplaceAll(source, "\n", "\r\n"), strings.ReplaceAll(lines, "\n", "\r\n"))
		if strings.Contains(pair[0], "\n") || strings.HasPrefix(pair[0], "needs") {
			continue
		}
		code, _, _ := strings.Cut(pair[0], " #")
		expectSameTree(t, "task t { "+code+" }\ntask u { run b }\n", "task t {\n"+pair[1]+"\n}\ntask u {\nrun b\n}\n")
		expectSameTree(t, "function f { "+code+" } # c", "function f {\n"+pair[1]+"\n}")
	}
}

func TestAnElseInALineBelowTheBraceBelongsToTheIf(t *testing.T) {
	const want = "task t {\nif a {\nrun b\n} else if c {\nrun d\n} else {\nrun e\n}\nrun f\n}\n"
	for _, between := range []string{"\n", " # g\n", "\n\n  \n", "\n  # g\n\n  # h }\n\t", "\r\n\r\n", " \\\n"} {
		source := "task t {\n  if a {\n    run b\n  }" + between + "else if c {\n    run d\n  }" + between + "else {\n    run e\n  }\n  run f\n}\n"
		expectSameTree(t, source, want)
		expectSameTree(t, "task t {\n  if a { run b }"+between+"else if c { run d }"+between+"else { run e }\n  run f\n}\n", want)
	}
	file, _ := Parse("tasks.dale", "task t {\n  if a {\n    run b\n  } # one\n  # two\n  else { # three\n    run c\n  }\n}\n")
	if len(file.Comments) != 3 {
		t.Errorf("got %+v, want 3 comments", file.Comments)
	}
	// The else of an outer if stays with it.
	expectSameTree(t, "task t {\n  if a {\n    if b { run c }\n  }\n  else { run d }\n}\n", "task t {\nif a {\nif b {\nrun c\n}\n} else {\nrun d\n}\n}\n")
}

func TestAListOverSeveralLinesAndACommaAfterItsLastItemChangeNothing(t *testing.T) {
	for form, line := range map[string]string{
		"[\n    \"a\",\n    \"b\",\n  ]":                   `["a", "b"]`,
		"[\"a\", \"b\",]":                                  `["a", "b"]`,
		"[\"a\", # c ]\n    # \"d\",\n\n\t\"b\"\n  # e\n]": `["a", "b"]`,
		"[\n    \"a\"\n    ,\"b\" ]":                       `["a", "b"]`,
		"[\"a\", \\\n    \"b\", \\\n  ]":                   `["a", "b"]`,
		"[\n]":                                             `[]`,
		"[\n    \"\"\"\n    a ]\n    \"\"\",\n    c,\n    yes,\n  ]": "[\"\"\"\n    a ]\n    \"\"\", c, yes]",
	} {
		for _, step := range []string{"x = LIST", "for x in LIST {\n    run ls\n  }", "print LIST", "x: list of text = LIST", "if y is LIST { run ls }", "if y { x = LIST }"} {
			for _, header := range []string{"", "  param z: list of text = LIST\n"} {
				file := "top = LIST\ntask t {\n" + header + "  " + step + "\n  run last\n}\n"
				source, want := strings.ReplaceAll(file, "LIST", form), strings.ReplaceAll(file, "LIST", line)
				expectSameTree(t, source, want)
				expectSameTree(t, strings.ReplaceAll(source, "\n", "\r\n"), strings.ReplaceAll(want, "\n", "\r\n"))
			}
		}
	}
	file, _ := Parse("tasks.dale", "x = [ # a\n  # b\n  c, # d\n] # e\n")
	if len(file.Comments) != 4 {
		t.Errorf("got %+v, want 4 comments", file.Comments)
	}
}

func TestHelpGoesInAnyPlaceBeforeTheFirstStep(t *testing.T) {
	lines := []string{"help \"a\"", "param b: text", "env C: text", "needs d"}
	for i := range lines {
		for j := range lines {
			moved := slices.Clone(lines)
			moved[i], moved[j] = moved[j], moved[i]
			task := onlyTask(t, "task t {\n  "+strings.Join(moved, "\n  # c\n\n  ")+"\n  run e ${b}\n}\n")
			if task.Help == nil || len(task.Params) != 1 || len(task.Env) != 1 || len(task.Body.Steps) != 2 {
				t.Errorf("%q gives %+v", moved, task)
			}
		}
	}
}

func TestAQuestionInParenthesesOverSeveralLinesChangesNothing(t *testing.T) {
	for form, line := range map[string]string{
		"(\n    a\n    and b\n  )":                  "(a and b)",
		"(a and\n    b)":                            "(a and b)",
		"(a # c )\n\n    # d\n    or b is \"e\")":   "(a or b is \"e\")",
		"(a and (\n    b or\n    not c\n  ) and d)": "(a and (b or not c) and d)",
		"not (a\n    or b)":                         "not (a or b)",
		"(file \"a\" exists\n    and text b contains \"c\"\n    and env CI exists\n    and program git exists)": "(file \"a\" exists and text b contains \"c\" and env CI exists and program git exists)",
		"(a and \\\n    b\n  )":          "(a and b)",
		"(\n    a\n  ) or (\n    b\n  )": "(a) or (b)",
	} {
		for _, step := range []string{"if ASK {\n    run ls\n  }", "if ASK { run ls }", "x = \"1\" if ASK else \"2\"", "if ASK { run ls } else if ASK { run cat }", "if y { if ASK { run ls } }"} {
			file := "task t {\n  " + step + "\n  run last\n}\n"
			source, want := strings.ReplaceAll(file, "ASK", form), strings.ReplaceAll(file, "ASK", line)
			expectSameTree(t, source, want)
			expectSameTree(t, strings.ReplaceAll(source, "\n", "\r\n"), strings.ReplaceAll(want, "\n", "\r\n"))
		}
	}
}

// The words of a command keep their meaning. Only a } that is a word of its own ends the step, and only in a block that
// opened on the same line.
func TestABraceInACommandClosesOnlyABlockOfItsLine(t *testing.T) {
	for _, step := range []string{"run echo }", "run echo } }", "run echo } b", "if x {\n    run echo }\n  }", "run a {\n    run echo } b\n  }"} {
		source := "task t {\n  " + step + "\n}\n"
		if _, found := Parse("tasks.dale", source); len(found) == 0 || found[0].ID != diagnostic.ShellSign || found[0].Suggestion != `"}"` {
			t.Errorf("%s\n%s", source, texts(found, source))
		}
	}
}

var shortBlock = regexp.MustCompile(`\{\r?\n[ \t]+([^\n#]*[^\n#{\\\r])\r?\n[ \t]*\}`)

func TestEachExampleHasTheSameTreeWithItsShortBlocksOnOneLine(t *testing.T) {
	collapsed := 0
	for path, source := range examples(t) {
		short := source
		for before := ""; before != short; {
			before = short
			short = shortBlock.ReplaceAllStringFunc(short, func(block string) string {
				if strings.Contains(block, `"""`) {
					return block
				}
				collapsed++
				return shortBlock.ReplaceAllString(block, "{ $1 }")
			})
		}
		if _, found := Parse(path, source); len(withoutLaterForms(found, diagnostic.NotExpected)) == 0 {
			expectSameTree(t, short, source)
		}
	}
	if collapsed < 100 {
		t.Errorf("only %d blocks went to one line", collapsed)
	}
}
