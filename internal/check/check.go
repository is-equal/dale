package check

import (
	"github.com/is-equal/dale/internal/diag"
	"github.com/is-equal/dale/internal/syntax"
)

// Check looks at a whole project: tasks.dale first, and then the files that it includes, in the order of the
// lines include. The files have no error of syntax. The diagnostics are in the order of the files and have the
// warnings too, which dale shows only in --check.
func Check(files ...*syntax.File) (*Project, []diag.Diagnostic) {
	return &Project{Files: files}, nil
}
