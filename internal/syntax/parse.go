package syntax

import "github.com/is-equal/dale/internal/diag"

// Parse reads the text of a file. The diagnostics are in the order of the file, and a file with one of them
// must not run. The tree always exists and has what the parser understood. path is the name that the errors
// show, such as tasks.dale.
func Parse(path, source string) (*File, []diag.Diagnostic) {
	return &File{Path: path, Source: source}, nil
}
