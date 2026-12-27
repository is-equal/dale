package check

import (
	"strconv"
	"strings"

	"github.com/is-equal/dale/internal/diagnostic"
	"github.com/is-equal/dale/internal/language/syntax"
)

// showsAfterFailure tells whether a value is the output of a program that dale shows if the program fails.
func (b *body) showsAfterFailure(e syntax.Expr) bool {
	if capture, ok := e.(*syntax.Capture); ok {
		return b.project.CallOf(&capture.Command) == nil
	}
	name, ok := e.(*syntax.Name)
	return ok && name.Name == "@output" && !b.here.output.failed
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
	name, from := h.output.Name, h.output.Value.Place()
	written := strings.TrimSpace(string(b.line(from)[from.Column-1:]))
	b.report(diagnostic.New(diagnostic.WarnLateSecret, name.At, name.Name, strconv.Itoa(given.At.Line)).
		WithNext(diagnostic.FromFile("write " + name.Name + ": secret = " + written)))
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
