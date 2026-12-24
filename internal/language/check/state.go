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
	// fixed says why the value cannot change. It is empty if it can.
	fixed string
	// scope is the task or the function that has the name, or empty for the top of the files.
	scope string
	// guessed tells whether the value is hidden only because its name looks like a secret.
	guessed bool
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
	// change is a new number after each change of the value.
	change int
	// own tells whether the task itself gave a value to a variable of the top.
	own bool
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
	joined.typ = typ
	a.value = &joined
	return a
}

func whenMissing(name string, with, without []path) string {
	if len(with) == 1 && with[0].when != "" {
		return name + " gets a value only " + with[0].when
	}
	return name + " gets no value " + without[0].when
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

// assigned gives the place where each name first gets a value in the steps, and why it can be nil.
func assigned(steps []syntax.Step) (first map[string]diagnostic.Place, nils map[string]string) {
	first, nils = map[string]diagnostic.Place{}, map[string]string{}
	walk(steps, func(step syntax.Step) {
		name, reason := "", ""
		switch s := step.(type) {
		case *syntax.Assign:
			name, reason = s.Name.Name, nilReason(s.Value)
		case *syntax.EnvSet:
			name = s.Name.Name
		case *syntax.For:
			name = s.Name.Name
		case *syntax.Action:
			if subject, ok := s.Subject.(*syntax.Name); ok && changesSubject(s) {
				name = subject.Name
			}
		}
		if name == "" {
			return
		}
		if _, seen := first[name]; !seen {
			first[name] = step.Place()
		}
		if reason != "" {
			nils[name] = reason
		}
	})
	return first, nils
}

// changesSubject tells whether an action changes a value of the task, as list NAME add does.
func changesSubject(a *syntax.Action) bool {
	switch a.Form {
	case syntax.ListAdd:
		return true
	case syntax.JSONSet, syntax.JSONAdd, syntax.JSONRemove:
		return !a.FromFile
	}
	return false
}

// walk visits the steps and the steps of their blocks, in the order of the text.
func walk(steps []syntax.Step, visit func(syntax.Step)) {
	for _, step := range steps {
		visit(step)
		for _, block := range blocksOf(step) {
			walk(block.Steps, visit)
		}
	}
}

func blocksOf(step syntax.Step) []*syntax.Block {
	var blocks []*syntax.Block
	switch s := step.(type) {
	case *syntax.Run:
		blocks = []*syntax.Block{s.OnError, s.Then}
	case *syntax.In:
		blocks = []*syntax.Block{&s.Body}
	case *syntax.Check:
		blocks = []*syntax.Block{s.OnError}
	case *syntax.If:
		for i := range s.Branches {
			blocks = append(blocks, &s.Branches[i].Body)
		}
		blocks = append(blocks, s.Else)
	case *syntax.For:
		blocks = []*syntax.Block{&s.Body}
	case *syntax.OnExit:
		blocks = []*syntax.Block{&s.Body}
	}
	return slices.DeleteFunc(blocks, func(block *syntax.Block) bool { return block == nil })
}
