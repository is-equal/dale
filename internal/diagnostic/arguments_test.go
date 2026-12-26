package diagnostic

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// withoutCause has the errors whose cause stays out in some calls, with the reason.
var withoutCause = map[string]string{
	"EmptyBlock":   "only an empty on error has more to say",
	"ChoiceQuotes": "the suggestion of a declaration already has all the choices",
	"WarnSystem":   "no system that dale knows has a close name",
}

// newCall is a call of New or of Make in the code.
type newCall struct {
	at   token.Position
	id   string
	args int
	// value is the variable that keeps the diagnostic, or "".
	value string
	// ownMessage and ownCause tell whether the code gives the text in the place of the one of the table.
	ownMessage, ownCause bool
}

func TestEachCallOfNewHasTheArgumentsOfItsText(t *testing.T) {
	ids := idsByName(t)
	calls := 0
	for _, folder := range []string{"../../cmd", "../../internal"} {
		err := filepath.WalkDir(folder, func(path string, _ fs.DirEntry, err error) error {
			if err != nil || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
				return err
			}
			for _, call := range callsOfNew(t, path) {
				calls++
				if wrong := call.wrong(table[ids[call.id]]); wrong != "" {
					t.Errorf("%s: %s has %d arguments, and %s", call.at, call.id, call.args, wrong)
				}
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	if calls == 0 {
		t.Error("the code has no call of New")
	}
}

// A name in < > that gets no value appears as it is, and a value too many disappears.
func TestEachCallOfSayHasOneValueForEachNameOfItsText(t *testing.T) {
	calls := 0
	for _, folder := range []string{"../../cmd", "../../internal"} {
		err := filepath.WalkDir(folder, func(path string, _ fs.DirEntry, err error) error {
			if err != nil || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
				return err
			}
			set := token.NewFileSet()
			file, err := parser.ParseFile(set, path, nil, 0)
			ast.Inspect(file, func(n ast.Node) bool {
				call, ok := n.(*ast.CallExpr)
				if !ok || !isSay(call.Fun) {
					return true
				}
				calls++
				if text, ok := call.Args[0].(*ast.BasicLit); ok && holesIn(text.Value) != len(call.Args)-1 {
					t.Errorf("%s: %s has %d values", set.Position(call.Pos()), text.Value, len(call.Args)-1)
				}
				return true
			})
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	if calls == 0 {
		t.Error("the code has no call of Say")
	}
}

func isSay(e ast.Expr) bool {
	method, ok := e.(*ast.SelectorExpr)
	return nameIn(e) == "Say" || ok && nameIn(method.X) == "diagnostic" && method.Sel.Name == "Say"
}

func (c newCall) wrong(e entry) string {
	message, cause, all := holesIn(e.message), holesIn(e.message+e.cause), holesIn(e.message+e.cause+e.suggestion)
	switch {
	case c.args > all:
		return fmt.Sprintf("its texts take %d", all)
	case c.args < message && !c.ownMessage:
		return fmt.Sprintf("its message takes %d", message)
	case message < cause && c.args < cause && !c.ownCause && withoutCause[c.id] == "":
		return fmt.Sprintf("its message and its cause take %d", cause)
	}
	return ""
}

// holesIn counts the names in < >, each one once.
func holesIn(text string) int {
	names := namesIn(text)
	slices.Sort(names)
	return len(slices.Compact(names))
}

func idsByName(t *testing.T) map[string]ID {
	t.Helper()
	code, err := os.ReadFile("id.go")
	if err != nil {
		t.Fatal(err)
	}
	ids := map[string]ID{}
	for _, match := range regexp.MustCompile(`(\w+)\s+ID = "([^"]+)"`).FindAllStringSubmatch(string(code), -1) {
		ids[match[1]] = ID(match[2])
	}
	return ids
}

// callsOfNew leaves out a call whose ID is a variable, because the code alone does not tell its text.
func callsOfNew(t *testing.T, path string) []*newCall {
	t.Helper()
	set := token.NewFileSet()
	file, err := parser.ParseFile(set, path, nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	var all []*newCall
	for _, declaration := range file.Decls {
		calls := map[*ast.CallExpr]*newCall{}
		// changed has each text that the function gives to a variable, such as d.Message.
		changed := map[string]bool{}
		ast.Inspect(declaration, func(n ast.Node) bool {
			switch n := n.(type) {
			case *ast.AssignStmt:
				if text, ok := n.Lhs[0].(*ast.SelectorExpr); ok {
					changed[nameIn(text.X)+"."+text.Sel.Name] = true
				}
				if made, _, _ := startOf(n.Rhs[0]); made != nil {
					calls[made] = &newCall{value: nameIn(n.Lhs[0])}
				}
			case *ast.CallExpr:
				made, hasMessage, hasCause := startOf(n)
				if made == nil {
					if method, ok := n.Fun.(*ast.SelectorExpr); ok {
						changed[nameIn(method.X)+"."+method.Sel.Name] = true
					}
					return true
				}
				if calls[made] == nil {
					calls[made] = &newCall{}
				}
				call := calls[made]
				call.ownMessage, call.ownCause = call.ownMessage || hasMessage, call.ownCause || hasCause
				if id, ok := made.Args[0].(*ast.SelectorExpr); ok && nameIn(id.X) == "diagnostic" {
					call.id, call.at, call.args = id.Sel.Name, set.Position(made.Pos()), len(made.Args)-2
				}
			}
			return true
		})
		for _, call := range calls {
			call.ownMessage = call.ownMessage || changed[call.value+".Message"] || changed[call.value+".WithMessage"]
			call.ownCause = call.ownCause || changed[call.value+".Because"] || changed[call.value+".WithCause"]
			if call.id != "" {
				all = append(all, call)
			}
		}
	}
	return all
}

// startOf gives the New or the Make at the start of a chain such as New(…).Because(…).Suggest(…), or nil.
func startOf(e ast.Expr) (made *ast.CallExpr, hasMessage, hasCause bool) {
	for {
		call, ok := e.(*ast.CallExpr)
		if !ok {
			return nil, false, false
		}
		method, ok := call.Fun.(*ast.SelectorExpr)
		if !ok {
			return nil, false, false
		}
		if (method.Sel.Name == "New" || method.Sel.Name == "Make") && nameIn(method.X) == "diagnostic" {
			return call, hasMessage, hasCause
		}
		hasMessage = hasMessage || method.Sel.Name == "WithMessage"
		hasCause = hasCause || method.Sel.Name == "Because" || method.Sel.Name == "WithCause"
		e = method.X
	}
}

func nameIn(e ast.Expr) string {
	if name, ok := e.(*ast.Ident); ok {
		return name.Name
	}
	return ""
}
