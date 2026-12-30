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
	// open is the ( around the questions, which can go on in the lines below, or nothing.
	open token
}

// goOn goes to the next line inside a ( ).
func (q questions) goOn() {
	if q.open.text != "" {
		q.goInside(q.open)
	}
}

func (q questions) read() Question {
	if !q.enter() {
		return nil
	}
	defer q.leave()
	q.goOn()
	from := q.peek().from
	parts := []Question{q.readPart()}
	if first, ok := parts[0].(*Comparison); ok {
		q.before = q.code(from, q.posOf(first.OpAt)+first.OpAt.Width)
	}
	to := q.pos // before goOn, so that the place has no comment of the end of the line
	q.goOn()
	op := token{}
	for q.peek().is("and", "or") {
		t := q.next()
		if op.text != "" && t.text != op.text {
			q.failMixed(from, op, t)
			break
		}
		op, q.joint = t, t.text
		q.goOn()
		parts = append(parts, q.readPart())
		to = q.pos
		q.goOn()
	}
	if len(parts) == 1 {
		return parts[0]
	}
	return &Logic{Node: q.node(from, to), Op: op.text, Parts: parts}
}

// failMixed shows the two ways to put parentheses in "a and b or c".
func (q questions) failMixed(from int, first, second token) {
	if q.broken {
		return
	}
	left, middle := q.code(from, first.from), q.code(first.to, second.from)
	right := ""
	q.lookAhead(func() {
		start := q.pos
		q.goOn()
		q.readPart()
		right = q.code(start, q.pos)
	})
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
		left := q.code(first.from, q.pos)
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
	open := q.peek()
	if !q.accept("(") {
		return q.readComparison()
	}
	inside := q
	inside.open = open
	question := inside.read()
	q.expect(")", "and or or joins two questions, and a ) closes the (")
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
	case op.is("=") && q.at(op.to) == '>':
		d := diagnostic.Unexpected(q.parser.place(op.from, op.to+1), "=>").WithCause(diagnostic.Outside(Advice("the comparison is >=", FormCompare)))
		if Arrived(FormCompare) {
			d = d.Suggest(">=")
		}
		q.fail(d)
		return nil
	case op.is("="):
		q.fail(diagnostic.New(diagnostic.NotInLanguage, q.placeOf(op), "=").
			WithMessage(diagnostic.Say("= in a question is not part of the language")).
			Because("two values are compared with is").Suggest("is"))
		return nil
	default:
		return q.readAsked(left, from)
	}
	read := func() Expr { return q.readRight(op) }
	right := Expr(nil)
	if op.is("is", "is not") {
		right = q.orOption(read)
	} else {
		right = read()
	}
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
		return q.readOnlyTextValue("where", "the path of the field comes in quotes")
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
	if in, list := q.look(1), q.look(2); in.is("in") && list.kind == word {
		q.fail(diagnostic.New(diagnostic.NotExpected, q.placeOf(in), in.text).
			WithCause(diagnostic.Outside(Advice("a question about an item starts with the list, as in list "+list.text+" contains "+q.code(t.from, t.to), ListContains))))
		return nil
	}
	if t.kind == quoted || t.kind == version || t.kind == number {
		if next := q.look(1); q.before != "" && !next.is(mathSigns...) && !next.is("is", "<", "<=", ">", ">=") {
			right := q.before + " " + q.code(t.from, t.to)
			if strings.HasSuffix(q.before, "is not") == (q.joint == "or") {
				right = "" // x is not a or x is not b is always yes, and x is a and x is b is always no
			}
			q.fail(diagnostic.New(diagnostic.NotAQuestion, q.placeOf(t), q.piece(t.from, t.to), q.joint, right))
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
	if q.failAnswerAsQuestion(t) {
		return nil
	}
	return q.readMath(q.readAtom("if"), t.from)
}

// failAnswerAsQuestion reports if yes and if true, because an answer alone is no question.
func (q questions) failAnswerAsQuestion(t token) bool {
	if t.kind != word || q.isOption(t) || q.look(1).is("is", "=", "==", "!=") {
		return false
	}
	if t.is("yes", "no") {
		q.fail(diagnostic.New(diagnostic.NotAQuestion, q.placeOf(t), t.text).
			Because(`a question asks about a name, as in if ready, or compares two values, as in if mode is "fast"`))
		return true
	}
	right := otherWord(t.text)
	if right != "yes" && right != "no" {
		return false
	}
	name := q.newName("ready")
	q.fail(diagnostic.New(diagnostic.OtherWord, q.placeOf(t), t.text).Because("a question asks about a name").
		WithNext(diagnostic.FromFile("write " + name + " = " + right + " in a line before the if, and " + name + " in the place of " + t.text)))
	return true
}

// answerFirst gives the lines that keep the output or the success of a command in a name. from is where the command starts.
func (q questions) answerFirst(from int) diagnostic.Text {
	to, next := from, q.scan(from)
	for next.kind != end && !next.is("{", "is", "and", "or", "else") {
		to, next = next.to, q.scan(next.to)
	}
	command := q.code(from, to)
	if next.is("is") {
		return diagnostic.FromFile("keep the output in a name before the if, and ask about the name:\n" +
			q.newName("output") + " = " + strings.TrimPrefix(command, "quiet "))
	}
	name := q.newName("worked")
	return diagnostic.FromFile("keep the answer in a name before the if, and ask about the name:\n" +
		name + " = yes\n" + command + " {\n  on error {\n    " + name + " = no\n  }\n}")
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
