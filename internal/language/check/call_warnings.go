package check

import (
	"slices"
	"strings"

	"github.com/is-equal/dale/internal/diagnostic"
	"github.com/is-equal/dale/internal/language/syntax"
)

// slip is a call that does not pass the value with the name of its param.
type slip struct {
	name string
	// right is what to write to pass the value.
	right   string
	warning diagnostic.Problem
}

// toPass gives the value with the name of a param, written for a call. It is empty if there is none that the param takes
// for sure on this line.
func toPass(name string, param Type, st state) (written string, h holding) {
	h, exists := st.get(name)
	if !exists || h.missing != "" || h.nilBecause != "" {
		return "", h
	}
	typ := h.value.typ
	if typ.List != param.List || !typ.canBecome(param) || isWords(param.Kind) && !isWords(typ.Kind) {
		return "", h
	}
	if typ.List {
		return "${" + name + "...}", h
	}
	return "${" + name + "}", h
}

// warnDefault looks at a param that the call leaves out while the caller has a value with its name, because the person
// can think that dale passes it.
func (b *body) warnDefault(to callee, given map[string]syntax.Word, st state) {
	_, caller, _ := strings.Cut(b.scope, " ")
	for _, param := range to.params {
		name := param.Name.Name
		written, _ := toPass(name, b.written(param.Type), st)
		if _, isGiven := given[name]; isGiven || written == "" || param.Default == nil {
			continue
		}
		value, line := b.raw(param.Default.Place()), to.call+" "+name+"="
		right := line + written + to.rest
		d := diagnostic.New(diagnostic.WarnDefault, to.at, caller, name, to.name, value, line+value+to.rest, right)
		if !fitsInCall(param) {
			d = d.WithCause(diagnostic.Concat(diagnostic.Outside(to.name), diagnostic.Say(" uses its default, "), diagnostic.Outside(value)))
		}
		b.slips = append(b.slips, slip{name, right, d})
	}
}

// fitsInCall tells whether a default means the same after name= in a call. A name in it can be a param of the
// other task.
func fitsInCall(param *syntax.Param) bool {
	// A list and nil, the other defaults, have no form after name= in a call.
	//exhaustive:ignore
	switch value := param.Default.(type) {
	case *syntax.Number, *syntax.Version, *syntax.OptionWord, *syntax.YesNo:
		return true
	case *syntax.Name:
		return slices.ContainsFunc(param.Type.Options, func(option syntax.Name) bool { return option.Name == value.Name })
	case *syntax.Text:
		_, constant := joinParts(value.Parts)
		return constant && !value.Long
	}
	return false
}

// warnWord looks at image=image. Another word, as in app=web beside a value web, is almost always only text.
func (b *body) warnWord(name string, word syntax.Word, param Type, st state) {
	written, h := toPass(name, param, st)
	if plainWord(word) != name || written == "" || h.constant == name || !param.takes(word) || slices.Contains(param.Options, name) {
		return
	}
	b.slips = append(b.slips, slip{name, name + "=" + written, diagnostic.New(diagnostic.WarnWord, word.At, name).Suggest(written)})
}

// warnOptions looks at name=${target}, where target is a param with options that the other param does not take. The call
// stops only for the person who chooses one of them.
func (b *body) warnOptions(to callee, name string, word syntax.Word, param Type, st state) {
	given := onlyPart(word.Parts)
	if given == nil {
		return
	}
	h, exists := st.get(given.Name)
	if !exists || h.value.role != ParamValue || h.value.typ.List || h.value.typ.Kind != syntax.ChoiceType {
		return
	}
	options := h.value.typ.Options
	if h.only != nil {
		options = h.only
	}
	refused := slices.DeleteFunc(slices.Clone(options), itemOf(param).readsVariable)
	if len(refused) > 0 {
		b.report(diagnostic.New(diagnostic.WarnOptions, word.At, given.Name, choiceOf(refused...).options(), to.name, param.accepts(name)))
	}
}
