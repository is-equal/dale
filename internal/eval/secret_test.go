package eval_test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"strconv"
	"testing"
	"time"

	"github.com/is-equal/dale/internal/check"
	"github.com/is-equal/dale/internal/diag"
	"github.com/is-equal/dale/internal/eval"
	"github.com/is-equal/dale/internal/host"
	"github.com/is-equal/dale/internal/lang"
	"github.com/is-equal/dale/internal/syntax"
	"github.com/is-equal/dale/internal/value"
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

var answers = map[lang.Form]answer{
	lang.TextContains: {line: `text TOKEN contains "a"`},
	lang.TextLines:    {line: `text TOKEN lines`, want: "[${TOKEN}]"},
	lang.TextExtract:  {line: `text TOKEN extract /[0-9]+/`},
	lang.ListAdd:      {code: sure(func(v value.Value) value.Value { return value.Add(value.NewList(word), v) }), want: "[a, ${TOKEN}]"},

	lang.TextSplit:   {code: func(v value.Value) (value.Value, error) { return value.Split(v, word) }, want: "[${TOKEN}, ${TOKEN}]"},
	lang.TextFind:    {code: func(v value.Value) (value.Value, error) { return value.Find(v, word) }, want: "[${TOKEN}]"},
	lang.TextMatches: {code: withPattern(func(v value.Value, p *value.Pattern) (value.Value, error) { return value.Matches(v, p), nil })},
	lang.TextReplace: {code: func(v value.Value) (value.Value, error) { return value.Replace(v, word, value.NewText("b")) }},
	lang.TextUpper:   {code: sure(value.Upper)},
	lang.TextLower:   {code: sure(value.Lower)},
	lang.TextTrim:    {code: sure(value.Trim)},
	lang.TextFloor:   {code: func(value.Value) (value.Value, error) { return value.Floor(value.NewSecret("TOKEN", "1.5")) }},
	lang.TextPadLeft: {code: func(v value.Value) (value.Value, error) {
		return value.Pad(v, value.Left, value.NewNumber(9), value.NewText("0"))
	}},
	lang.TextPadRight: {code: func(v value.Value) (value.Value, error) {
		return value.Pad(v, value.Right, value.NewNumber(9), value.NewText("0"))
	}},
	lang.ListSize:     {code: sure(func(v value.Value) value.Value { return value.Size(list(v)) })},
	lang.ListItem:     {code: func(v value.Value) (value.Value, error) { return value.Item(list(v), value.NewNumber(0)) }},
	lang.ListJoin:     {code: sure(func(v value.Value) value.Value { return value.Join(list(v), word) }), want: "${TOKEN}aplain"},
	lang.ListContains: {code: sure(func(v value.Value) value.Value { return value.ListContains(list(word), v) })},
	lang.ListSort:     {code: func(v value.Value) (value.Value, error) { return value.Sort(list(v)) }, want: "[${TOKEN}, plain]"},
	lang.Number: {code: func(value.Value) (value.Value, error) {
		return value.Read("n", value.Type{Kind: value.Number}, number)
	}},
	lang.Math:     {code: func(value.Value) (value.Value, error) { return value.Calc(value.Plus, number, value.NewNumber(1)) }},
	lang.MathRest: {code: func(value.Value) (value.Value, error) { return value.Calc(value.Power, value.NewNumber(2), number) }},
	lang.Range: {code: func(value.Value) (value.Value, error) {
		for item := range value.Range(value.NewNumber(12), number) {
			return item, nil
		}
		return value.Value{}, nil
	}},

	lang.FileExists: {none: disk}, lang.FileSize: {none: disk}, lang.FileSHA256: {none: disk}, lang.FileRead: {none: disk},
	lang.FolderExists: {none: disk}, lang.FolderList: {none: disk}, lang.FolderGlob: {none: disk},
	lang.TemporaryFolder: {none: disk},

	lang.ProgramExists: {none: outside}, lang.ProgramPath: {none: outside}, lang.EnvExists: {none: outside},
	lang.EnvPathContains: {none: outside}, lang.EnvPathPrepend: {none: outside}, lang.EnvPathAppend: {none: outside},
	lang.EnvPathRemove: {none: outside},

	lang.FileWrite: {none: noValue}, lang.FileAppend: {none: noValue}, lang.FileDelete: {none: noValue},
	lang.FileCopy: {none: noValue}, lang.FileMove: {none: noValue}, lang.FolderCreate: {none: noValue},
	lang.FolderDelete: {none: noValue}, lang.FolderCopy: {none: noValue}, lang.FolderMove: {none: noValue},
	lang.Include: {none: noValue}, lang.Lock: {none: noValue}, lang.Compare: {none: noValue}, lang.Skip: {none: noValue},
	lang.Spawn: {none: noValue}, lang.Wait: {none: noValue}, lang.StdoutFile: {none: noValue},

	lang.Now: {none: "it reads the clock"},
	lang.Nil: {none: "nil has no content"},
}

// notYet has the forms of a later version whose code does not know a secret.
var notYet = []lang.Form{
	lang.VersionType, lang.VersionBump, lang.VersionLatest, lang.VersionPart,
	lang.JSONType, lang.NewJSON, lang.JSONGet, lang.JSONKeys, lang.JSONSet, lang.JSONAdd, lang.JSONRemove,
}

func TestWhatComesFromASecretIsASecretInEveryForm(t *testing.T) {
	for _, form := range notYet {
		if lang.Since(form) <= lang.Current {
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
		if d.Severity == diag.Error {
			t.Fatal(d)
		}
	}
	world := &eval.World{Project: project, Root: t.TempDir(), System: host.Detect(), Now: time.Now}
	top, err := world.Top(host.NewEnv("linux", []string{"TOKEN=" + secret}), nil)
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
func allForms(t *testing.T) []lang.Form {
	t.Helper()
	file, err := parser.ParseFile(token.NewFileSet(), "../lang/form.go", nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	var forms []lang.Form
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
			forms = append(forms, lang.Form(text))
		}
		return true
	})
	if len(forms) < 60 {
		t.Fatalf("only %d forms were found", len(forms))
	}
	return forms
}
