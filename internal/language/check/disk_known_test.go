package check_test

import (
	"os"
	"regexp"
	"testing"

	"github.com/is-equal/dale/internal/language/check"
	"github.com/is-equal/dale/internal/language/syntax"
)

// diskValues has each value that dale reads from a path.
var diskValues = map[syntax.Form]string{
	syntax.FileExists: `file "a" exists`, syntax.FileRead: `file "a" read`, syntax.FileSize: `file "a" size`, syntax.FileSHA256: `file "a" sha256`,
	syntax.FolderExists: `folder "a" exists`, syntax.FolderGlob: `folder "a" glob "*"`, syntax.FolderList: `folder "a" list`,
	syntax.ProgramExists: `program ./a exists`, syntax.ProgramPath: `program ./a path`,
}

// The walk that shows the plan and finds the questions does not enter the folder of an in. If one of these values were known
// before the run, that walk would read it from the wrong folder, so it has to enter the folder first.
func TestNoValueOfThePathInsideAnInIsKnownBeforeTheRun(t *testing.T) {
	code, err := os.ReadFile("../syntax/form.go")
	if err != nil {
		t.Fatal(err)
	}
	for _, match := range regexp.MustCompile(`= "((?:file|folder|program) \w+)"`).FindAllStringSubmatch(string(code), -1) {
		form := syntax.Form(match[1])
		if form != syntax.FormTemporaryFolder && !syntax.Changes(form) && diskValues[form] == "" {
			t.Errorf("%s is not in the table", form)
		}
	}
	for form, written := range diskValues {
		if !syntax.Arrived(form) {
			continue
		}
		file, problems := syntax.Parse("tasks.dale", "task a {\n  in \"web\" {\n    x = "+written+"\n    print x\n  }\n}\n")
		if len(problems) > 0 {
			t.Fatalf("%s: %v", form, problems)
		}
		project, _ := check.Check(file)
		line := file.Tasks[0].Body.Steps[0].(*syntax.In).Body.Steps[0].(*syntax.Assign)
		if project.Known(line.Value) {
			t.Errorf("%s is known before the run, and the walk of the plan reads it from the project folder", form)
		}
	}
}
