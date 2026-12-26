package syntax

import (
	"reflect"
	"regexp"
	"strings"
	"testing"

	"github.com/is-equal/dale/internal/diagnostic"
)

// FuzzEachLineIsInTheTreeOrNearAnError has the law of the parser: a line is a comment, a part of the tree, or in the
// same task as an error. Without it, dale runs a file without one of its lines and says that the file is right.
func FuzzEachLineIsInTheTreeOrNearAnError(f *testing.F) {
	for _, source := range examples(f) {
		f.Add(source)
	}
	for _, source := range []string{
		"\\", "\"\"\"", "task a {\n}}\n}", "x = ((((", "run ${", "/\\", "\ufeffx = '", "a\r\n\\\r\n\xff", "task a {\n  cd  \n}",
		"task a {\n  run b\n  print \"c\" + \"\"\"d\n  npm e\n  run f\n}\n",
		"task a {\n  if b and c or " + strings.Repeat("(", 120) + "\n  npm d\n}\n",
		"task a {\n  run b {\n    timeout 1m\n    on error {\n      return\n    }\n  }\n  c = yes\n}\n",
		"task a {\n  x = json {\n    b = \"\"\"\n      c\n    \"\"\"\n    d = nil\n  }\n}\n",
	} {
		f.Add(source)
	}
	f.Fuzz(func(t *testing.T, source string) { expectNoLostLine(t, source) })
}

func TestALineThatTheParserSkipsWithNoErrorIsADefectOfDale(t *testing.T) {
	source := "task a {\n  run b\n  npm c\n}\n"
	p := newParser("tasks.dale", source)
	p.pos = strings.Index(source, "  npm")
	p.skipStatement()
	p.reportLostLine()
	if len(p.diagnostics) != 1 || p.diagnostics[0].ID != diagnostic.UnknownStep || p.diagnostics[0].Place.Line != 3 {
		t.Errorf("want one unknown-step in line 3\n%s", texts(p.diagnostics, source))
	}
}

func expectNoLostLine(t *testing.T, source string) {
	t.Helper()
	file, problems := Parse("tasks.dale", source)
	for _, d := range problems {
		if text := d.Text(source); d.ID == diagnostic.UnknownStep {
			t.Errorf("no error explains a line that the parser did not read\n%s", text)
		}
	}
	read := linesRead{t: t, isWhole: len(problems) == 0, lines: map[int]bool{}}
	read.visit(reflect.ValueOf(*file))
	ends, goesOn := definitions(file), joinedLines(source)
	wrong := wrongParts(ends, goesOn, problems)
	isRead := false
	for i, line := range strings.Split(source, "\n") {
		isRead = isRead || read.lines[i+1] || nothing.MatchString(line) || wrong[partOf(ends, i+1)]
		if goesOn[i+1] {
			continue
		}
		if !isRead {
			t.Errorf("line %d disappeared: %q\n%s\n%s", i+1, line, source, texts(problems, source))
		}
		isRead = false
	}
}

var (
	// A } alone holds nothing.
	nothing = regexp.MustCompile(`^[ \t]*(}[ \t]*)?(#.*)?\r?$`)
	// A \ at the end of a line and a """ join lines. A wrong \ goes over the empty lines after it.
	joiner = regexp.MustCompile(`(?s)\\([ \t]*(#[^\n]*)?\r?\n)+|""".*?"""`)
)

// joinedLines gives the lines that go on in the next one.
func joinedLines(source string) map[int]bool {
	lines := map[int]bool{}
	for _, at := range joiner.FindAllStringIndex(source, -1) {
		first, last := strings.Count(source[:at[0]], "\n")+1, strings.Count(source[:at[1]], "\n")+1
		for line := first; line < last; line++ {
			lines[line] = true
		}
	}
	return lines
}

// linesRead collects the lines of all the pieces of a tree.
type linesRead struct {
	t *testing.T
	// isWhole tells whether the file has no error, so each piece must have its place.
	isWhole bool
	lines   map[int]bool
}

func (l linesRead) visit(v reflect.Value) {
	switch v.Kind() {
	case reflect.Interface, reflect.Pointer:
		if !v.IsNil() {
			l.visit(v.Elem())
		}
	case reflect.Slice:
		for i := range v.Len() {
			l.visit(v.Index(i))
		}
	case reflect.Struct:
		if at, ok := v.Interface().(diagnostic.Place); ok {
			l.lines[at.Line] = true
			return
		}
		if node := v.FieldByName("Node"); node.IsValid() {
			at := node.Interface().(Node).At
			if l.isWhole && at.Line == 0 {
				l.t.Errorf("a %s has no place", v.Type().Name())
			}
			if raw := v.FieldByName("Raw"); raw.IsValid() {
				for more := range strings.Count(raw.String(), "\n") {
					l.lines[at.Line+more+1] = true
				}
			}
		}
		for i := range v.NumField() {
			l.visit(v.Field(i))
		}
	}
}

// partOf gives the line where the task or the function of a line starts, or 0 for the top of the file.
func partOf(ends map[int]int, line int) int {
	part := 0
	for start, end := range ends {
		if start <= line && line <= end {
			part = max(part, start)
		}
	}
	return part
}

// definitions gives the last line of each task and function by its first one.
func definitions(file *File) map[int]int {
	ends := map[int]int{}
	for _, task := range file.Tasks {
		ends[task.At.Line] = max(ends[task.At.Line], task.Body.End.Line)
	}
	for _, function := range file.Functions {
		ends[function.At.Line] = max(ends[function.At.Line], function.Body.End.Line)
	}
	return ends
}

// wrongParts gives the parts of the file that have an error. The first and the last line of a task can also have an
// error of the top, such as one about the whole file.
func wrongParts(ends map[int]int, goesOn map[int]bool, problems []diagnostic.Problem) map[int]bool {
	wrong := map[int]bool{}
	for _, d := range problems {
		line := d.Place.Line
		wrong[partOf(ends, line)] = true
		for goesOn[line] {
			line++
		}
		part := partOf(ends, line)
		wrong[part] = true
		if line == part || line == ends[part] {
			wrong[0] = true
		}
	}
	return wrong
}
