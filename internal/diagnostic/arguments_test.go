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
	"EmptyBlock": "only an empty on error has more to say",
	"WarnSystem": "no system that dale knows has a close name",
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

// ownWords has the functions whose result is a word of a fixed table of dale, with the place where the test author read it.
// An own hole, which a line that names a secret still shows, takes only a constant, such a call, or a value made of them.
var ownWords = map[string]string{
	"familyWord":  "a key of the table of the starters, syntax/action.go",
	"familyOf":    "a value of the table verbFamily, or a constant, syntax/value.go",
	"grammarWord": "a word of the table of the starters or of a fixed map, syntax/value.go",
	"roleName":    "a constant for each role, check/names.go",
	"Name":        "Form.Name: a form of the table of the forms, or its family, syntax/form.go",
	"String":      "syntax.LanguageVersion.String and check.Type.String: a fixed table of versions and of types",
	"ReadyValues": "the names of the table of the ready values, syntax/names.go",
	"codePoint":   "the code of one character, the exception of docs/language.md, section 2.5, item 10",
}

// The test follows a parameter that reaches an own hole to each caller of its function, and a variable to each of its
// values, so that a text of the file fails it also when it passes through other functions.
func TestEachOwnHoleGetsOnlyWordsOfDale(t *testing.T) {
	c := ownCheck{code: readCode(t), ids: idsByName(t), sinks: map[string]map[int]string{}}
	for c.changed = true; c.changed; {
		c.changed = false
		c.pass(nil)
	}
	holes := 0
	c.pass(func(at token.Position, hole, callee, given string) {
		holes++
		if given != "" {
			t.Errorf("%s: %s of %s gets %s, and a line that names a secret shows it. Give a constant, or a call of a function "+
				"of ownWords that gives only words of a fixed table of dale", at, hole, callee, given)
		}
	})
	if holes == 0 {
		t.Error("the code has no own hole")
	}
}

type ownCheck struct {
	code    goCode
	ids     map[string]ID
	sinks   map[string]map[int]string // the key of a function, and the label of each parameter that reaches an own hole
	changed bool
}

type goCode struct {
	consts   map[string]map[string]bool // the constants of each folder
	tables   map[string]map[string]bool // the package variables of each folder that are a literal of literals
	funcs    []*goFunc
	closures map[*ast.FuncLit]bool
}

type goFunc struct {
	key, dir string
	params   []string
	body     ast.Node
	outer    *goFunc
	// closures has the key of each function literal that the body gives to a name.
	closures map[string]string
	file     *goFile
}

type goFile struct {
	set     *token.FileSet
	src     []byte
	imports map[string]string // the name of an import of this module, and its folder
}

func readCode(t *testing.T) goCode {
	t.Helper()
	code := goCode{consts: map[string]map[string]bool{}, tables: map[string]map[string]bool{}, closures: map[*ast.FuncLit]bool{}}
	for _, folder := range []string{"../../cmd", "../../internal"} {
		err := filepath.WalkDir(folder, func(path string, _ fs.DirEntry, err error) error {
			if err != nil || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
				return err
			}
			return code.add(path)
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	return code
}

func (c *goCode) add(path string) error {
	src, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	f := &goFile{set: token.NewFileSet(), src: src, imports: map[string]string{}}
	file, err := parser.ParseFile(f.set, path, src, 0)
	if err != nil {
		return err
	}
	dir := filepath.Dir(path)
	for _, imported := range file.Imports {
		if inner, ok := strings.CutPrefix(strings.Trim(imported.Path.Value, `"`), "github.com/is-equal/dale/"); ok {
			f.imports[filepath.Base(inner)] = filepath.Join("../..", inner)
		}
	}
	for _, declaration := range file.Decls {
		switch d := declaration.(type) {
		case *ast.GenDecl:
			c.addValues(dir, d)
		case *ast.FuncDecl:
			if d.Body != nil {
				key := dir + ".func." + d.Name.Name
				if d.Recv != nil {
					key = dir + ".method." + d.Name.Name
				}
				c.addFunc(&goFunc{key: key, dir: dir, params: paramsOf(d.Type), body: d.Body, file: f})
			}
		default:
		}
	}
	return nil
}

func (c *goCode) addValues(dir string, d *ast.GenDecl) {
	for _, spec := range d.Specs {
		value, ok := spec.(*ast.ValueSpec)
		if !ok {
			continue
		}
		for i, name := range value.Names {
			if d.Tok == token.CONST {
				add(c.consts, dir, name.Name)
			}
			if d.Tok == token.VAR && i < len(value.Values) && isLiteralTable(value.Values[i]) {
				add(c.tables, dir, name.Name)
			}
		}
	}
}

func add(sets map[string]map[string]bool, dir, name string) {
	if sets[dir] == nil {
		sets[dir] = map[string]bool{}
	}
	sets[dir][name] = true
}

// addFunc adds the function and each function literal that its body gives to a name, as in add := func(…) {…}.
func (c *goCode) addFunc(f *goFunc) {
	c.funcs = append(c.funcs, f)
	f.closures = map[string]string{}
	ast.Inspect(f.body, func(n ast.Node) bool {
		assign, ok := n.(*ast.AssignStmt)
		if !ok || len(assign.Lhs) != 1 || len(assign.Rhs) != 1 {
			return true
		}
		literal, isLiteral := assign.Rhs[0].(*ast.FuncLit)
		if name := nameIn(assign.Lhs[0]); isLiteral && name != "" {
			f.closures[name] = f.key + "/" + name
			c.closures[literal] = true
			c.funcs = append(c.funcs, &goFunc{key: f.closures[name], dir: f.dir, params: paramsOf(literal.Type), body: literal.Body, outer: f, file: f.file})
		}
		return true
	})
}

func paramsOf(signature *ast.FuncType) []string {
	var params []string
	for _, field := range signature.Params.List {
		for _, name := range field.Names {
			params = append(params, name.Name)
		}
		if len(field.Names) == 0 {
			params = append(params, "_")
		}
	}
	return params
}

// isLiteralTable tells whether a value is a composite literal whose values are all literals, such as a fixed map.
func isLiteralTable(e ast.Expr) bool {
	table, ok := e.(*ast.CompositeLit)
	if !ok {
		return false
	}
	for _, element := range table.Elts {
		if pair, isPair := element.(*ast.KeyValueExpr); isPair {
			element = pair.Value
		}
		if literal, isLiteral := element.(*ast.BasicLit); !isLiteral || literal.Kind != token.STRING {
			return false
		}
	}
	return true
}

// pass checks each own hole once. report gets each one, with the piece of code that it gets if that piece is not own.
func (c *ownCheck) pass(report func(at token.Position, hole, callee, given string)) {
	for _, f := range c.code.funcs {
		ast.Inspect(f.body, func(n ast.Node) bool {
			if literal, ok := n.(*ast.FuncLit); ok && c.code.closures[literal] {
				return false
			}
			call, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}
			callee, holes := c.holesOf(f, call)
			for at, hole := range holes {
				if at >= len(call.Args) {
					continue
				}
				given := ""
				if !c.isOwn(f, call.Args[at], map[string]bool{}) {
					given = string(f.file.src[f.file.set.Position(call.Args[at].Pos()).Offset:f.file.set.Position(call.Args[at].End()).Offset])
				}
				if report != nil {
					report(f.file.set.Position(call.Args[at].Pos()), hole, callee, given)
				}
			}
			return true
		})
	}
}

// holesOf gives the name of the called function and the own holes of its arguments, by position.
func (c *ownCheck) holesOf(f *goFunc, call *ast.CallExpr) (string, map[int]string) {
	key, name := c.calleeOf(f, call.Fun)
	inDiagnostic := strings.HasSuffix(f.dir, filepath.Join("internal", "diagnostic"))
	switch {
	case key == "diagnostic.Early" || inDiagnostic && key == f.dir+".func.Early":
		return name, map[int]string{1: "<word>", 2: "<version>"}
	case key == "diagnostic.New" || inDiagnostic && key == f.dir+".func.New":
		return name, c.holesOfNew(call)
	}
	return name, c.sinks[key]
}

func (c *ownCheck) holesOfNew(call *ast.CallExpr) map[int]string {
	if len(call.Args) == 0 {
		return nil
	}
	name := nameIn(call.Args[0])
	if selector, ok := call.Args[0].(*ast.SelectorExpr); ok && nameIn(selector.X) == "diagnostic" {
		name = selector.Sel.Name
	}
	id := c.ids[name]
	holes := map[int]string{}
	for i, hole := range namesIn(table[id].template()) {
		if slices.Contains(ownHoles[id], hole) {
			holes[i+2] = "<" + hole + ">"
		}
	}
	return holes
}

// calleeOf gives the key of a called function, as goFunc has it, and its name. A call of another package of the code has
// the folder of the package. A method has the folder of the caller and no type, because the test does not know the type.
func (c *ownCheck) calleeOf(f *goFunc, fun ast.Expr) (key, name string) {
	switch fun := fun.(type) {
	case *ast.Ident:
		for g := f; g != nil; g = g.outer {
			if key, ok := g.closures[fun.Name]; ok {
				return key, fun.Name
			}
		}
		return f.dir + ".func." + fun.Name, fun.Name
	case *ast.SelectorExpr:
		packageName := nameIn(fun.X)
		if packageName == "diagnostic" {
			return "diagnostic." + fun.Sel.Name, "diagnostic." + fun.Sel.Name
		}
		if dir, ok := f.file.imports[packageName]; ok {
			return dir + ".func." + fun.Sel.Name, packageName + "." + fun.Sel.Name
		}
		return f.dir + ".method." + fun.Sel.Name, packageName + "." + fun.Sel.Name
	default:
		return "", ""
	}
}

// isOwn tells whether a piece of code gives only words of dale. A parameter becomes an own hole of its function, so that the
// next pass checks each caller.
func (c *ownCheck) isOwn(f *goFunc, e ast.Expr, seen map[string]bool) bool {
	switch e := e.(type) {
	case *ast.BasicLit:
		return e.Kind == token.STRING
	case *ast.ParenExpr:
		return c.isOwn(f, e.X, seen)
	case *ast.BinaryExpr:
		return e.Op == token.ADD && c.isOwn(f, e.X, seen) && c.isOwn(f, e.Y, seen)
	case *ast.CallExpr:
		return c.isOwnCall(f, e, seen)
	case *ast.IndexExpr:
		if table := nameIn(e.X); table != "" && c.code.tables[f.dir][table] {
			return true
		}
		return isLiteralTable(e.X) || c.isOwn(f, e.X, seen)
	case *ast.SelectorExpr:
		dir, ok := f.file.imports[nameIn(e.X)]
		return ok && c.code.consts[dir][e.Sel.Name]
	case *ast.Ident:
		return c.isOwnName(f, e.Name, seen)
	default:
		return false
	}
}

func (c *ownCheck) isOwnCall(f *goFunc, call *ast.CallExpr, seen map[string]bool) bool {
	_, name := c.calleeOf(f, call.Fun)
	if ownWords[name[strings.LastIndex(name, ".")+1:]] != "" {
		return true
	}
	args := call.Args
	switch name {
	case "fmt.Sprintf":
		if len(args) == 0 || !c.isOwn(f, args[0], seen) {
			return false
		}
	case "cmp.Or":
	default:
		return false
	}
	for _, arg := range args {
		if !c.isOwn(f, arg, seen) {
			return false
		}
	}
	return true
}

// isOwnName follows a name to the parameter, the values or the constant that it is.
func (c *ownCheck) isOwnName(f *goFunc, name string, seen map[string]bool) bool {
	if seen[f.key+" "+name] {
		return true
	}
	seen[f.key+" "+name] = true
	isParam := false
	for g := f; g != nil && !isParam; g = g.outer {
		if at := slices.Index(g.params, name); at >= 0 {
			isParam = true
			c.addSink(g.key, at, name)
		}
	}
	values, known := givenTo(f, name)
	if !known {
		return false
	}
	for _, value := range values {
		if !c.isOwn(f, value, seen) {
			return false
		}
	}
	return isParam || len(values) > 0 || c.code.consts[f.dir][name]
}

func (c *ownCheck) addSink(key string, at int, param string) {
	if c.sinks[key] == nil {
		c.sinks[key] = map[int]string{}
	}
	if _, exists := c.sinks[key][at]; !exists {
		c.sinks[key][at], c.changed = "the parameter "+param, true
	}
}

// givenTo gives each value that the body of the function, or of a function around it, gives to a name. known is false if
// one of them comes from a range or from a call with several results.
func givenTo(f *goFunc, name string) (values []ast.Expr, known bool) {
	known = true
	for g := f; g != nil; g = g.outer {
		ast.Inspect(g.body, func(n ast.Node) bool {
			switch n := n.(type) {
			case *ast.AssignStmt:
				for i, left := range n.Lhs {
					if nameIn(left) != name {
						continue
					}
					if len(n.Lhs) != len(n.Rhs) || n.Tok != token.DEFINE && n.Tok != token.ASSIGN {
						known = false
						continue
					}
					values = append(values, n.Rhs[i])
				}
			case *ast.ValueSpec:
				for i, declared := range n.Names {
					if declared.Name == name && i < len(n.Values) {
						values = append(values, n.Values[i])
					}
				}
			case *ast.RangeStmt:
				known = known && nameIn(n.Key) != name && nameIn(n.Value) != name
			default:
			}
			return true
		})
	}
	return values, known
}
