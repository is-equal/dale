package jsondoc

import "fmt"

type Code int

const (
	BadPath      Code = iota + 1 // Reason, and Suggest when a fix is known
	NotJSON                      // Line, Column, Reason
	DuplicateKey                 // Line, Column, Name
	NoField                      // Path is the object, Name the field, Names those that exist
	Null                         // Path
	NullItem                     // Path
	NoPosition                   // Path, Count is the length of the list
	WrongKind                    // Path, Got, Want
	ChangeKind                   // Path, Got is the old kind, Want the new one
	CannotRead                   // Path, Value, Err: a where comparison cannot read a field
)

// Kind is the type of a JSON value.
type Kind byte

const (
	NullKind Kind = 'n'
	Bool     Kind = 't'
	String   Kind = '"'
	Number   Kind = '0'
	Object   Kind = '{'
	List     Kind = '['
)

// Error is a failure as data. The caller writes the text of the message.
type Error struct {
	Code    Code
	Line    int // 1-based
	Column  int // 1-based, in characters
	Path    string
	Name    string
	Names   []string
	Count   int
	Got     Kind
	Want    Kind
	Reason  string
	Suggest string
	Value   string // content of the document: hide it when the document is a secret
	Err     error
	InItem  bool // the failure is inside one item of a [] path
}

// Error leaves Value and Err out, because they can show a secret.
func (e *Error) Error() string {
	return fmt.Sprintf("jsondoc: code %d at %d:%d path %q name %q %s", e.Code, e.Line, e.Column, e.Path, e.Name, e.Reason)
}

// Missing says whether a default covers the failure: the value that the path asks for is not there.
func (e *Error) Missing() bool {
	return !e.InItem && (e.Code == NoField || e.Code == Null || e.Code == NoPosition)
}
