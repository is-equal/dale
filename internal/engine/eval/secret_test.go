package eval_test

import (
	"errors"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/is-equal/dale/internal/diagnostic"
	"github.com/is-equal/dale/internal/engine/eval"
	"github.com/is-equal/dale/internal/language/check"
	"github.com/is-equal/dale/internal/language/syntax"
	"github.com/is-equal/dale/internal/language/value"
	"github.com/is-equal/dale/internal/system"
)

// answer tells what a form gives for a secret. Exactly one of its first five fields is set.
type answer struct {
	// lines has the form with the secret in each place that takes a value. The result is a secret for the check and for
	// the run.
	lines []string
	// plain is the same for a result that does not come from the secret, for the check and for the run.
	plain   []string
	refused string                                        // a line that the check refuses, because no place takes a secret
	code    func(secret value.Value) (value.Value, error) // for a form that this version does not run in a value
	later   string                                        // why the form needs no answer until dale runs it
	want    string                                        // how the result appears, ${TOKEN} if it is empty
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

// The disk has a file and a folder with the name of the secret, so that an action finds something.
const fileText = "what the file has"

var answers = map[syntax.Form]answer{
	syntax.TextContains: {lines: []string{`text TOKEN contains "a"`, `text open contains TOKEN`}},
	syntax.TextLines:    {lines: []string{`text TOKEN lines`}, want: "[${TOKEN}]"},
	syntax.TextExtract:  {lines: []string{`text TOKEN extract /[0-9]+/`, `text open extract /${TOKEN}/`}},
	syntax.FolderGlob:   {lines: []string{`folder TOKEN glob "*"`, `folder "." glob "${TOKEN}/*"`}, want: "[${TOKEN}]"},

	syntax.FileExists: {plain: []string{`file "${TOKEN}/f" exists`}}, syntax.FileRead: {plain: []string{`file "${TOKEN}/f" read`}},
	syntax.FolderExists: {plain: []string{`folder TOKEN exists`}}, syntax.ProgramExists: {plain: []string{`program TOKEN exists`}},
	syntax.Now:     {refused: `now TOKEN`},
	syntax.ListAdd: {code: sure(func(v value.Value) value.Value { return value.Add(value.NewList(word), v) }), want: "[a, ${TOKEN}]"},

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

	syntax.FileSize: {later: disk}, syntax.FileSHA256: {later: disk}, syntax.FolderList: {later: disk}, syntax.FormTemporaryFolder: {later: disk},

	syntax.ProgramPath: {later: outside}, syntax.EnvExists: {later: outside},
	syntax.EnvPathContains: {later: outside}, syntax.FormEnvPathPrepend: {later: outside}, syntax.FormEnvPathAppend: {later: outside},
	syntax.FormEnvPathRemove: {later: outside},

	syntax.FileWrite: {later: noValue}, syntax.FileAppend: {later: noValue}, syntax.FileDelete: {later: noValue},
	syntax.FileCopy: {later: noValue}, syntax.FileMove: {later: noValue}, syntax.FolderCreate: {later: noValue},
	syntax.FolderDelete: {later: noValue}, syntax.FolderCopy: {later: noValue}, syntax.FolderMove: {later: noValue},
	syntax.FormInclude: {later: noValue}, syntax.FormLock: {later: noValue}, syntax.FormCompare: {later: noValue}, syntax.FormSkip: {later: noValue},
	syntax.FormSpawn: {later: noValue}, syntax.FormWait: {later: noValue}, syntax.FormStdoutFile: {later: noValue},

	syntax.FormNil: {later: "nil has no content"},
}

// notYet has the forms of a later version whose code does not know a secret.
var notYet = []syntax.Form{
	syntax.FormVersionType, syntax.VersionBump, syntax.VersionLatest, syntax.VersionPart,
	syntax.FormJSONType, syntax.FormNewJSON, syntax.JSONGet, syntax.JSONKeys, syntax.JSONSet, syntax.JSONAdd, syntax.JSONRemove,
	syntax.FormDownload, syntax.FormRequest, syntax.FormResponse,
}

func TestWhatComesFromASecretIsASecretInEveryFormForTheCheckAndForTheRun(t *testing.T) {
	for _, form := range notYet {
		answers[form] = answer{later: "it has no code"}
	}
	for _, form := range allForms(t) {
		t.Run(string(form), func(t *testing.T) {
			one, ok := answers[form]
			if !ok {
				t.Fatal("this form has no answer for a secret")
			}
			// A person can be wrong about a form that gives no secret, so each form that dale runs has a proof.
			if one.later != "" && syntax.Since(form) <= syntax.CurrentVersion {
				t.Error("dale runs this form now, so it needs a line")
			}
			if one.later == "" {
				expectAnswer(t, one)
			}
		})
	}
	for name, one := range map[string]answer{
		"${ } in a text":    {lines: []string{`"https://${TOKEN}@host"`}, want: "https://${TOKEN}@host"},
		"a list":            {lines: []string{`["plain", TOKEN]`}, want: "[plain, ${TOKEN}]"},
		"a value with else": {lines: []string{`TOKEN if @system is not windows else TOKEN`}},
	} {
		t.Run(name, func(t *testing.T) { expectAnswer(t, one) })
	}
}

func expectAnswer(t *testing.T, one answer) {
	t.Helper()
	if one.want == "" {
		one.want = "${TOKEN}"
	}
	if one.code != nil {
		v, err := one.code(value.NewSecret("TOKEN", secret))
		if err != nil || v.String() != one.want {
			t.Errorf("it appears as %s, want %s (error: %v)", v, one.want, err)
		}
	}
	if one.refused != "" {
		if _, err := checked(t, one.refused); err == nil {
			t.Errorf("the check accepts %s", one.refused)
		}
	}
	for _, line := range one.lines {
		v, isSecret := valueOf(t, line)
		if v.String() != one.want {
			t.Errorf("%s appears as %s, want %s", line, v, one.want)
		}
		if !isSecret {
			t.Errorf("%s is a secret for the run, and not for the check", line)
		}
	}
	for _, line := range one.plain {
		v, isSecret := valueOf(t, line)
		if v.HasSecret() || isSecret || strings.Contains(v.Reveal(), secret) {
			t.Errorf("%s gives %q: a secret for the run is %v, and for the check %v", line, v.Reveal(), v.HasSecret(), isSecret)
		}
	}
}

func checked(t *testing.T, line string) (*check.Project, error) {
	t.Helper()
	file, problems := syntax.Parse("tasks.dale", "task a {\n  env TOKEN: secret\n  open = \"a 12ab\"\n  x = "+line+"\n  print [open]\n  print x\n}\n")
	if len(problems) > 0 {
		return nil, problems[0]
	}
	project, found := check.Check(file)
	for _, d := range found {
		if d.Severity == diagnostic.Error {
			return nil, d
		}
	}
	return project, nil
}

// valueOf gives the value of a line in the run, and whether it is a secret for the check.
func valueOf(t *testing.T, line string) (v value.Value, isSecret bool) {
	t.Helper()
	project, err := checked(t, line)
	if err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	if err := errors.Join(os.Mkdir(filepath.Join(root, secret), 0o700), os.WriteFile(filepath.Join(root, secret, "f"), []byte(fileText), 0o600)); err != nil {
		t.Fatal(err)
	}
	world := eval.NewWorld(project, root, system.Detect(), time.Now, func(...string) {})
	top, err := world.Top(system.NewEnv("linux", []string{"TOKEN=" + secret}), nil)
	if err != nil {
		t.Fatal(err)
	}
	task := project.Tasks[0].Decl
	frame := top.Enter(nil)
	if err := frame.Declare(task.Env[0]); err != nil {
		t.Fatal(err)
	}
	if err := frame.Assign(task.Body.Steps[0].(*syntax.Assign), value.NewWritten("a 12ab")); err != nil {
		t.Fatal(err)
	}
	e := task.Body.Steps[1].(*syntax.Assign).Value
	if v, err = frame.Expr(e, eval.NeverOver); err != nil {
		t.Fatal(err)
	}
	return v, project.IsSecret(e)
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
