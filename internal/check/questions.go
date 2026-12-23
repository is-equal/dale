package check

import (
	"fmt"
	"slices"
	"strings"

	"github.com/is-equal/dale/internal/diag"
	"github.com/is-equal/dale/internal/syntax"
	"github.com/is-equal/dale/internal/version"
)

// ask checks a question. It gives the state after the answer yes and after the answer no, because a name that
// can be nil has a value after "is not nil".
func (b *body) ask(q syntax.Question, st state) (yes, no state) {
	switch q := q.(type) {
	case *syntax.Not:
		no, yes = b.ask(q.Question, st)
		b.project.known[q] = b.project.known[q.Question]
		return yes, no
	case *syntax.Logic:
		return b.logic(q, st)
	case *syntax.Comparison:
		yes, no = b.compare(q, st)
		b.project.known[q] = b.known(q.Left) && b.known(q.Right)
		return yes, no
	case *syntax.Asked:
		typ := b.value(q.Value, st, yesNoType)
		if !typ.unknown() && (typ.List || typ.Kind != syntax.YesNoType) {
			b.reportWrong(q.Value, typ, "a question needs a yes or no, or a comparison with is")
		}
		b.project.known[q] = b.known(q.Value)
	}
	return st.copy(), st.copy()
}

// logic asks each part only if the parts before it did not decide the answer, as the run does.
func (b *body) logic(q *syntax.Logic, st state) (yes, no state) {
	known := true
	next := st
	for i, part := range q.Parts {
		if i > 0 && b.reportHalfQuestion(q, i, st) {
			continue
		}
		yes, no = b.ask(part, next)
		known = known && b.project.known[part]
		next = yes
		if q.Op == "or" {
			next = no
		}
	}
	b.project.known[q] = known
	if q.Op == "or" {
		return st.copy(), next
	}
	return next, st.copy()
}

// reportHalfQuestion finds the macos of "system is linux or macos".
func (b *body) reportHalfQuestion(q *syntax.Logic, i int, st state) bool {
	asked, ok := q.Parts[i].(*syntax.Asked)
	if !ok {
		return false
	}
	name, ok := asked.Value.(*syntax.Name)
	if !ok {
		return false
	}
	if _, exists := st[name.Name]; exists {
		return false
	}
	before, ok := q.Parts[i-1].(*syntax.Comparison)
	if !ok || !slices.Contains(b.project.types[before.Left].Options, name.Name) {
		return false
	}
	question := b.raw(before.Left.Place()) + " " + before.Op + " " + name.Name
	b.report(diag.New(diag.NotAQuestion, name.At, name.Name, q.Op, question))
	return true
}

func (b *body) compare(q *syntax.Comparison, st state) (yes, no state) {
	equality := q.Op == "is" || q.Op == "is not"
	var left Type
	name, named := q.Left.(*syntax.Name)
	if named {
		left = b.read(name, st, reading{bare: true, nilIsFine: equality})
	} else {
		left = b.value(q.Left, st, unknownType)
	}
	if isNil, ok := q.Right.(*syntax.Nil); ok {
		b.record(isNil, unknownType, true)
		b.reportNeverNil(q.Left, left)
	} else {
		left.CanBeNil = false
		b.compareValues(q, left, st)
	}
	yes, no = st.copy(), st.copy()
	if !named || !equality {
		return yes, no
	}
	_, isNil := q.Right.(*syntax.Nil)
	if isNil == (q.Op == "is") {
		notNil(no, name.Name)
	} else {
		notNil(yes, name.Name)
	}
	return yes, no
}

func notNil(st state, name string) {
	if h, ok := st[name]; ok {
		h.nilBecause = ""
		st[name] = h
	}
}

func (b *body) reportNeverNil(e syntax.Expr, typ Type) {
	if typ.CanBeNil || typ.unknown() {
		return
	}
	name, ok := e.(*syntax.Name)
	if ok && (name.Name == "@system_version" || b.facts[fact{canBeNil, b.scope, name.Name}]) {
		return
	}
	b.report(diag.New(diag.NeverNil, e.Place(), b.raw(e.Place())))
}

func (b *body) compareValues(q *syntax.Comparison, left Type, st state) {
	if q.Op != "is" && q.Op != "is not" && !b.hasOrder(q, left) {
		left = unknownType
	}
	if left.unknown() {
		b.valueOfUnknown(q.Right, st)
		return
	}
	if left.Kind == syntax.ChoiceType && !left.List && b.compareChoice(q, left, st) {
		return
	}
	at := q.Right.Place()
	text, constant := constantText(q.Right)
	if left.Kind == syntax.VersionType && !left.List && constant {
		if _, err := version.Parse(text); err == nil {
			b.record(q.Right, textType, true)
			b.report(diag.New(diag.VersionQuotes, at, b.raw(q.Left.Place()), text))
			return
		}
	}
	right := b.value(q.Right, st, left)
	if left.List && !right.List && !right.unknown() {
		b.reportWrong(q.Left, left, q.Op+" compares one value, and list … contains looks at the items")
		return
	}
	if _, same := unify(left, right); !same {
		b.report(diag.New(diag.TwoTypes, at, b.raw(q.Left.Place()), left.String(), b.raw(at), right.String()).
			Because(q.Op + " compares two values of the same type"))
	}
}

// valueOfUnknown reads the right side without a second error, because the left side already has one.
func (b *body) valueOfUnknown(e syntax.Expr, st state) {
	name, ok := e.(*syntax.Name)
	if !ok {
		b.value(e, st, unknownType)
		return
	}
	if _, exists := st[name.Name]; exists {
		b.read(name, st, reading{bare: true})
		return
	}
	b.mean(name, UnknownRole, unknownType, false)
}

func (b *body) hasOrder(q *syntax.Comparison, left Type) bool {
	if left.unknown() || !left.List && (left.Kind == syntax.NumberType || left.Kind == syntax.VersionType) {
		return true
	}
	d := diag.New(diag.OrderType, q.Left.Place(), b.raw(q.Left.Place()), left.String(), q.Op)
	if left.Kind == syntax.TextType && !left.List {
		d = d.Because(`as text, "10" comes before "9"`)
	}
	b.report(d)
	return false
}

// systemNames has the names of @system_name that dale knows. The list is open, because new systems appear.
var systemNames = []string{
	"ubuntu", "debian", "linuxmint", "raspbian", "fedora", "rhel", "centos", "rocky", "almalinux", "amzn",
	"alpine", "arch", "opensuse-leap", "opensuse-tumbleweed", "nixos", "macos", "windows", "linux",
}

// compareChoice tells whether the right side is an option, or an error about one.
func (b *body) compareChoice(q *syntax.Comparison, left Type, st state) bool {
	at := q.Right.Place()
	leftText := b.raw(q.Left.Place())
	options := left.Options
	open := options == nil
	if open {
		options = systemNames
	}
	option := Type{Kind: syntax.ChoiceType, Options: left.Options}
	if text, constant := constantText(q.Right); constant {
		b.record(q.Right, option, true)
		if open || slices.Contains(options, text) {
			b.report(diag.New(diag.ChoiceQuotes, at, text, leftText, left.options()).Because(choiceCause(leftText, left)))
			return true
		}
		b.reportNeverChoice(at, leftText, text, left)
		return true
	}
	name, ok := q.Right.(*syntax.Name)
	if !ok {
		return false
	}
	_, exists := st[name.Name]
	if slices.Contains(options, name.Name) {
		b.mean(name, Option, option, true)
		if exists {
			b.report(diag.New(diag.WarnChoice, at, name.Name, b.raw(q.At)))
		}
		return true
	}
	if exists {
		return false
	}
	if open {
		b.mean(name, Option, option, true)
		d := diag.New(diag.WarnSystem, at, name.Name)
		if nearest := diag.Nearest(name.Name, options); nearest != "" {
			d = diag.New(diag.WarnSystem, at, name.Name, nearest)
		}
		b.report(d)
		return true
	}
	b.mean(name, UnknownRole, unknownType, false)
	b.reportNeverChoice(at, leftText, name.Name, left)
	return true
}

func choiceCause(name string, typ Type) string {
	if typ.Options == nil {
		return ""
	}
	return name + " is " + typ.options()
}

func (b *body) warnCondition(q syntax.Question, at diag.Place) {
	if actions := countActions(q); actions > 2 {
		b.report(diag.New(diag.WarnCondition, at, fmt.Sprintf("it has %d actions", actions)))
		return
	}
	if columns := len([]rune(strings.TrimRight(string(b.line(at)), " "))); columns > 80 {
		b.report(diag.New(diag.WarnCondition, at, fmt.Sprintf("the line has %d columns", columns)))
	}
}

func countActions(q syntax.Question) int {
	var asked syntax.Expr
	switch q := q.(type) {
	case *syntax.Logic:
		sum := 0
		for _, part := range q.Parts {
			sum += countActions(part)
		}
		return sum
	case *syntax.Not:
		return countActions(q.Question)
	case *syntax.Comparison:
		asked = q.Left
	case *syntax.Asked:
		asked = q.Value
	}
	if _, ok := asked.(*syntax.Action); ok {
		return 1
	}
	return 0
}
