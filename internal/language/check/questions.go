package check

import (
	"fmt"
	"slices"
	"strings"

	"github.com/is-equal/dale/internal/diagnostic"
	"github.com/is-equal/dale/internal/language/syntax"
)

// ask checks a question. It gives the state after the answer yes and after the answer no, because a name that
// can be nil has a value after "is not nil".
func (b *body) ask(q syntax.Question, st state) (yes, no state) {
	before := b.asks
	b.asks = true
	defer func() { b.asks = before }()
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
		typ := b.valueOfName(q.Value, st, yesNoType)
		if onlyYesNo(q.Value, st) && !typ.List {
			b.asksItem = true
		} else {
			b.expect(q.Value, typ, "a question needs a yes or no, or a comparison with is", syntax.YesNoType)
		}
		b.project.known[q] = b.known(q.Value)
	}
	return st.copy(), st.copy()
}

// logic asks each part only if the parts before it did not decide the answer, as the run does.
func (b *body) logic(q *syntax.Logic, st state) (yes, no state) {
	known := true
	next := st
	// decided has the state after each part whose answer decides the whole question.
	var decided []state
	for i, part := range q.Parts {
		if i > 0 && b.reportHalfQuestion(q, i, st) {
			continue
		}
		yes, no = b.ask(part, next)
		known = known && b.project.known[part]
		stops := no
		next = yes
		if q.Op == "or" {
			next, stops = no, yes
		}
		decided = append(decided, stops)
	}
	b.project.known[q] = known
	stopped := st.afterAny(decided)
	if q.Op == "or" {
		return stopped, next
	}
	return next, stopped
}

// reportHalfQuestion finds the macos of "system is linux or macos", also after other options.
func (b *body) reportHalfQuestion(q *syntax.Logic, i int, st state) bool {
	asked, ok := q.Parts[i].(*syntax.Asked)
	if !ok {
		return false
	}
	name, ok := asked.Value.(*syntax.Name)
	if !ok {
		return false
	}
	if _, exists := st.get(name.Name); exists {
		return false
	}
	before := lastComparison(q.Parts[:i])
	if before == nil || !slices.Contains(b.project.types[before.Left].Options, name.Name) {
		return false
	}
	question := b.raw(before.Left.Place()) + " " + before.Op + " " + name.Name
	b.report(diagnostic.New(diagnostic.NotAQuestion, name.At, name.Name, q.Op, question))
	return true
}

func lastComparison(parts []syntax.Question) *syntax.Comparison {
	for _, part := range slices.Backward(parts) {
		if comparison, ok := part.(*syntax.Comparison); ok {
			return comparison
		}
	}
	return nil
}

func (b *body) compare(q *syntax.Comparison, st state) (yes, no state) {
	equality := q.Op == "is" || q.Op == "is not"
	var left Type
	name, isName := q.Left.(*syntax.Name)
	if isName {
		left = b.read(name, st, reading{place: onlyAName, nilIsFine: equality})
	} else {
		left = b.value(q.Left, st, unknownType)
	}
	_, isNil := q.Right.(*syntax.Nil)
	if isNil {
		b.record(q.Right, unknownType, true)
		b.reportNeverNil(q.Left, left)
	} else {
		left.CanBeNil = false
		b.compareValues(q, left, st)
	}
	yes, no = st.copy(), st.copy()
	if isName && equality && isNil == (q.Op == "is") {
		notNil(no, name.Name)
	} else if isName && equality {
		notNil(yes, name.Name)
	}
	option, isWord := optionWord(q.Right)
	if isName && equality && isWord && left.Kind == syntax.ChoiceType && !left.List && slices.Contains(left.Options, option) {
		is, isNot := yes, no
		if q.Op == "is not" {
			is, isNot = no, yes
		}
		narrow(name.Name, option, left.Options, is, isNot)
	}
	return yes, no
}

func notNil(st state, name string) {
	if h, ok := st.get(name); ok && h.nilBecause != "" {
		h.nilBecause = ""
		st.set(name, h)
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
	b.report(diagnostic.New(diagnostic.NeverNil, e.Place(), b.raw(e.Place())))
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
	word, isOption := optionOf(q.Right)
	if name, ok := q.Right.(*syntax.Name); ok {
		word, isOption = name.Name, true
	}
	if isOption && left.Kind == syntax.TextType && !left.List && slices.Contains(left.Options, word) {
		left.Kind = syntax.ChoiceType
		b.compareChoice(q, left, st)
		return
	}
	right := b.value(q.Right, st, left)
	if left.List && !right.List && !right.unknown() {
		b.reportWrong(q.Left, left, syntax.Advice(q.Op+" compares one value, and list … contains looks at the items", syntax.ListContains))
		return
	}
	if right.Kind == syntax.YesNoType && !right.List && !left.List && onlyYesNo(q.Left, st) {
		b.asksItem = true
		return
	}
	if _, same := unify(left, right); !same {
		b.reportTwoTypes(b.raw(q.Left.Place()), left, q.Right, right, q.Op+" compares two values of the same type")
	}
}

// valueOfUnknown reads the right side without a second error, because the left side already has one.
func (b *body) valueOfUnknown(e syntax.Expr, st state) {
	name, ok := e.(*syntax.Name)
	if !ok {
		b.value(e, st, unknownType)
		return
	}
	if _, exists := st.get(name.Name); exists {
		b.read(name, st, reading{place: asValue})
		return
	}
	b.mean(name, UnknownRole, unknownType, false)
}

func (b *body) hasOrder(q *syntax.Comparison, left Type) bool {
	if left.unknown() || !left.List && (left.Kind == syntax.NumberType || left.Kind == syntax.VersionType) {
		return true
	}
	d := diagnostic.New(diagnostic.OrderType, q.Left.Place(), b.raw(q.Left.Place()), left.String(), q.Op)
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
		if open && !slices.Contains(options, text) {
			b.warnSystem(at, text)
		} else if !slices.Contains(options, text) {
			b.reportNeverChoice(at, leftText, text, left)
		}
		return true
	}
	if word, ok := optionOf(q.Right); ok && !open {
		b.record(q.Right, option, true)
		if !slices.Contains(options, word) {
			b.reportNeverChoice(at, leftText, word, left)
		}
		return true
	}
	name, ok := q.Right.(*syntax.Name)
	if !ok {
		return false
	}
	_, exists := st.get(name.Name)
	if slices.Contains(options, name.Name) {
		b.mean(name, Option, option, true)
		if exists {
			b.report(diagnostic.New(diagnostic.WarnChoice, at, name.Name, b.raw(q.At)))
		}
		return true
	}
	if exists {
		return false
	}
	if open {
		b.mean(name, Option, option, true)
		b.warnSystem(at, name.Name)
		return true
	}
	b.mean(name, UnknownRole, unknownType, false)
	b.reportNeverChoice(at, leftText, name.Name, left)
	return true
}

func (b *body) warnSystem(at diagnostic.Place, name string) {
	d := diagnostic.New(diagnostic.WarnSystem, at, name)
	if nearest := diagnostic.Nearest(name, systemNames); nearest != "" {
		d = diagnostic.New(diagnostic.WarnSystem, at, name, nearest)
	}
	b.report(d)
}

func (b *body) warnCondition(branch *syntax.Branch) {
	at, brace := branch.At, branch.Body.At
	if actions := countActions(branch.Question); actions > 2 {
		b.report(diagnostic.New(diagnostic.WarnCondition, at, fmt.Sprintf("it has %d actions", actions)))
		return
	}
	columns := len([]rune(strings.TrimRight(string(b.line(at)), " ")))
	if brace.Line == at.Line {
		columns = min(columns, brace.Column) // a step on the same line does not make the condition longer
	}
	if columns > 80 {
		b.report(diagnostic.New(diagnostic.WarnCondition, at, fmt.Sprintf("the line has %d columns", columns)))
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
