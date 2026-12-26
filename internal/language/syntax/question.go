package syntax

import (
	"strconv"
	"strings"

	"github.com/is-equal/dale/internal/diagnostic"
)

// questions reads the questions of an if, or the ones of the where of json, which are about the path of a field.
type questions struct {
	*parser
	place   actionPlace
	inWhere bool
	// before is the left side and the sign of the question before an or, such as "env is".
	before string
	joint  string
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
	right := ""
	q.lookAhead(func() {
		start := q.pos
		q.readPart()
		right = strings.TrimSpace(q.piece(start, q.pos))
	})
	left, middle = strings.TrimSpace(left), strings.TrimSpace(middle)
	q.fail(diagnostic.New(diagnostic.Parentheses, q.placeOf(second),
		"("+left+" "+first.text+" "+middle+") "+second.text+" "+right+"\n"+
			"it can be "+left+" "+first.text+" ("+middle+" "+second.text+" "+right+")"))
}

func (q questions) readPart() Question {
	not := q.peek()
	if !q.accept("not") {
		return q.readTerm()
	}
	first := q.peek()
	question := q.readTerm()
	if comparison, ok := question.(*Comparison); ok && !first.is("(") {
		left := strings.TrimSpace(q.piece(first.from, q.pos))
		q.fail(diagnostic.New(diagnostic.NotWithIs, q.parser.place(not.from, q.pos)).Suggest(inverted(left, comparison.Op)))
	}
	return &Not{Node: q.node(not.from, q.pos), Question: question}
}

var opposites = map[string]string{"is": "is not", "is not": "is", "<": ">=", "<=": ">", ">": "<=", ">=": "<"}

func inverted(comparison, op string) string {
	left, right, _ := strings.Cut(comparison, " "+op+" ")
	return left + " " + opposites[op] + " " + right
}

// readTerm reads a comparison, or a question in parentheses.
func (q questions) readTerm() Question {
	if !q.accept("(") {
		return q.readComparison()
	}
	question := q.read()
	q.expect(")", "a ( has its ) in the same line")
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
		q.arrives(FormCompare, q.placeOf(op))
	case op.is("="):
		q.fail(diagnostic.New(diagnostic.NotInLanguage, q.placeOf(op), "= in a question").
			Because("two values are compared with is").Suggest("is"))
		return nil
	default:
		return q.readAsked(left, from)
	}
	right := q.readRight(op)
	return &Comparison{Node: q.node(from, q.pos), Left: left, Op: op.text, OpAt: q.placeOf(op), Right: right}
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
	if q.isUnreadValue() {
		q.leaveOut(t)
		return nil
	}
	if q.inWhere {
		return q.readOnlyText("where", "the path of the field comes in quotes")
	}
	if t.is("run", "quiet", "in") {
		q.fail(diagnostic.New(diagnostic.RunInIf, q.placeOf(t), "if").WithNext(q.answerFirst(t.from)))
		return nil
	}
	if q.isAction() {
		action := q.readAction(q.place)
		if !q.broken && Changes(action.Form) {
			_, verb, _ := strings.Cut(string(action.Form), " ")
			q.fail(diagnostic.New(diagnostic.ChangeInIf, action.Verb, verb))
		}
		return action
	}
	if t.kind == quoted || t.kind == version || t.kind == number {
		if next := q.look(1); q.before != "" && !next.is(mathSigns...) && !next.is("is", "<", "<=", ">", ">=") {
			q.fail(diagnostic.New(diagnostic.NotAQuestion, q.placeOf(t), q.piece(t.from, t.to), q.joint, q.before+" "+q.piece(t.from, t.to)))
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

// answerFirst gives the lines that keep the output or the success of a command in a name. from is where the command starts.
func (q questions) answerFirst(from int) diagnostic.Text {
	to, next := from, q.scan(from)
	for next.kind != end && !next.is("{", "is", "and", "or", "else") {
		to, next = next.to, q.scan(next.to)
	}
	command := q.piece(from, to)
	if next.is("is") {
		return diagnostic.FromFile("keep the output in a name before the if, and ask about the name:\n" +
			"output = " + strings.TrimPrefix(command, "quiet "))
	}
	return diagnostic.FromFile("keep the answer in a name before the if, and ask about the name:\n" +
		"worked = yes\n" + command + " {\n  on error {\n    worked = no\n  }\n}")
}

func (q questions) readRight(op token) Expr {
	t := q.peek()
	if t.kind == wildcard {
		q.next()
		q.arrives(FormVersionType, q.placeOf(t))
		if !op.is("is", "is not") {
			q.fail(diagnostic.New(diagnostic.XOnlyIs, q.parser.place(op.from, t.to), t.text, withoutWildcard(op.text, t.text)))
		}
		return &Wildcard{Node: q.nodeOf(t), Raw: t.text}
	}
	if q.isAction() || q.isTemporaryFolder() {
		q.fail(diagnostic.New(diagnostic.ActionRight, q.placeOf(t)))
		return nil
	}
	right := q.readAtom(op.text)
	if sign := q.peek(); sign.is(mathSigns...) {
		q.unexpected(sign, Advice("a calculation goes on the left of "+op.text, FormMath))
	}
	return right
}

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
