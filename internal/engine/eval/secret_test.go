package eval_test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"strconv"
	"testing"
	"time"

	"github.com/is-equal/dale/internal/diagnostic"
	"github.com/is-equal/dale/internal/engine/eval"
	"github.com/is-equal/dale/internal/language/check"
	"github.com/is-equal/dale/internal/language/syntax"
	"github.com/is-equal/dale/internal/language/value"
	"github.com/is-equal/dale/internal/system"
)

// answer tells what a form gives for a secret. Exactly one of its first three fields is set.
type answer struct {
	line string                                        // the value of a line of the file
	code func(secret value.Value) (value.Value, error) // for a form that this version does not run
	none string                                        // why the result does not come from the secret
	want string                                        // how the result appears, ${TOKEN} if it is empty
}

const secret = "12ab"

var (
	sure = func(change func(value.Value) value.Value) func(value.Value) (value.Value, error) {
		return func(v value.Value) (value.Value, error) { return change(v), nil }
	}
	word   = value.NewText("a")
	number = value.NewSecret("TOKEN", "12")
	list   = func(v value.Value) value.Value { return value.NewList(v, value.NewText("plain")) }
)

func withPattern(use func(value.Value, *value.Pattern) (value.Value, error)) func(value.Value) (value.Value, error) {
	return func(v value.Value) (value.Value, error) {
		pattern, err := value.CompilePattern(value.NewText("[0-9]+"), "")
		if err != nil {
			return value.Value{}, err
		}
		return use(v, pattern)
	}
}

const (
	disk    = "it tells about the disk"
	noValue = "it gives no value"
	outside = "it reads the environment or the PATH"
)

var answers = map[syntax.Form]answer{
	syntax.TextContains: {line: `text TOKEN contains "a"`},
	syntax.TextLines:    {line: `text TOKEN lines`, want: "[${TOKEN}]"},
	syntax.TextExtract:  {line: `text TOKEN extract /[0-9]+/`},
	syntax.ListAdd:      {code: sure(func(v value.Value) value.Value { return value.Add(value.NewList(word), v) }), want: "[a, ${TOKEN}]"},

	syntax.TextSplit:   {code: func(v value.Value) (value.Value, error) { return value.Split(v, word) }, want: "[${TOKEN}, ${TOKEN}]"},
	syntax.TextFind:    {code: func(v value.Value) (value.Value, error) { return value.Find(v, word) }, want: "[${TOKEN}]"},
	syntax.TextMatches: {code: withPattern(func(v value.Value, p *value.Pattern) (value.Value, error) { return value.Matches(v, p), nil })},
	syntax.TextReplace: {code: func(v value.Value) (value.Value, error) { return value.Replace(v, word, value.NewText("b")) }},
	syntax.TextUpper:   {code: sure(value.Upper)},
	syntax.TextLower:   {code: sure(value.Lower)},
	syntax.TextTrim:    {code: sure(value.Trim)},
	syntax.TextFloor:   {code: func(value.Value) (value.Value, error) { return value.Floor(value.NewSecret("TOKEN", "1.5")) }},
	syntax.TextPadLeft: {code: func(v value.Value) (value.Value, error) {
		return value.Pad(v, value.Left, value.NewNumber(9), value.NewText("0"))
	}},
	syntax.TextPadRight: {code: func(v value.Value) (value.Value, error) {
		return value.Pad(v, value.Right, value.NewNumber(9), value.NewText("0"))
	}},
	syntax.ListSize:     {code: sure(func(v value.Value) value.Value { return value.Size(list(v)) })},
	syntax.ListItem:     {code: func(v value.Value) (value.Value, error) { return value.Item(list(v), value.NewNumber(0)) }},
	syntax.ListJoin:     {code: sure(func(v value.Value) value.Value { return value.Join(list(v), word) }), want: "${TOKEN}aplain"},
	syntax.ListContains: {code: sure(func(v value.Value) value.Value { return value.ListContains(list(word), v) })},
	syntax.ListSort:     {code: func(v value.Value) (value.Value, error) { return value.Sort(list(v)) }, want: "[${TOKEN}, plain]"},
	syntax.FormNumber: {code: func(value.Value) (value.Value, error) {
		return value.Read("n", value.Type{Kind: value.Number}, number)
	}},
	syntax.FormMath:     {code: func(value.Value) (value.Value, error) { return value.Calc(value.Plus, number, value.NewNumber(1)) }},
	syntax.FormMathRest: {code: func(value.Value) (value.Value, error) { return value.Calc(value.Power, value.NewNumber(2), number) }},
	syntax.FormRange: {code: func(value.Value) (value.Value, error) {
		for item := range value.Range(value.NewNumber(12), number) {
			return item, nil
		}
		return value.Value{}, nil
	}},

	syntax.FileExists: {none: disk}, syntax.FileSize: {none: disk}, syntax.FileSHA256: {none: disk}, syntax.FileRead: {none: disk},
	syntax.FolderExists: {none: disk}, syntax.FolderList: {none: disk}, syntax.FolderGlob: {none: disk},
	syntax.FormTemporaryFolder: {none: disk},

	syntax.ProgramExists: {none: outside}, syntax.ProgramPath: {none: outside}, syntax.EnvExists: {none: outside},
	syntax.EnvPathContains: {none: outside}, syntax.FormEnvPathPrepend: {none: outside}, syntax.FormEnvPathAppend: {none: outside},
	syntax.FormEnvPathRemove: {none: outside},

	syntax.FileWrite: {none: noValue}, syntax.FileAppend: {none: noValue}, syntax.FileDelete: {none: noValue},
	syntax.FileCopy: {none: noValue}, syntax.FileMove: {none: noValue}, syntax.FolderCreate: {none: noValue},
	syntax.FolderDelete: {none: noValue}, syntax.FolderCopy: {none: noValue}, syntax.FolderMove: {none: noValue},
	syntax.FormInclude: {none: noValue}, syntax.FormLock: {none: noValue}, syntax.FormCompare: {none: noValue}, syntax.FormSkip: {none: noValue},
	syntax.FormSpawn: {none: noValue}, syntax.FormWait: {none: noValue}, syntax.FormStdoutFile: {none: noValue},

	syntax.Now:     {none: "it reads the clock"},
	syntax.FormNil: {none: "nil has no content"},
}

// notYet has the forms of a later version whose code does not know a secret.
var notYet = []syntax.Form{
	syntax.FormVersionType, syntax.VersionBump, syntax.VersionLatest, syntax.VersionPart,
	syntax.FormJSONType, syntax.FormNewJSON, syntax.JSONGet, syntax.JSONKeys, syntax.JSONSet, syntax.JSONAdd, syntax.JSONRemove,
	syntax.FormDownload, syntax.FormRequest, syntax.FormResponse,
}

func TestWhatComesFromASecretIsASecretInEveryForm(t *testing.T) {
	for _, form := range notYet {
		if syntax.Since(form) <= syntax.CurrentVersion {
			t.Errorf("dale runs %s now, so it needs an answer", form)
		}
		answers[form] = answer{none: "it comes later"}
	}
	for _, form := range allForms(t) {
		t.Run(string(form), func(t *testing.T) {
			one, ok := answers[form]
			if !ok {
				t.Fatal("this form has no answer for a secret")
			}
			if one.none == "" {
				expectSecret(t, one)
			}
		})
	}
	for name, one := range map[string]answer{
		"${ } in a text":    {line: `"https://${TOKEN}@host"`, want: "https://${TOKEN}@host"},
		"a list":            {line: `["plain", TOKEN]`, want: "[plain, ${TOKEN}]"},
		"a value with else": {line: `TOKEN if @system is not windows else TOKEN`},
	} {
		t.Run(name, func(t *testing.T) { expectSecret(t, one) })
	}
}

func expectSecret(t *testing.T, one answer) {
	t.Helper()
	v, err := valueOf(t, one)
	if err != nil {
		t.Fatal(err)
	}
	want := one.want
	if want == "" {
		want = "${TOKEN}"
	}
	if v.String() != want {
		t.Errorf("it appears as %s, want %s", v, want)
	}
}

func valueOf(t *testing.T, one answer) (value.Value, error) {
	t.Helper()
	if one.code != nil {
		return one.code(value.NewSecret("TOKEN", secret))
	}
	file, problems := syntax.Parse("tasks.dale", "task a {\n  env TOKEN: secret\n  x = "+one.line+"\n  print x\n}\n")
	if len(problems) > 0 {
		t.Fatal(problems)
	}
	project, found := check.Check(file)
	for _, d := range found {
		if d.Severity == diagnostic.Error {
			t.Fatal(d)
		}
	}
	world := &eval.World{Project: project, Root: t.TempDir(), System: system.Detect(), Now: time.Now}
	top, err := world.Top(system.NewEnv("linux", []string{"TOKEN=" + secret}), nil)
	if err != nil {
		t.Fatal(err)
	}
	task := project.Tasks[0].Decl
	frame := top.Enter(nil)
	if err := frame.Declare(task.Env[0]); err != nil {
		t.Fatal(err)
	}
	return frame.Expr(task.Body.Steps[0].(*syntax.Assign).Value)
}

// allForms reads the source, so that a new form is in the test by itself.
func allForms(t *testing.T) []syntax.Form {
	t.Helper()
	file, err := parser.ParseFile(token.NewFileSet(), "../../language/syntax/form.go", nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	var forms []syntax.Form
	ast.Inspect(file, func(n ast.Node) bool {
		spec, ok := n.(*ast.ValueSpec)
		if !ok {
			return true
		}
		if typ, ok := spec.Type.(*ast.Ident); ok && typ.Name == "Form" {
			text, err := strconv.Unquote(spec.Values[0].(*ast.BasicLit).Value)
			if err != nil {
				t.Fatal(err)
			}
			forms = append(forms, syntax.Form(text))
		}
		return true
	})
	if len(forms) < 60 {
		t.Fatalf("only %d forms were found", len(forms))
	}
	return forms
}
