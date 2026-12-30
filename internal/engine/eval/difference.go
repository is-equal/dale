package eval

import (
	"github.com/is-equal/dale/internal/language/syntax"
	"github.com/is-equal/dale/internal/language/value"
)

// Difference is a name whose value is not the one that a question asks for.
type Difference struct {
	Name        string
	Got, Wanted value.Value
}

// Difference explains the answer no of a question, if the cause can surprise a person: a value that is
// not the text of an is. The person or the computer chose a yes or no and a choice, and an is not, or an
// is with an empty text, mostly asks whether there is something to do.
func (f *Frame) Difference(q syntax.Question, over func() error) (Difference, bool) {
	// The answer no of another question is no surprise.
	//exhaustive:ignore
	switch q := q.(type) {
	case *syntax.Logic:
		return f.differenceIn(q, over)
	case *syntax.Comparison:
		return f.differenceOf(q, over)
	}
	return Difference{}, false
}

// differenceIn looks only at the part that decided an and, and at all the parts of an or.
func (f *Frame) differenceIn(q *syntax.Logic, over func() error) (Difference, bool) {
	for _, part := range q.Parts {
		yes, err := f.Question(part, over)
		if err != nil {
			return Difference{}, false
		}
		if yes {
			continue
		}
		found, ok := f.Difference(part, over)
		if ok || q.Op == "and" {
			return found, ok
		}
	}
	return Difference{}, false
}

func (f *Frame) differenceOf(q *syntax.Comparison, over func() error) (Difference, bool) {
	name, isName := q.Left.(*syntax.Name)
	if !isName || q.Op != "is" {
		return Difference{}, false
	}
	typ := f.world.Project.MeaningOf(name).Type
	if typ.List || typ.Kind == syntax.YesNoType || typ.Kind == syntax.ChoiceType {
		return Difference{}, false
	}
	got, err := f.Expr(q.Left, over)
	if err != nil {
		return Difference{}, false
	}
	wanted, err := f.Expr(q.Right, over)
	if err != nil || wanted.Reveal() == "" || value.Equal(got, wanted) {
		return Difference{}, false
	}
	// What stands next to a secret can be the secret, on each side of the sign. A got that is a secret shows its own name.
	if got.HasSecret() {
		wanted = value.NewWritten("***") // all of it, as in the plan, because a part that the file writes can be of the secret
	} else if wanted.HasSecret() {
		got = value.NewWritten("***")
	}
	return Difference{name.Name, got, wanted}, true
}
