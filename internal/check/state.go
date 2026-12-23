package check

import (
	"maps"

	"github.com/is-equal/dale/internal/diag"
	"github.com/is-equal/dale/internal/lang"
	"github.com/is-equal/dale/internal/syntax"
)

// value is a name that a file creates.
type value struct {
	name string
	role Role
	typ  Type
	at   diag.Place
	// fixed says why the value cannot change. It is empty if it can.
	fixed string
	// scope is the task or the function that has the name, or empty for the top of the files.
	scope string
	// guessed tells whether the value is hidden only because its name looks like a secret.
	guessed bool
}

// holding is what a value has at one point of the steps.
type holding struct {
	value *value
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

type state map[string]holding

// path is one way that the steps can take.
type path struct {
	state state
	ends  bool
	// when says when the steps take this path, such as "if watch is yes".
	when string
}

// merge joins the paths that can reach the next step. known tells whether the plan can choose the path.
func merge(known bool, paths ...path) (after state, ends bool) {
	var live []path
	for _, p := range paths {
		if !p.ends {
			live = append(live, p)
		}
	}
	if len(live) == 0 {
		return paths[0].state, true
	}
	after = state{}
	for _, p := range live {
		for name := range p.state {
			if _, done := after[name]; !done {
				after[name] = mergeName(name, live, known)
			}
		}
	}
	return after, false
}

func mergeName(name string, paths []path, known bool) holding {
	var with, without []path
	for _, p := range paths {
		if _, ok := p.state[name]; ok {
			with = append(with, p)
			continue
		}
		without = append(without, p)
	}
	result := with[0].state[name]
	differs := len(without) > 0
	for _, p := range with[1:] {
		other := p.state[name]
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
	kept := state{}
	for name := range before {
		kept[name] = s[name]
	}
	return kept
}

func (s state) copy() state { return maps.Clone(s) }

// assigned gives the place where each name first gets a value in the steps, and why it can be nil.
func assigned(steps []syntax.Step) (first map[string]diag.Place, nils map[string]string) {
	first, nils = map[string]diag.Place{}, map[string]string{}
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
	case lang.ListAdd:
		return true
	case lang.JSONSet, lang.JSONAdd, lang.JSONRemove:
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
	var present []*syntax.Block
	for _, block := range blocks {
		if block != nil {
			present = append(present, block)
		}
	}
	return present
}
