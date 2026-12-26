package value

import "github.com/is-equal/dale/internal/diagnostic"

// Error is one error of the specification as data. The caller knows the names and the place,
// and writes the message.
type Error struct {
	ID      diagnostic.ID
	Got     diagnostic.Text // the value in the form that a message can show
	Detail  string          // the message of RE2, or the wrong letter of a pattern
	Options []string
	Item    int // the position in a list, from 1; 0 when the value is not an item
	Index   int64
	Size    int
}

func (e *Error) Error() string { return "value: " + string(e.ID) }

func failure(id diagnostic.ID, got Value) *Error { return &Error{ID: id, Got: got.Text()} }
