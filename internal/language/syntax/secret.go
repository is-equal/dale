package syntax

import (
	"cmp"
	"slices"
	"strings"

	"github.com/is-equal/dale/internal/diagnostic"
)

// IsWritten tells whether the file has the value itself, and it is not empty: a number, a version, an option, a text without
// ${ }, or a list, a choice, a calculation, a json { } or a text action with one of them. A yes or no tells no secret, and
// every other value has its content elsewhere. A tree with an error can miss a piece, which is no value.
func IsWritten(e Expr) bool {
	//exhaustive:ignore
	switch e := e.(type) {
	case *List:
		return e != nil && slices.ContainsFunc(e.Items, IsWritten)
	case *Conditional:
		return e != nil && (IsWritten(e.Then) || IsWritten(e.Else))
	case *Math:
		return e != nil && (IsWritten(e.Left) || IsWritten(e.Right))
	case *NewJSON:
		return e != nil && slices.ContainsFunc(e.Fields, func(f Field) bool {
			return IsWritten(f.Value) || f.Object != nil && IsWritten(f.Object)
		})
	case *Action:
		return e != nil && isWrittenAction(e)
	case *Number:
		return e != nil
	case *Version:
		return e != nil
	case *OptionWord:
		return e != nil
	case *Text:
		return e != nil && isFixed(e.Parts)
	}
	return false
}

// isWrittenAction tells whether the result of an action has a written text: text "abc" trim. The other arguments, as the
// texts of a replace or the filler of a pad, only compute the value, so they are no value. now takes only its forms, so
// another text is written.
func isWrittenAction(a *Action) bool {
	if a.Form == Now {
		text, isText := a.Argument.(*Text)
		return isText && IsWritten(text) && !slices.Contains([]string{`"utc"`, `"seconds"`, `"file"`}, text.Raw)
	}
	return strings.HasPrefix(string(a.Form), "text ") && IsWritten(a.Subject)
}

// IsWritten tells whether the word is a written value that is not empty, as abc or "abc", and not ${a} or pre${a}.
func (w Word) IsWritten() bool { return w.Spread == nil && isFixed(w.Parts) }

func isFixed(parts []Part) bool {
	empty := true
	for _, part := range parts {
		if part.Name != nil {
			return false
		}
		empty = empty && part.Text == ""
	}
	return !empty
}

// Value gives the word without the = at its start, as the value of "name =value".
func (w Word) Value() Word {
	if len(w.Parts) == 0 || w.Parts[0].Name != nil || w.Parts[0].Quoted || !strings.HasPrefix(w.Parts[0].Text, "=") {
		return w
	}
	first := w.Parts[0]
	first.Text, first.At = first.Text[1:], after(first.At, 1)
	value := Word{Node: Node{after(w.At, 1)}, Parts: slices.Clone(w.Parts), Spread: w.Spread, Raw: w.Raw[1:]}
	value.Parts[0] = first
	if first.Text == "" {
		value.Parts = value.Parts[1:]
	}
	return value
}

// Span is a piece of a file that can go over several lines, from its first character to its last one.
type Span struct{ First, Last diagnostic.Place }

// Has tells whether a place starts in a line of the span. Another statement in the same line, as in a block on one line,
// shows the line too.
func (s Span) Has(at diagnostic.Place) bool {
	return at.File == s.First.File && at.Line > 0 && at.Line >= s.First.Line && at.Line <= s.Last.Line
}

// WrittenSecret is a value that the file writes in a place where the declared types want a secret.
type WrittenSecret struct {
	// At is the place of the value, up to the end of its first line.
	At diagnostic.Place
	// Statement goes from the start of the statement to the end of the line of the value, and of each line that a \ joins.
	Statement Span
	// IsDefault tells whether the value is the default of a param or of a variable.
	IsDefault bool
	// IsLoose tells whether the value is a word of a call without the name of its param.
	IsLoose bool
}

// Problem is the only error of the statement of the secret. It shows no part of the line.
func (s WrittenSecret) Problem() diagnostic.Problem {
	d := diagnostic.New(diagnostic.BadDefault, s.At)
	if !s.IsDefault {
		d = d.WithMessage(diagnostic.Say("a secret has no written value"))
	}
	if s.IsLoose {
		d = d.Because("a call takes name=value, and a word without its name can be the secret")
	}
	return d.WithoutLine()
}

// WithSecrets gives the errors of the file, in its order, with the error of each written secret, also when the check did
// not run. The parser is the one place that decides a written secret, and its statement has no other error. Another
// error shows no part of its line if its statement touches a secret, because the parser could not read it.
func (f *File) WithSecrets(errors []diagnostic.Problem) []diagnostic.Problem {
	kept := slices.DeleteFunc(slices.Clone(errors), func(d diagnostic.Problem) bool {
		return f.secretAt(d.Place) >= 0
	})
	for i, d := range kept {
		kept[i] = f.withoutSecretLine(d)
	}
	for _, s := range f.Secrets {
		kept = append(kept, s.Problem())
	}
	slices.SortStableFunc(kept, func(a, b diagnostic.Problem) int {
		return cmp.Or(a.Place.Line-b.Place.Line, a.Place.Column-b.Place.Column)
	})
	return kept
}

// withoutSecretLine gives d without its line if its statement touches a secret.
func (f *File) withoutSecretLine(d diagnostic.Problem) diagnostic.Problem {
	if !f.touchesSecretAt(d.Place) {
		return d
	}
	return d.WithoutLine()
}

// Excerpt gives the file for the excerpt of a problem, with its hiding.
func (f *File) Excerpt() diagnostic.Source { return diagnostic.Source{Text: f.Source, Hide: f.Hide} }

// Hide gives the problem that dale shows in place of d: the error of the written secret that the parser found in its
// statement, or d. A mistake in the words of the file shows no line that touches a secret, also when only the plan finds
// it, after WithSecrets, as an env in a block. An error about a value is in a statement that the parser read, so the parser
// alone decides there, because the plain words of such a statement are no proof of a written value, as a pattern with
// ${TOKEN} that a value breaks.
func (f *File) Hide(d diagnostic.Problem) diagnostic.Problem {
	if i := f.secretAt(d.Place); i >= 0 {
		return f.Secrets[i].Problem()
	}
	if d.IsOfTheFile() {
		return f.withoutSecretLine(d)
	}
	return d
}

// secretAt gives the index of the written secret whose statement has the place, or -1.
func (f *File) secretAt(at diagnostic.Place) int {
	return slices.IndexFunc(f.Secrets, func(s WrittenSecret) bool { return s.Statement.Has(at) })
}
