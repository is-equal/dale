package check

import (
	"slices"
	"strconv"
	"strings"

	"github.com/is-equal/dale/internal/diagnostic"
	"github.com/is-equal/dale/internal/language/syntax"
)

// secretWords is only for a warning. Only the type secret hides a value, because no list of names is complete:
// DATABASE_URL has a password too.
var secretWords = []string{"TOKEN", "SECRET", "PASSWORD", "KEY"}

// secretWord gives the word that makes a name look like the one of a secret, or nothing.
func secretWord(name string) string {
	words := strings.Split(strings.ToUpper(name), "_")
	for _, word := range secretWords {
		if slices.Contains(words, word) {
			return word
		}
	}
	return ""
}

// warnSecretName is for a text whose name looks like a secret. lines is what the file can have instead. It is empty if the
// line needs no warning. A name has one warning, at the first line that needs it.
func (b *body) warnSecretName(name syntax.Name, typ Type, lines string) {
	word := secretWord(name.Name)
	if word == "" || lines == "" || typ.Kind != syntax.TextType || typ.List || typ.Secret || b.warned[name.Name] {
		return
	}
	b.warned[name.Name] = true
	b.report(diagnostic.New(diagnostic.WarnSecret, name.At, name.Name, word).
		WithNext(diagnostic.FromFile("if nobody may see it, write " + lines)))
}

// linesForSecret gives the lines that make a secret of what a program or the pipe gives to a name. It is empty for another
// value.
func (b *body) linesForSecret(name syntax.Name, value syntax.Expr, st state, isVariable bool) string {
	if given := onlyName(value); given != nil {
		h, _ := st.get(given.Name)
		if h.output != nil && secretWord(given.Name) == "" { // the other names already have a warning in their own line
			return b.secretLine(h.output.Name.Name, h.output.Value)
		}
	}
	if !ComesFromOutside(value) && !isOutput(value) { // the run never asks about @output
		return ""
	}
	if !isVariable {
		return b.secretLine(name.Name, value)
	}
	// env NAME: secret takes no program, so a name holds the output first.
	holder := b.holderOf(name.Name, st)
	return b.secretLine(holder, value) + "\nand after it env " + name.Name + " = " + holder
}

// secretLine gives the first line of name = value with the type secret. The value goes to the end of its line.
func (b *body) secretLine(name string, value syntax.Expr) string {
	from := value.Place()
	return name + ": secret = " + strings.TrimSpace(string(b.line(from)[from.Column-1:]))
}

func isOutput(e syntax.Expr) bool {
	name, ok := e.(*syntax.Name)
	return ok && name.Name == "@output"
}

// showsAfterFailure tells whether a value is the output of a program that dale shows if the program fails.
func (b *body) showsAfterFailure(e syntax.Expr) bool {
	if capture, ok := e.(*syntax.Capture); ok {
		return b.project.CallOf(&capture.Command) == nil
	}
	return isOutput(e) && !b.here.output.failed
}

// warnLateSecret is for a secret that gets a name with the output of a program. It sees only the name itself, because a
// warning can miss a case. What dale really hides never depends on it.
func (b *body) warnLateSecret(given *syntax.Name, st state, isSecret bool) {
	if given == nil || !isSecret {
		return
	}
	h, exists := st.get(given.Name)
	if !exists || h.output == nil || h.value.typ.Secret {
		return
	}
	name := h.output.Name
	b.report(diagnostic.New(diagnostic.WarnLateSecret, name.At, name.Name, strconv.Itoa(given.At.Line)).
		WithNext(diagnostic.FromFile("write " + b.secretLine(name.Name, h.output.Value))))
}

// onlyName gives the name of a value that is nothing else, also as "${name}", or nil.
func onlyName(e syntax.Expr) *syntax.Name {
	if name, ok := e.(*syntax.Name); ok {
		return name
	}
	if text, ok := e.(*syntax.Text); ok {
		return onlyPart(text.Parts)
	}
	return nil
}

func onlyPart(parts []syntax.Part) *syntax.Name {
	if len(parts) != 1 {
		return nil
	}
	return parts[0].Name
}
