package run

import (
	"go/ast"
	"go/build"
	"go/importer"
	"go/parser"
	"go/token"
	"go/types"
	"io"
	"maps"
	"os"
	"os/exec"
	"slices"
	"strings"
	"testing"
)

// waitsElsewhere has the functions outside wait.go that can wait, or that look at a channel, with the reason.
var waitsElsewhere = map[string]string{
	"Gate.Enter":          "the task has no step yet, and stop ends the wait",
	"Gate.repeat":         "it belongs to the gate, and Close ends it",
	"Gate.giveUp":         "it has a default, so it does not wait",
	"Gate.start":          "the channels have room, so it does not wait",
	"runner.requireGroup": "each task of the group ends by itself at a Ctrl-C",
}

// forgotten has the ways to write a wait that does not end at Ctrl-C. The test must see each of them.
const forgotten = `package run
import "time"
func (k *task) mistakeInATask() { <-k.ended }
func (s *scope) mistakeWithRange() { for range s.stop() {} }
func (s *scope) mistakeWithSleep() { time.Sleep(time.Hour) }
func (s *scope) mistakeWithSleepOfAnotherName() { pause := time.Sleep; pause(time.Hour) }
func (s *scope) mistakeWithSelect() { select {} }
func mistakeInAHelper(c chan struct{}) { c <- struct{}{} }
func (s *scope) mistakeWithAGroup() { var g interface{ Wait() }; g.Wait() }
`

func TestOnlyWaitGoWaits(t *testing.T) {
	found := waitsIn(t, forgotten)
	for name := range found {
		if waitsElsewhere[name] == "" && !strings.Contains(name, "mistake") {
			t.Errorf("%s waits (%s), and a Ctrl-C may not end it. Use wait of wait.go", name, found[name])
		}
	}
	for name := range waitsElsewhere {
		if found[name] == "" {
			t.Errorf("%s does not wait any more, so take it out of waitsElsewhere", name)
		}
	}
	for line := range strings.Lines(forgotten) {
		if name, _, ok := strings.Cut(line, "() {"); ok {
			name = name[strings.LastIndexAny(name, " .")+1:]
			if !slices.ContainsFunc(slices.Collect(maps.Keys(found)), func(f string) bool { return strings.HasSuffix(f, name) }) {
				t.Errorf("the test does not see %s", name)
			}
		}
	}
}

// waitsIn gives each function of the package that waits, except the ones of wait.go, with what waits in it.
func waitsIn(t *testing.T, extra string) map[string]string {
	t.Helper()
	pkg, err := build.ImportDir(".", 0)
	if err != nil {
		t.Fatal(err)
	}
	set := token.NewFileSet()
	added, err := parser.ParseFile(set, "extra.go", extra, 0)
	if err != nil {
		t.Fatal(err)
	}
	files := []*ast.File{added}
	for _, name := range pkg.GoFiles {
		file, err := parser.ParseFile(set, name, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		files = append(files, file)
	}
	info := &types.Info{Types: map[ast.Expr]types.TypeAndValue{}, Uses: map[*ast.Ident]types.Object{}}
	if _, err := (&types.Config{Importer: importer.ForCompiler(set, "gc", compiled(t))}).Check(pkg.Name, set, files, info); err != nil {
		t.Fatal(err)
	}
	found := map[string]string{}
	for _, file := range files {
		if set.Position(file.Pos()).Filename == "wait.go" {
			continue
		}
		for _, decl := range file.Decls {
			ast.Inspect(decl, func(n ast.Node) bool {
				if why := waitOf(info, n); why != "" {
					found[nameOf(decl)] = why
				}
				return true
			})
		}
	}
	return found
}

func waitOf(info *types.Info, n ast.Node) string {
	switch n := n.(type) {
	case *ast.UnaryExpr:
		if n.Op == token.ARROW {
			return "<-"
		}
	case *ast.SendStmt:
		return "<-"
	case *ast.SelectStmt:
		return "select"
	case *ast.RangeStmt:
		if _, ok := info.TypeOf(n.X).Underlying().(*types.Chan); ok {
			return "range over a channel"
		}
	case *ast.SelectorExpr:
		if f, ok := info.Uses[n.Sel].(*types.Func); ok && (f.Name() == "Wait" || f.FullName() == "time.Sleep") {
			return f.FullName()
		}
	}
	return ""
}

func nameOf(decl ast.Decl) string {
	f, ok := decl.(*ast.FuncDecl)
	if !ok {
		return "a variable"
	}
	if f.Recv == nil {
		return f.Name.Name
	}
	on := f.Recv.List[0].Type
	if star, ok := on.(*ast.StarExpr); ok {
		on = star.X
	}
	return types.ExprString(on) + "." + f.Name.Name
}

// compiled gives the types of the packages that this one imports, from the files that Go keeps of each build.
func compiled(t *testing.T) importer.Lookup {
	t.Helper()
	list, err := exec.Command("go", "list", "-export", "-deps", "-f", "{{if .Export}}{{.ImportPath}} {{.Export}}{{end}}", ".").Output()
	if err != nil {
		t.Fatal(err)
	}
	files := map[string]string{}
	for line := range strings.Lines(string(list)) {
		path, file, _ := strings.Cut(strings.TrimSpace(line), " ")
		files[path] = file
	}
	return func(path string) (io.ReadCloser, error) { return os.Open(files[path]) }
}
