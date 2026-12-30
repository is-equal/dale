package diagnostic_test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"maps"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/is-equal/dale/internal/diagnostic"
	"github.com/is-equal/dale/internal/language/check"
	"github.com/is-equal/dale/internal/language/syntax"
)

const root = "../.."

// looks has how an advice writes a form that has no words of its own, or whose words are also common English.
var looks = map[syntax.Form]string{
	syntax.FormCompare:     ` [<>]=? `,
	syntax.FormMath:        ` [-+*/] \d|calculation`,
	syntax.FormMathRest:    ` [%^] `,
	syntax.FormRange:       `\d to \d`,
	syntax.FormNumber:      `(: |list of )number\b`,
	syntax.FormVersionType: `(: |list of )version\b`,
	syntax.FormJSONType:    `(: |list of )json\b`,
	syntax.VersionPart:     `\bversion ` + operand + `(major|minor|patch|prerelease)\b`,
}

// operand is a value between the family and the verb of an action, such as "…" and <name>.
const operand = `(?:["<…$]\S* )?`

// laterWords gives how to find each word of a later version in a text.
func laterWords(forms map[string]syntax.Form) map[*regexp.Regexp]syntax.LanguageVersion {
	words := map[*regexp.Regexp]syntax.LanguageVersion{}
	for _, form := range forms {
		look, special := looks[form]
		if !special {
			look = `(?:^|[^\w-])` + strings.ReplaceAll(regexp.QuoteMeta(string(form)), " ", " "+operand) + `(?:$|[^\w-])`
		}
		words[regexp.MustCompile(look)] = syntax.Since(form)
	}
	for _, name := range syntax.ReadyValues(syntax.V04) {
		since, _ := syntax.ReadyValue(name)
		words[regexp.MustCompile(name+`\b`)] = since
	}
	words[regexp.MustCompile(`"seconds"`)] = syntax.V02
	maps.DeleteFunc(words, func(_ *regexp.Regexp, since syntax.LanguageVersion) bool { return since <= syntax.CurrentVersion })
	return words
}

// formsByName reads the constants of form.go.
func formsByName(t *testing.T) map[string]syntax.Form {
	file, err := parser.ParseFile(token.NewFileSet(), filepath.Join(root, "internal/language/syntax/form.go"), nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	forms := map[string]syntax.Form{}
	ast.Inspect(file, func(n ast.Node) bool {
		if spec, ok := n.(*ast.ValueSpec); ok {
			if typ, ok := spec.Type.(*ast.Ident); ok && typ.Name == "Form" {
				text, _ := written(spec.Values[0])
				forms[spec.Names[0].Name] = syntax.Form(text)
			}
		}
		return true
	})
	return forms
}

type advice struct {
	at, text string
	// until is the version of the words that the text can name.
	until syntax.LanguageVersion
}

// advicesOf reads the texts of a file that can appear in an error. A text inside Advice, or after an if with Arrived,
// can name the word that the code asks for.
func advicesOf(t *testing.T, path string, forms map[string]syntax.Form) []advice {
	set := token.NewFileSet()
	file, err := parser.ParseFile(set, path, nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	if file.Name.Name != "main" && file.Name.Name != "diagnostic" && !importsDiagnostic(file) {
		return nil
	}
	var all []advice
	until := syntax.CurrentVersion
	var visit func(n ast.Node) bool
	visitWith := func(form ast.Expr, n ast.Node) {
		before := until
		until = max(until, syntax.Since(forms[nameOf(form)]))
		ast.Inspect(n, visit)
		until = before
	}
	add := func(e ast.Expr, isAdvice bool) bool {
		text, isText := written(e)
		if isText && (isAdvice || strings.Contains(text, " ")) {
			all = append(all, advice{set.Position(e.Pos()).String(), text, until})
		}
		return !isText
	}
	visit = func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.KeyValueExpr:
			// The message of the table says what is wrong in the text of the person, so it has the words of that text.
			if nameOf(n.Key) != "message" {
				ast.Inspect(n.Value, visit)
			}
			return false
		case *ast.IfStmt:
			if call, ok := n.Cond.(*ast.CallExpr); ok && nameOf(call.Fun) == "Arrived" {
				visitWith(call.Args[0], n.Body)
				if n.Else != nil {
					ast.Inspect(n.Else, visit)
				}
				return false
			}
		case *ast.CallExpr:
			switch nameOf(n.Fun) {
			case "Advice":
				visitWith(n.Args[1], n.Args[0])
				return false
			case "Because", "Suggest":
				if !add(n.Args[0], true) {
					ast.Inspect(n.Fun, visit)
					return false
				}
			}
		case ast.Expr:
			return add(n, false)
		}
		return true
	}
	ast.Inspect(file, visit)
	return all
}

func importsDiagnostic(file *ast.File) bool {
	for _, one := range file.Imports {
		if strings.HasSuffix(one.Path.Value, `internal/diagnostic"`) {
			return true
		}
	}
	return false
}

func nameOf(e ast.Expr) string {
	switch e := e.(type) {
	case *ast.Ident:
		return e.Name
	case *ast.SelectorExpr:
		return e.Sel.Name
	}
	return ""
}

// written gives a text of the source, with … for each value that it joins.
func written(e ast.Expr) (string, bool) {
	switch e := e.(type) {
	case *ast.BasicLit:
		text, err := strconv.Unquote(e.Value)
		return text, err == nil && e.Kind == token.STRING
	case *ast.BinaryExpr:
		left, isText := written(e.X)
		right, isRightText := written(e.Y)
		if e.Op != token.ADD || !isText && !isRightText {
			return "", false
		}
		if !isText {
			left = "…"
		}
		if !isRightText {
			right = "…"
		}
		return left + right, true
	}
	return "", false
}

// The reasons why a text can name a word of a later version. A text whose word arrived must leave this table.
const (
	replaced      = "the code gives another text until the word arrives, as the next test shows"
	writtenBefore = "only a file that has the word already gets this text"
	english       = "here the word is only English"
)

var allowed = map[string]string{
	`until then, no word makes a task wait for another call of dale`: english,
	`without a timeout, the task could wait forever`:                 english,
	`no part of the text matches the pattern`:                        english,
	`parts has 2 items, from 0 to 1`:                                 english,

	`text … matches`:                                     replaced,
	`env PATH prepend or env PATH append`:                replaced,
	`stdout file <path>`:                                 replaced,
	`now "seconds"`:                                      replaced,
	`the forms are "utc", "seconds", "file"`:             replaced,
	`a calculation has a space on each side of its sign`: replaced,

	`include goes at the top of the file`:                                writtenBefore,
	`skip goes to the next item, and here there is no list`:              writtenBefore,
	`skip always goes to the next item`:                                  writtenBefore,
	`wait keeps the programs of spawn running`:                           writtenBefore,
	`it stays until Ctrl-C. To wait until a program is ready, use check`: writtenBefore,
	`wait stays until the task ends`:                                     writtenBefore,
	`they all ended before wait`:                                         writtenBefore,
	`each run of spawn starts a program that stays open`:                 writtenBefore,
	`the steps after spawn need it`:                                      writtenBefore,
	`spawn has only lines with run, or in and run`:                       writtenBefore,
	`a run of spawn`: writtenBefore,
	`a task that has a lock called this dale, so it cannot wait`: writtenBefore,
	`the name of the lock`:                                         writtenBefore,
	`a name with no quotes comes after lock`:                       writtenBefore,
	`stdout file`:                                                  writtenBefore,
	`folder temporary has no path, because dale chooses one`:       writtenBefore,
	`list <name> join "\n"`:                                        writtenBefore,
	`line <line> has default nil. Ask first with if <name> is nil`: writtenBefore,
	`<cause>. Ask first with if <name> is nil`:                     writtenBefore,
	`no line gives it default nil`:                                 writtenBefore,
	`nil comes from default nil, from @system_version or from the prerelease of a version`: writtenBefore,
	`line %d can give it nil`:                               writtenBefore,
	`line %d has default nil`:                               writtenBefore,
	`a program has no nil`:                                  writtenBefore,
	`a list of dale has no nil`:                             writtenBefore,
	`default nil`:                                           writtenBefore,
	`latest needs a list of version`:                        writtenBefore,
	`version <name> bump patch with "rc"`:                   writtenBefore,
	`a type comes before =, like <name>: version = <value>`: writtenBefore,
	`read a text, and then write …_json: json = …`:          writtenBefore,
}

func TestNoTextOfTheCodeAdvisesAWordOfALaterVersion(t *testing.T) {
	forms := formsByName(t)
	words := laterWords(forms)
	found := map[string]bool{}
	for _, folder := range []string{"cmd", "internal"} {
		err := filepath.WalkDir(filepath.Join(root, folder), func(path string, _ fs.DirEntry, err error) error {
			if err != nil || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
				return err
			}
			for _, one := range advicesOf(t, path, forms) {
				for word, since := range words {
					if since <= one.until || !word.MatchString(one.text) || saysItsVersion(one.text) {
						continue
					}
					found[one.text] = true
					if allowed[one.text] == "" {
						t.Errorf("%s: %q names %s, a word of version %s. Use syntax.Advice, or add it to allowed with the reason",
							one.at, one.text, word, since)
					}
				}
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	for text := range allowed {
		if !found[text] {
			t.Errorf("%q names no word of a later version now, so take it out of allowed", text)
		}
	}
}

func saysItsVersion(text string) bool {
	return strings.Contains(text, "comes in version ")
}

// mistakes has the steps that lead to each text that the code replaces, and to the places that build an advice.
var mistakes = []string{
	`x = file "~/a" read` + "\n  print x", `run act ~/a`, `env PATH = "bin"`, "if text a contains /b/ {\n    run act\n  }",
	"run act {\n    stdout \"a\"\n  }", "for i in 5 {\n    print i\n  }", "for i in 1..5 {\n    print i\n  }",
	"x = a+1\n  print x", "a = \"b\"\n  x = a-1\n  print x", "x = a + b + c\n  print x", "x: text = a + b\n  print x",
	"if a is b + c {\n    run act\n  }", "a += 1", "x = null\n  print x", "continue", "run act &", "run act > b", "run act >> b",
	"env A: list of text\n  run act ${A...}", "l = [\"a\"]\n  print \"${l}\"", "l = [\"a\"]\n  if l is \"a\" {\n    run act\n  }",
	"param x: int\n  print x", "param x: string\n  print x", "x = now\n  print x", "x = now \"iso\"\n  print x", "print home",
	"run act @home", "run act\n}\nregistry = \"a\"\ntask b {\n  run act", "run act\n}\ninclud \"a\"\ntask b {\n  run act",
}

func TestAnAdviceForAMistakeNamesNoWordOfALaterVersion(t *testing.T) {
	forms := formsByName(t)
	words := laterWords(forms)
	for _, steps := range mistakes {
		expectAdviceOfToday(t, words, steps, "")
	}
	for word := range typedWrong(forms) {
		wrong := word.verb[:1] + word.verb[2:]
		if word.family == "" {
			for _, form := range []string{"W", "W \"a\"", "x = W\n  print x", "param x: W\n  print x", "run act {\n    W 1m\n  }", "run act ${W}"} {
				expectAdviceOfToday(t, words, strings.ReplaceAll(form, "W", wrong), word.verb)
			}
			continue
		}
		for _, operand := range []string{"a", `"a"`} {
			action := word.family + " " + operand + " " + wrong
			expectAdviceOfToday(t, words, action+` "b"`, word.verb)
			expectAdviceOfToday(t, words, "x = "+action+` "b"`+"\n  print x", word.verb)
		}
	}
}

type typed struct{ family, verb string }

// typedWrong gives each word of a later version that a person can type wrong.
func typedWrong(forms map[string]syntax.Form) map[typed]bool {
	all := map[typed]bool{}
	for _, form := range forms {
		parts := strings.Fields(string(form))
		if syntax.Arrived(form) || looks[form] != "" && len(parts) > 1 || form == syntax.FormNewJSON {
			continue
		}
		if len(parts) == 1 {
			all[typed{"", parts[0]}] = true
		} else {
			all[typed{parts[0], parts[1]}] = true
		}
	}
	for _, name := range syntax.ReadyValues(syntax.V04) {
		if since, _ := syntax.ReadyValue(name); since > syntax.CurrentVersion {
			all[typed{"", name}] = true
		}
	}
	return all
}

// expectAdviceOfToday reads the steps as dale does. A word of a later version can only be in an advice with its version,
// or if the person wrote it. word is one that the person typed wrong.
func expectAdviceOfToday(t *testing.T, words map[*regexp.Regexp]syntax.LanguageVersion, steps, word string) {
	t.Helper()
	source := "task a {\n  " + steps + "\n}\n"
	file, problems := syntax.Parse("tasks.dale", source)
	if len(problems) == 0 {
		_, problems = check.Check(file)
	}
	if len(problems) == 0 {
		t.Errorf("no error for\n%s", source)
	}
	for _, d := range problems {
		for _, text := range []string{d.Cause, d.Suggestion, d.Next} {
			if d.ID == diagnostic.TooEarly || saysItsVersion(text) {
				continue
			}
			isLater := word != "" && text == word
			for look := range words {
				isLater = isLater || look.MatchString(text) && !look.MatchString(source)
			}
			if isLater {
				t.Errorf("%q names a word of a later version\n%s", text, diagnostic.Source{Text: source, Hide: func(d diagnostic.Problem) diagnostic.Problem { return d }}.Show(d))
			}
		}
	}
}
