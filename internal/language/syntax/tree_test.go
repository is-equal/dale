package syntax

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/is-equal/dale/internal/diagnostic"
)

func TestAPieceWithTwoReadingsHasOne(t *testing.T) {
	tests := map[string]string{
		`name: text = "a"`:                           `name = "a"`,
		`x = file`:                                   `x = file`,
		`x = file "a" read`:                          `x = <file read "a">`,
		`x = file exists read`:                       `x = <file read exists>`,
		`x = text to lower`:                          `x = <text lower to>`,
		`x = json file path get "a"`:                 `x = <json get from file path at "a">`,
		`x = folder temporary`:                       `x = temporary`,
		`x = folder temporary exists`:                `x = <folder exists temporary>`,
		`if env is a or b {`:                         `if ((env is a) or b)`,
		`if not (env is prod) {`:                     `if not (env is prod)`,
		`x = version t latest default y`:             `x = <version latest t default y>`,
		`x = version default latest default default`: `x = <version latest default default default>`,
		`x = "a" if json d get "b" else "c"`:         `x = ("a" if <json get d at "b"> else "c")`,
		`x = "a" if b else "c"`:                      `x = ("a" if b else "c")`,
		`x = "a" if file "b" exists else c`:          `x = ("a" if <file exists "b"> else c)`,
		`run a {`:                                    `run a then 1`,
		`run a "{"`:                                  `run a "{"`,
		`run a # b`:                                  `run a`,
		`run a#b`:                                    `run a#b`,
		`run /usr/bin/a`:                             `run /usr/bin/a`,
		`run a \` + "\n    b":                        `run a b`,
		`y = a / b`:                                  `y = (a / b)`,
		`y = text x find /a "b" # c/g # d`:           `y = <text find x /a "b" # c/g>`,
		`for x in a to b {`:                          `for x in (a to b)`,
		`for x in to {`:                              `for x in to`,
		`x = port-1`:                                 `x = port-1`,
		`x = v1`:                                     `x = v1`,
		`x = v1.0`:                                   `x = version v1.0`,
		`in web run x`:                               `in web run x`,
		`in "web" {`:                                 `in "web" 1`,
		`x = in "web" run y`:                         `x = in "web" run y`,
		"run a {\n stdin file \"x\"\n }":             `run a stdin file "x" then 0`,
		`print list apps join ", "`:                  `print <list join apps ", ">`,
		`env PATH contains "a"`:                      `<env PATH contains "a">`,
	}
	for source, want := range tests {
		t.Run(source, func(t *testing.T) {
			task := onlyTask(t, "task t {\n  "+closedBlock(source)+"\n}\n")
			if got := show(task.Body.Steps[0]); got != want {
				t.Errorf("got  %s\nwant %s", got, want)
			}
		})
	}
}

func TestATypeFollowedByOrIsAnOption(t *testing.T) {
	for source, want := range map[string]Type{
		"text or html": {Kind: ChoiceType}, "yes or no": {Kind: YesNoType}, "list or tree": {Kind: ChoiceType},
		`"text" or "html"`: {Kind: ChoiceType}, `"18" or t3.micro or "3.10"`: {Kind: ChoiceType}, `a or "yes"`: {Kind: ChoiceType}, `"yes" or "no"`: {Kind: YesNoType}, `"list" or tree`: {Kind: ChoiceType},
		"list of text": {Kind: TextType, List: true}, "secret": {Kind: SecretType}, "production": {Kind: UnknownType},
	} {
		task := onlyTask(t, "task t {\n  param x: "+source+"\n  print x\n}")
		if got := task.Params[0].Type; got.Kind != want.Kind || got.List != want.List {
			t.Errorf("%s: got kind %d, list %v", source, got.Kind, got.List)
		}
	}
}

func TestAWordOfDaleIsAnOptionWhereAChoiceHasIt(t *testing.T) {
	for source, want := range map[string]string{
		"if x is run {":                   "if (x is run)",
		"if x is in and x is not or {":    "if ((x is in) and (x is not or))",
		"y = run":                         "y = run",
		"y = run b":                       "y = run b",
		"y = in \"web\" run b":            "y = in \"web\" run b",
		"y = now":                         "y = now",
		"y = run if x is else else true":  "y = (run if (x is else) else true)",
		"y = in if x is false else \"b\"": "y = (in if (x is false) else \"b\")",
	} {
		task := onlyTask(t, "task t {\n  param x: run or in or or or now or else or true or false = run\n  "+closedBlock(source)+"\n}\n")
		if got := show(task.Body.Steps[0]); got != want {
			t.Errorf("%s\ngot  %s\nwant %s", source, got, want)
		}
	}
	for _, step := range []string{"if x is run {", "y = run", "y = now", "y = true"} {
		source := "task a {\n  param x: run or now or true\n  print x\n}\ntask t {\n  param x: text\n  " + closedBlock(step) + "\n}\n"
		if _, found := Parse("tasks.dale", source); len(found) != 1 || found[0].Place.Line != 7 {
			t.Errorf("%s of a task without the choice gives %s", step, texts(found, source))
		}
	}
}

func TestNeedsParallelIsAlwaysTheBlock(t *testing.T) {
	needs := NeedsOf(onlyTask(t, "task t {\n  needs parallel {\n    a\n    b env=prod\n  }\n  needs c\n}").Body.Steps)
	if len(needs) != 2 || !needs[0].Parallel || len(needs[0].Calls) != 2 || needs[1].Parallel {
		t.Fatalf("got %+v", needs)
	}
	if argument := needs[0].Calls[1].Args[0]; argument.Name.Name != "env" || argument.Value.Raw != "prod" {
		t.Errorf("got %+v", argument)
	}
}

func TestTheValueOfAText(t *testing.T) {
	for source, want := range map[string]string{
		`"a\n\t\"\\\$b"`:  "a\n\t\"\\$b",
		`"^a$"`:           "^a$",
		`"${a} and ${b}"`: "{a} and {b}",
		`"""say "hi""""`:  `say "hi"`,
		"\"\"\"\n    one\n      two\n\n    three\n    \"\"\"": "one\n  two\n\nthree",
		"\"\"\"\r\n    one\r\n    two\r\n  \"\"\"":            "  one\n  two",
		"\"\"\"one\n    two\"\"\"":                            "one\ntwo",
		"\"\"\"\n\t\tone\n\t\t\ttwo\n\n\t  three\n\t\"\"\"":   "\tone\n\t\ttwo\n\n  three",
		"\"\"\"\n    all:\n    \tgo build\n    \"\"\"":        "all:\n\tgo build",
		"\"\"\"\n\tone\n    two\n  \"\"\"":                    "\tone\n    two",
	} {
		value := onlyTask(t, "task t {\n  x = "+source+"\n}").Body.Steps[0].(*Assign).Value.(*Text)
		if got := joined(value.Parts); got != want {
			t.Errorf("%s: got %q, want %q", source, got, want)
		}
	}
}

func TestTabsGiveTheSameTreeAsSpaces(t *testing.T) {
	source := "task t {\n  help \"a\"\n  param b: c or d = c\n  if b is c {\n    run e  f \\\n      \"g h\" { # i\n      timeout 1m\n    }\n  } else {\n    x = \"\"\"\n    one\n      two\n    \"\"\"\n    print x\n  }\n}\n"
	tree := func(source string) string {
		var all strings.Builder
		for _, step := range onlyTask(t, source).Body.Steps[0].(*If).Branches[0].Body.Steps {
			all.WriteString(show(step) + "\n")
		}
		long := onlyTask(t, source).Body.Steps[0].(*If).Else.Steps[0].(*Assign).Value.(*Text)
		return all.String() + joined(long.Parts)
	}
	want := tree(source)
	if want != "run e f \"g h\" then 0\none\n  two" {
		t.Fatal(want)
	}
	if got := tree(strings.ReplaceAll(source, "  ", "\t")); got != strings.ReplaceAll(want, "  ", "\t") {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestTheSettingsOfABlockGoInAnyOrder(t *testing.T) {
	settings := []string{"stdin \"b\"", "interval 2s", "timeout 1m", "on error {\n      run c\n    }"}
	for i := range settings {
		slices.Reverse(settings[i:])
		lines := strings.Join(settings, "\n    ")
		check := onlyTask(t, "task t {\n  check a {\n    "+lines+"\n  }\n}\n").Body.Steps[0].(*Check)
		if check.Stdin == nil || check.Interval.Raw != "2s" || check.Timeout.Raw != "1m" || len(check.OnError.Steps) != 1 {
			t.Errorf("%s\ngot %+v", lines, check)
		}
		run := onlyTask(t, "task t {\n  run a {\n    "+strings.Replace(lines, "interval 2s", "stdout file \"d\"", 1)+"\n    run e\n  }\n}\n").Body.Steps[0].(*Run)
		if run.Stdin == nil || run.Stdout == nil || run.Timeout.Raw != "1m" || len(run.OnError.Steps) != 1 || len(run.Then.Steps) != 1 {
			t.Errorf("%s\ngot %+v", lines, run)
		}
	}
}

func TestPiecesThatTouchMakeOneArgument(t *testing.T) {
	run := onlyTask(t, "task t {\n  run call --name=\"Ana Lima\" ${registry}/app:\"x y\" files=${apps...} ${apps...}\n}").Body.Steps[0].(*Run)
	var got []string
	for _, word := range run.Words {
		text := joined(word.Parts)
		if word.Spread != nil {
			text += "{" + word.Spread.Name + "...}"
		}
		got = append(got, text)
	}
	want := []string{"call", "--name=Ana Lima", "{registry}/app:x y", "files={apps...}", "{apps...}"}
	if !slices.Equal(got, want) {
		t.Errorf("got %q", got)
	}
	if argument, ok := run.Words[3].Argument(); !ok || argument.Name.Name != "files" || argument.Value.Spread.Name != "apps" {
		t.Errorf("got %+v, %v", argument, ok)
	}
}

func TestTheErrorsOfAFile(t *testing.T) {
	tests := map[string]struct{ source, want string }{
		"a block shows its first mistake": {
			"task a {\n  x = 'b'\n  npm test\n  if x is \"b\" {\n    npm c\n    npm d\n  }\n}\ntask b {\n  npm e\n}\n",
			"2 single-quote, 5 not-a-step, 10 not-a-step",
		},
		"the block of a wrong line is still read as a block": {
			"task a {\n  while x {\n    npm test\n  }\n  print \"a\" b\n}\ntask b {\n  run\n}\n",
			"2 not-in-language, 8 no-command",
		},
		"a missing } is an error of its own block": {
			"task a {\n  if x {\n    run b\n}\n\ntask c {\n  run d\n}\n",
			"2 open-block",
		},
		"a missing } does not make a block look empty": {"task a {\n  if x {\n}\n", "2 open-block"},
		"a missing } does not hide the errors of the next task": {
			"task a {\n  run b\n\ntask c {\n  npm d\n}\n",
			"1 open-block, 5 not-a-step",
		},
		"a missing { does not hide the errors of the next task": {
			"task a\n  run d\n}\ntask b {\n  npm c\n}\n",
			"1 no-block, 5 not-a-step",
		},
		"a } too many": {"task a {\n  run b\n}\n}\ntask c {\n  run d\n}\n", "4 not-expected"},
		"an open text hides the rest of the file": {
			"task a {\n  x = \"\"\"a\n  npm c\n}\n",
			"2 open-long",
		},
		"else in the line below the }": {
			"task a {\n  if x {\n    run b\n  }\n  else {\n    npm c\n  }\n}\n",
			"6 not-a-step",
		},
		"an else after another step": {"task a {\n  if x {\n    run b\n  }\n  run c\n  else {\n    run d\n  }\n}\n", "6 not-expected"},
		"two else":                   {"task a {\n  if x {\n    run b\n  }\n  else {\n    run c\n  }\n  else {\n    run d\n  }\n}\n", "8 not-expected"},
		"a wrong if with its else below": {
			"task a {\n  if x == y {\n    run b\n  }\n  # c\n  else {\n    npm c\n  }\n}\ntask d {\n  npm e\n}\n", "2 not-in-language, 7 not-a-step, 11 not-a-step",
		},
		"elif in the line below":        {"task a {\n  if x {\n    run b\n  }\n  elif y {\n    run c\n  }\n}\n", "5 not-in-language"},
		"a second { for the same block": {"task a {\n{\n  run b\n}\n", "2 not-expected"},
		"an empty block does not hide the mistake of another line": {
			"task a {\n  if x {\n}\n  npm {\n", "2 empty-block, 4 unknown-block",
		},
		"a list without its ]":               {"task a {\n  x = [\"b\",\n  run c\n}\ntask d {\n  npm e\n}\n", "2 missing-part, 6 not-a-step"},
		"a list open at the end of the task": {"task a {\n  x = [\n    \"b\"\n}\ntask d {\n  npm e\n}\n", "3 missing-part, 6 not-a-step"},
		"a list open before a value":         {"task a {\n  x = [\"b\"\n  c = \"d\"\n  if e {\n    npm f\n  }\n}\n", "2 missing-part, 5 not-a-step"},
		"a list open at the top":             {"x = [\"a\"\n\ntask b {\n  npm c\n}\n", "1 missing-part, 4 not-a-step"},
		"a list open at the end of the file": {"x = [", "1 missing-part"},
		"a missing comma between two lines":  {"task a {\n  x = [\n    \"b\"\n    \"c\",\n  ]\n  run d\n}\ntask e {\n  npm f\n}\n", "4 not-expected, 9 not-a-step"},
		"a wrong item keeps the block of its for": {
			"task a {\n  for x in [\n    b.txt,\n    \"c\"\n  ] {\n    run d\n  }\n}\ntask e {\n  npm f\n}\n", "3 not-a-value, 10 not-a-step",
		},
		"a question without its )":          {"task a {\n  if (b and\n    c\n  run d\n}\ntask e {\n  npm f\n}\n", "3 missing-part, 7 not-a-step"},
		"a question open before a value":    {"task a {\n  if (b\n  c = d\n}\ntask e {\n  npm f\n}\n", "2 missing-part, 6 not-a-step"},
		"a question open before a variable": {"task a {\n  if (b\n  env C = \"d\"\n}\n", "2 missing-part"},
		"a question open at the end":        {"task a {\n  if (b\n}\n", "2 missing-part"},
		"a ) missing before the {":          {"task a {\n  if (b\n    and c {\n    run d\n  }\n}\ntask e {\n  npm f\n}\n", "3 not-expected, 8 not-a-step"},
		"two questions with no joint":       {"task a {\n  if (b\n    c) {\n    run d\n  }\n}\n", "3 not-expected"},
		"a wrong sign in the first line":    {"task a {\n  if (b == c\n    and d) {\n    run e\n  }\n}\ntask f {\n  npm g\n}\n", "2 not-in-language, 8 not-a-step"},
		"a line break outside the ( )":      {"task a {\n  if b\n    and c {\n    run d\n  }\n}\n", "2 no-block"},
		"an and after the {":                {"task a {\n  if b {\n    and c\n  }\n}\n", "3 not-in-language"},
		"two commas":                        {"x = [\"a\",, \"b\"]\n", "1 not-expected"},
		"only a comma":                      {"x = [\n  ,\n]\n", "2 not-expected"},
		"an open text over two lines":       {"task a {\n  print \"b\n  c\"\n}\n", "2 open-quote"},
		"the if of a shell":                 {"task a {\n  if x is y then\n    print \"b\"\n  fi\n}\n", "2 not-in-language"},
		"the for of a shell":                {"task a {\n  for a in b c; do\n    echo $a\n  done\n}\n", "2 not-expected"},
		"elif keeps the block open": {
			"task a {\n  if x is \"a\" {\n    run b\n  } elif x is \"b\" {\n    run c\n  }\n}\n", "4 not-in-language",
		},
		"a wrong step on one line hides nothing after the line": {
			"task a {\n  if x { npm b }\n}\ntask c { npm d }\ntask e { run f }\n", "2 not-a-step, 4 not-a-step",
		},
		"a wrong step on one line does not hide its else": {
			"task a {\n  if x { npm b } else {\n    run c\n  }\n}\ntask d {\n  npm e\n}\n", "2 not-a-step, 7 not-a-step",
		},
		"a step beside the { and more below": {
			"task a {\n  if x { run b\n    run c\n  }\n}\ntask d {\n  npm e\n}\n", "2 missing-part, 7 not-a-step",
		},
		"a step beside the { and the } below": {
			"task a { run b\n}\ntask d {\n  npm e\n}\n", "1 missing-part, 4 not-a-step",
		},
		"a forgotten } on one line does not take the } of the task": {
			"task a {\n  if x { run b\n  run c\n}\ntask d {\n  npm e\n}\n", "2 missing-part, 6 not-a-step",
		},
		"a block of many lines inside one line": {
			"task a {\n  if x { for y in z {\n    run b\n  } }\n  if x { for y in z {\n    run b\n  }\n  }\n}\ntask d {\n  npm e\n}\n",
			"2 missing-part, 5 missing-part, 11 not-a-step",
		},
		"200 levels on one line":                 {"task a { " + strings.Repeat("if x { ", 200) + "run b" + strings.Repeat(" }", 201), "1 not-expected"},
		"a task after }":                         {"task a {\n  run b\n} task c {\n  run d\n}\n", "3 not-expected"},
		"a task in a task":                       {"task a {\n  task b {\n    run c\n  }\n}\n", "2 not-expected"},
		"a comment after a \\":                   {"task a {\n  run b \\\n  # c\n  d\n}\n", "2 bad-continuation"},
		"a word of dale as a name":               {"task a {\n  is = \"x\"\n  print is\n}\n", "2 reserved"},
		"a file with \\r\\n has the same places": {"task a {\r\n  run b\r\n  npm c\r\n}\r\n", "3 not-a-step"},
		"a block with 200 levels stops the reading": {
			"task a {\n" + strings.Repeat("if x {\n", 200) + strings.Repeat("}\n", 201),
			"101 not-expected",
		},
	}
	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			_, diagnostics := Parse("tasks.dale", test.source)
			var got []string
			for _, d := range diagnostics {
				got = append(got, fmt.Sprintf("%d %s", d.Place.Line, d.ID))
			}
			if got := strings.Join(got, ", "); got != test.want {
				t.Errorf("got  %s\nwant %s\n%s", got, test.want, texts(diagnostics, test.source))
			}
		})
	}
}

func TestCommentsAreKeptWithTheirPlace(t *testing.T) {
	file, _ := Parse("tasks.dale", "# one\ntask a { # two\n  run b#c\n  # three\n}\n")
	var got []string
	for _, c := range file.Comments {
		got = append(got, fmt.Sprint(c.At.Line, ":", c.At.Column, " ", c.Text, " ", c.Trailing))
	}
	if want := []string{"1:1 # one false", "2:10 # two true", "4:3 # three false"}; !slices.Equal(got, want) {
		t.Errorf("got %q", got)
	}
}

// closedBlock gives a step to the block that a line opens.
func closedBlock(source string) string {
	if strings.HasSuffix(source, "{") {
		return source + "\n    print \"a\"\n  }"
	}
	return source
}

func onlyTask(t *testing.T, source string) *Task {
	t.Helper()
	file, diagnostics := Parse("tasks.dale", source)
	if left := withoutLaterForms(diagnostics, diagnostic.NotExpected); len(left) > 0 {
		t.Fatalf("%s", texts(left, source))
	}
	return file.Tasks[0]
}

func joined(parts []Part) string {
	text := ""
	for _, part := range parts {
		if part.Name != nil {
			text += "{" + part.Name.Name + "}"
		}
		text += part.Text
	}
	return text
}

// show writes a piece of the tree in one line, with ( ) around each calculation and question, and < > around each
// action.
func show(piece any) string {
	switch n := piece.(type) {
	case *Assign:
		return n.Name.Name + " = " + show(n.Value)
	case *Print:
		return "print " + show(n.Value)
	case *If:
		return "if " + show(n.Branches[0].Question)
	case *For:
		return "for " + n.Name.Name + " in " + show(n.Items)
	case *In:
		return fmt.Sprint("in ", show(n.Folder), " ", len(n.Body.Steps))
	case *Run:
		text := showCommand(n.Command)
		if n.Stdin != nil {
			text += " stdin " + map[bool]string{true: "file "}[n.Stdin.File] + show(n.Stdin.Value)
		}
		if n.Then != nil {
			text += fmt.Sprint(" then ", len(n.Then.Steps))
		}
		return text
	case *Capture:
		return showCommand(n.Command)
	case *Text:
		return n.Raw
	case *Name:
		return n.Name
	case *Version:
		return "version " + n.Raw
	case *YesNo:
		return map[bool]string{true: "yes", false: "no"}[n.Value]
	case *TemporaryFolder:
		return "temporary"
	case *Math:
		return "(" + show(n.Left) + " " + n.Op + " " + show(n.Right) + ")"
	case *Range:
		return "(" + show(n.From) + " to " + show(n.To) + ")"
	case *Conditional:
		return "(" + show(n.Then) + " if " + show(n.Question) + " else " + show(n.Else) + ")"
	case *Comparison:
		return "(" + show(n.Left) + " " + n.Op + " " + show(n.Right) + ")"
	case *Logic:
		return "(" + show(n.Parts[0]) + " " + n.Op + " " + show(n.Parts[1]) + ")"
	case *Not:
		return "not " + show(n.Question)
	case *Asked:
		return show(n.Value)
	case *Action:
		return "<" + showAction(n) + ">"
	}
	return fmt.Sprintf("%T", piece)
}

func showCommand(c Command) string {
	text := "run"
	if c.Folder != nil {
		text = "in " + show(c.Folder) + " run"
	}
	for _, word := range c.Words {
		text += " " + word.Raw
	}
	return text
}

func showAction(a *Action) string {
	text := string(a.Form)
	if a.FromFile {
		text += " from file"
	}
	if a.Subject != nil {
		text += " " + show(a.Subject)
	}
	if a.Argument != nil {
		text += " " + show(a.Argument)
	}
	if a.Pattern != nil {
		text += " " + a.Pattern.Raw
	}
	if a.Path != nil {
		text += " at " + a.Path.Raw
	}
	if a.Default != nil {
		text += " default " + show(a.Default)
	}
	return text
}
