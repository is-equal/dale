package syntax

import (
	"strconv"
	"strings"

	"github.com/is-equal/dale/internal/diag"
	"github.com/is-equal/dale/internal/lang"
)

// questions reads the questions of an if, or the ones of the where of json, which are about the path of a field.
type questions struct {
	*parser
	rule    elseRule
	inWhere bool
	// before is the left side and the sign of the question before an or, such as "env is".
	before string
	joint  string
}

func (p *parser) readQuestion(rule elseRule) Question {
	return questions{parser: p, rule: rule}.read()
}

func (p *parser) readWhereQuestion() Question {
	return questions{parser: p, rule: elseOfAction, inWhere: true}.read()
}

func (q questions) read() Question {
	if !q.enter() {
		return nil
	}
	defer q.leave()
	from := q.peek().from
	parts := []Question{q.readPart()}
	if first, ok := parts[0].(*Comparison); ok {
		q.before = strings.TrimSpace(q.piece(from, q.posOf(first.OpAt)+first.OpAt.Width))
	}
	op := token{}
	for q.peek().is("and", "or") {
		t := q.next()
		if op.text != "" && t.text != op.text {
			q.failMixed(from, op, t)
			break
		}
		op, q.joint = t, t.text
		parts = append(parts, q.readPart())
	}
	if len(parts) == 1 {
		return parts[0]
	}
	return &Logic{Node: q.node(from, q.pos), Op: op.text, Parts: parts}
}

// failMixed shows the two ways to put parentheses in "a and b or c".
func (q questions) failMixed(from int, first, second token) {
	if q.broken {
		return
	}
	left, middle := q.piece(from, first.from), q.piece(first.to, second.from)
	q.muted++
	start := q.pos
	q.readPart()
	q.muted--
	q.broken = false
	right := strings.TrimSpace(q.piece(start, q.pos))
	left, middle = strings.TrimSpace(left), strings.TrimSpace(middle)
	q.fail(diag.New(diag.Parentheses, q.place(second.from, second.to),
		"("+left+" "+first.text+" "+middle+") "+second.text+" "+right+"\n"+
			"it can be "+left+" "+first.text+" ("+middle+" "+second.text+" "+right+")"))
}

func (q questions) readPart() Question {
	t := q.peek()
	if t.is("(") {
		return q.readGroup()
	}
	if !t.is("not") {
		return q.readComparison()
	}
	q.next()
	if q.peek().is("(") {
		group := q.readGroup()
		return &Not{Node: q.node(t.from, q.pos), Question: group}
	}
	start := q.peek().from
	question := q.readComparison()
	if comparison, ok := question.(*Comparison); ok {
		left := strings.TrimSpace(q.piece(start, q.pos))
		q.fail(diag.New(diag.NotWithIs, q.place(t.from, t.to)).Suggest(inverted(left, comparison.Op)))
	}
	return &Not{Node: q.node(t.from, q.pos), Question: question}
}

var opposites = map[string]string{"is": "is not", "is not": "is", "<": ">=", "<=": ">", ">": "<=", ">=": "<"}

func inverted(comparison, op string) string {
	left, right, _ := strings.Cut(comparison, " "+op+" ")
	return left + " " + opposites[op] + " " + right
}

func (q questions) readGroup() Question {
	q.next()
	question := q.read()
	if !q.accept(")") {
		q.unexpectedOrMissing(")", "a ( has its ) in the same line")
	}
	return question
}

func (q questions) readComparison() Question {
	from := q.peek().from
	left := q.readLeft()
	op := q.peek()
	switch {
	case op.is("is"):
		q.next()
		if q.accept("not") {
			op.text, op.to = "is not", q.pos
		}
	case op.is("<", "<=", ">", ">="):
		q.next()
		q.arrives(lang.Compare, op.from, op.to)
	case op.is("="):
		q.fail(diag.New(diag.NotInLanguage, q.place(op.from, op.to), "= in a question").
			Because("two values are compared with is").Suggest("is"))
		return nil
	default:
		return q.readAsked(left, from)
	}
	right := q.readRight(op)
	return &Comparison{Node: q.node(from, q.pos), Left: left, Op: op.text, OpAt: q.place(op.from, op.to), Right: right}
}

func (q questions) readAsked(left Expr, from int) Question {
	t := q.peek()
	switch left.(type) {
	case *Name, *Action:
		if t.kind == word && !t.is("and", "or", "else", "where") {
			q.unexpected(t, "is compares two values, and and and or join two questions")
		}
		return &Asked{Node: q.node(from, q.pos), Value: left}
	case nil:
	default:
		q.unexpectedOrMissing("is", "a question compares this with another value")
	}
	return nil
}

func (q questions) readLeft() Expr {
	t := q.peek()
	if q.inWhere {
		return q.readOnlyText("where", "the path of the field comes in quotes")
	}
	if t.is("run", "quiet", "in") {
		q.fail(diag.New(diag.RunInIf, q.place(t.from, t.to), "if"))
		return nil
	}
	if q.isAction() {
		action := q.readAction(q.rule)
		if !q.broken && lang.Changes(action.Form) {
			_, verb, _ := strings.Cut(string(action.Form), " ")
			q.fail(diag.New(diag.ChangeInIf, action.Verb, verb))
		}
		return action
	}
	if t.kind == quoted || t.kind == version || t.kind == number {
		if next := q.look(1); q.before != "" && !next.is(mathSigns...) && !next.is("is", "<", "<=", ">", ">=") {
			q.fail(diag.New(diag.NotAQuestion, q.place(t.from, t.to), q.piece(t.from, t.to), q.joint, q.before+" "+q.piece(t.from, t.to)))
			return nil
		}
	}
	if t.kind == quoted && verbFamily[q.look(1).text] == "file" && q.missesFamily(t) {
		return nil
	}
	if t.kind == quoted || t.kind == version || t.is("[") {
		q.unexpected(t, "the name of a value goes on the left")
		return nil
	}
	if t.kind == word && q.missesFamily(t) {
		return nil
	}
	return q.readMath(q.readAtom("if"), t.from)
}

func (q questions) readRight(op token) Expr {
	t := q.peek()
	if t.kind == wildcard {
		q.next()
		q.arrives(lang.VersionType, t.from, t.to)
		if !op.is("is", "is not") {
			q.fail(diag.New(diag.XOnlyIs, q.place(t.from, t.to), t.text, withoutWildcard(op.text, t.text)))
		}
		return &Wildcard{Node: q.node(t.from, t.to), Raw: t.text}
	}
	if q.isAction() || q.isTemporaryFolder() {
		q.fail(diag.New(diag.ActionRight, q.place(t.from, t.to)))
		return nil
	}
	right := q.readAtom(op.text)
	if sign := q.peek(); sign.is(mathSigns...) {
		q.unexpected(sign, "a calculation goes on the left of "+op.text)
	}
	return right
}

func (p *parser) posOf(at diag.Place) int { return p.lineStarts[at.Line-1] + at.Column - 1 }

// withoutWildcard gives the same comparison with a whole version, such as < 11 for <= 10.x.
func withoutWildcard(op, wildcard string) string {
	version := strings.TrimSuffix(wildcard, ".x")
	if op == "<" || op == ">=" {
		return op + " " + version
	}
	start := strings.LastIndex(version, ".") + 1
	last, err := strconv.ParseUint(version[start:], 10, 63)
	if err != nil {
		return ""
	}
	return map[string]string{"<=": "<", ">": ">="}[op] + " " + version[:start] + strconv.FormatUint(last+1, 10)
}
