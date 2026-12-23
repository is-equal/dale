package jsondoc

import (
	"fmt"
	"slices"
	"unicode/utf8"
)

type Code int

const (
	BadPath      Code = iota + 1 // Reason, and Suggest when a fix is known
	NotJSON                      // Reason
	DuplicateKey                 // Name
	NoField                      // Path is the object, Name the field, Names and Closest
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
	Line    int // 1-based, 0 when there is no place in the document
	Column  int // 1-based, in characters
	Path    string
	Name    string
	Names   []string
	Closest string
	Count   int
	Got     Kind
	Want    Kind
	Reason  string
	Suggest string
	Value   string // content of the document: hide it when the document is a secret
	Err     error
	InItem  bool // the failure is inside one item of a [] path
}

// Error never shows a value of the document, so that it is safe in a log.
func (e *Error) Error() string {
	return fmt.Sprintf("jsondoc: code %d at %d:%d path %q name %q %s", e.Code, e.Line, e.Column, e.Path, e.Name, e.Reason)
}

// Missing says whether an else covers the failure: the value that the path asks for is not there.
func (e *Error) Missing() bool {
	return !e.InItem && (e.Code == NoField || e.Code == Null || e.Code == NoPosition)
}

// lineStarts gives the offset of the first byte of each line.
func lineStarts(src []byte) []int {
	starts := []int{0}
	for i, c := range src {
		if c == '\n' {
			starts = append(starts, i+1)
		}
	}
	return starts
}

// place gives the 1-based line and column, in characters, of an offset.
func place(src []byte, starts []int, offset int) (line, column int) {
	offset = min(offset, len(src))
	line, found := slices.BinarySearch(starts, offset)
	if found {
		line++
	}
	return line, utf8.RuneCount(src[starts[line-1]:offset]) + 1
}

// closest gives the name that is most likely a typing mistake for want, or "".
func closest(want string, names []string) string {
	best, bestDistance := "", max(1, min(2, len(want)/3))+1
	for _, name := range names {
		if d := distance(want, name); d < bestDistance {
			best, bestDistance = name, d
		}
	}
	return best
}

// distance counts insertions, deletions, replacements and swaps of two neighbors.
func distance(a, b string) int {
	x, y := []rune(a), []rune(b)
	// A long name is never a typing mistake worth a quadratic cost.
	if len(x) > 100 || len(y) > 100 {
		return 100
	}
	var before, previous []int
	row := make([]int, len(y)+1)
	for j := range row {
		row[j] = j
	}
	for i := 1; i <= len(x); i++ {
		before, previous, row = previous, row, slices.Clone(row)
		row[0] = i
		for j := 1; j <= len(y); j++ {
			cost := 1
			if x[i-1] == y[j-1] {
				cost = 0
			}
			row[j] = min(previous[j]+1, row[j-1]+1, previous[j-1]+cost)
			if i > 1 && j > 1 && x[i-1] == y[j-2] && x[i-2] == y[j-1] {
				row[j] = min(row[j], before[j-2]+1)
			}
		}
	}
	return row[len(y)]
}
