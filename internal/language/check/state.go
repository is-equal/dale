package check

import (
	"iter"
	"maps"
	"slices"

	"github.com/is-equal/dale/internal/diagnostic"
	"github.com/is-equal/dale/internal/language/syntax"
)

// named is a name that a file creates.
type named struct {
	name string
	role Role
	typ  Type
	at   diagnostic.Place
	// decl is the line env NAME: type that created it, or nil.
	decl *syntax.EnvDecl
	// fixed says why the value cannot change. It is empty if it can.
	fixed string
	// scope is the task or the function that has the name, or empty for the top of the files.
	scope string
	// onlyYesNo is for a list that began with [] and gets only yes and no, and for the name of a for over it. The item is a
	// text, and a question can take it alone. No other name gets this mark, because it could also get a text.
	onlyYesNo bool
	// hasSecretType tells that the file declares the name as a secret. A name can also only hold one, as key in key = TOKEN.
	hasSecretType bool
	// first is the value of the line that created the name, or nil if a param or a variable has no default.
	first syntax.Expr
}

// onlyYesNo tells whether a value is a name with that mark.
func onlyYesNo(e syntax.Expr, st state) bool {
	name, ok := e.(*syntax.Name)
	if !ok {
		return false
	}
	h, exists := st.get(name.Name)
	return exists && h.value.onlyYesNo
}

// holding is what a value has at one point of the steps.
type holding struct {
	value *named
	// missing says when the name has no value. It is empty if it always has one.
	missing string
	// nilBecause says why the value can be nil here. It is empty if it cannot.
	nilBecause string
	known      bool
	// constant is the text of a version that the file writes, or empty.
	constant string
	// only has the options that a param can have here, after the questions about it. It is nil for all of them. A param
	// keeps its value, so no line makes it wrong.
	only []string
	// change is a new number after each change of the value.
	change int
	// output is the line that gave the output of a program to a text or to a variable, or nil.
	output *output
	// own tells whether the task itself gave a value to a variable of the top.
	own bool
}

// output is a line whose value is the output of a program.
type output struct {
	name syntax.Name
	// marked has the lines that make a secret of the same output.
	marked string
}

// state is what each name holds at one point of the steps. A block has its own state above the one before it, so
// that a block costs only the names that it changes.
type state struct {
	// own has the names that the steps of the block created or changed, also the ones of the top.
	own map[string]holding
	// under has the names from before the block. It is nil in the body itself. It does not change while a block
	// above it still has steps to check.
	under *state
	// depth is how many copies are between the state of the body and this one, also the ones that under skips.
	depth int
	// top has the other names. All the copies share it, because each block takes a copy, and the names of a
	// large file times its blocks would take the memory of the computer. It is nil in the top of the files.
	top *topNames
}

// topNames is the top of the files for one task or one function.
type topNames struct {
	holds map[string]holding
	// variables has the own copy of each variable of the environment that the task looked at, because the
	// task can change its type.
	variables map[string]*named
	isSecret  func(name string) bool
}

func (t *topNames) get(name string) (h holding, exists bool) {
	h, exists = t.holds[name]
	if !exists || h.value.role != EnvValue {
		return h, exists
	}
	if t.variables[name] == nil {
		own := *h.value
		own.typ.Secret = own.typ.Secret || t.isSecret(name)
		t.variables[name] = &own
	}
	h.value = t.variables[name]
	return h, true
}

func (s state) get(name string) (h holding, exists bool) {
	for at := &s; at != nil; at = at.under {
		if h, exists = at.own[name]; exists {
			return h, true
		}
	}
	if s.top == nil {
		return holding{}, false
	}
	return s.top.get(name)
}

// value is for a name that exists.
func (s state) value(name string) *named {
	h, _ := s.get(name)
	return h.value
}

func (s state) set(name string, h holding) { s.own[name] = h }

func (s state) names() []string {
	all := map[string]bool{}
	for at := &s; at != nil; at = at.under {
		for name := range at.own {
			all[name] = true
		}
	}
	if s.top != nil {
		for name := range s.top.holds {
			all[name] = true
		}
	}
	return slices.Sorted(maps.Keys(all))
}

// path is one way that the steps can take.
type path struct {
	state state
	ends  bool
	// when says when the steps take this path, such as "if watch is yes".
	when string
}

// merge puts in the state before the paths what is certain after them. Only the paths that can reach the next step
// count, or the first one if none can. known tells whether the plan can choose the path.
func (s state) merge(known bool, paths ...path) (after state, ends bool) {
	live := slices.DeleteFunc(slices.Clone(paths), func(p path) bool { return p.ends })
	if len(live) == 0 {
		live, ends = paths[:1], true
	}
	merged := map[string]holding{}
	for _, p := range live {
		for name := range p.state.changes(s) {
			if _, done := merged[name]; !done {
				merged[name] = mergeName(name, live, known)
			}
		}
	}
	maps.Copy(s.own, merged)
	return s, ends
}

// changes gives the names that got something new after an earlier state. A name can come more than once.
func (s state) changes(before state) iter.Seq[string] {
	return func(yield func(string) bool) {
		for at := &s; at != nil && at.depth > before.depth; at = at.under {
			for name := range at.own {
				if !yield(name) {
					return
				}
			}
		}
	}
}

func mergeName(name string, paths []path, known bool) holding {
	var with, without []path
	for _, p := range paths {
		if _, ok := p.state.get(name); ok {
			with = append(with, p)
			continue
		}
		without = append(without, p)
	}
	result, _ := with[0].state.get(name)
	differs := len(without) > 0
	for _, p := range with[1:] {
		other, _ := p.state.get(name)
		differs = differs || other.change != result.change
		result = join(result, other)
	}
	result.known = result.known && (known || !differs)
	if len(without) > 0 && result.missing == "" {
		result.missing = whenMissing(name, with, without)
	}
	return result
}

func join(a, b holding) holding {
	if a.missing == "" {
		a.missing = b.missing
	}
	if a.nilBecause == "" {
		a.nilBecause = b.nilBecause
	}
	if a.constant != b.constant {
		a.constant = ""
	}
	if a.output != b.output {
		a.output = nil
	}
	a.only = eitherOption(a.only, b.only)
	a.known, a.own = a.known && b.known, a.own && b.own
	a.change = max(a.change, b.change)
	if a.value == b.value {
		return a
	}
	typ, same := unify(a.value.typ, b.value.typ)
	if !same {
		a.missing = "each side gives " + a.value.name + " another type"
		return a
	}
	joined := *a.value
	joined.typ, joined.onlyYesNo = typ, false
	a.value = &joined
	return a
}

func eitherOption(a, b []string) []string {
	if a == nil || b == nil {
		return nil
	}
	return bothOptions(a, b)
}

// narrow keeps what the answer of "name is option" says about a choice. options has all of its type.
func narrow(name, option string, options []string, is, isNot state) {
	h, exists := is.get(name)
	if !exists {
		return
	}
	if h.only != nil {
		options = h.only
	}
	h.only = []string{option}
	is.set(name, h)
	h.only = slices.DeleteFunc(slices.Clone(options), func(other string) bool { return other == option })
	isNot.set(name, h)
}

// afterAny gives a copy with the options that each name can have after one of several ways, such as the parts of an or.
func (s state) afterAny(ways []state) state {
	after := s.copy()
	for name := range ways[0].changes(s) {
		h, exists := s.get(name)
		if !exists {
			continue
		}
		h.only = []string{}
		for _, way := range ways {
			other, _ := way.get(name)
			h.only = eitherOption(h.only, other.only)
		}
		after.set(name, h)
	}
	return after
}

func whenMissing(name string, with, without []path) string {
	const next = ". Give it one before that block"
	if len(with) == 1 && with[0].when != "" {
		return name + " gets a value only " + with[0].when + next
	}
	return name + " gets no value " + without[0].when + next
}

// only keeps the names that existed before a block.
func (s state) only(before state) state {
	kept := before.copy()
	for name := range s.changes(before) {
		if _, existed := before.get(name); existed {
			h, _ := s.get(name)
			kept.set(name, h)
		}
	}
	return kept
}

// copy gives a state whose changes do not reach the first one.
func (s state) copy() state {
	copied := state{own: map[string]holding{}, under: &s, depth: s.depth + 1, top: s.top}
	// Skip an empty state, because a long line of else if gives one for each.
	if len(s.own) == 0 {
		copied.under = s.under
	}
	return copied
}

// firstValue is the first line that gives a value to a name.
type firstValue struct {
	at diagnostic.Place
	// opener and end are the first and the last line of the block that has the name. They are 0 in the body itself.
	opener, end int
	// onlyAdds tells whether the lines only add to a list, which must already exist.
	onlyAdds bool
}

// assigned gives the first value of each name in the steps, and why the name can be nil.
func assigned(steps []syntax.Step) (first map[string]firstValue, nils map[string]string) {
	first, nils = map[string]firstValue{}, map[string]string{}
	var look func(steps []syntax.Step, opener, end int)
	look = func(steps []syntax.Step, opener, end int) {
		for _, step := range steps {
			if changed := syntax.Changed(step); changed != nil {
				_, adds := step.(*syntax.Action)
				value := firstValue{step.Place(), opener, end, adds}
				if loop, isFor := step.(*syntax.For); isFor { // its name exists only in its own block
					value.opener, value.end = value.at.Line, loop.Body.End.Line
				}
				if before, seen := first[changed.Name]; !seen || before.onlyAdds && !adds {
					first[changed.Name] = value
				}
				if s, ok := step.(*syntax.Assign); ok && nilReason(s.Value) != "" {
					nils[changed.Name] = nilReason(s.Value)
				}
			}
			for _, block := range syntax.Blocks(step) {
				look(block.Steps, block.At.Line, block.End.Line)
			}
		}
	}
	look(steps, 0, 0)
	return first, nils
}

// walk visits the steps and the steps of their blocks, in the order of the text.
func walk(steps []syntax.Step, visit func(syntax.Step)) {
	for _, step := range steps {
		visit(step)
		for _, block := range syntax.Blocks(step) {
			walk(block.Steps, visit)
		}
	}
}
