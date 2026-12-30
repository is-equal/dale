package run_test

import (
	"context"
	"fmt"
	"math/rand/v2"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/is-equal/dale/internal/diagnostic"
	"github.com/is-equal/dale/internal/engine/plan"
	"github.com/is-equal/dale/internal/engine/process"
	"github.com/is-equal/dale/internal/engine/run"
	"github.com/is-equal/dale/internal/engine/schedule"
	"github.com/is-equal/dale/internal/terminal"
)

// line is one line of a random file. The programs make or drop the file flag, so the order changes the answers.
type line struct {
	kind string
	id   string
	what string // the change of an act, or the condition of an if
	need []int  // the tasks of a needs. It is parallel if it has several
	body []line
	// function is the one that a call, a value or a check runs. Each function has one call.
	function []line
	rescue   []line // the on error of a command
	other    []line // the else of an if
}

// parts gives the lines inside this one.
func (l line) parts() []line { return slices.Concat(l.function, l.body, l.rescue, l.other) }

var conditions = map[string]string{
	"flag": `file "flag" exists`, "no flag": `not file "flag" exists`, "yes": "sure", "no": "not sure",
}

// writer makes files. In one with parallel tasks no line asks about the flag, because the time then gives the answer.
type writer struct {
	*rand.Rand
	parallel bool
	lines    int
	// inside tells whether the lines are of a function, which does not have the names of the task.
	inside bool
}

func (w *writer) choose(options ...string) string { return options[w.IntN(len(options))] }

func (w *writer) line(kind string) line {
	w.lines++
	return line{kind: kind, id: fmt.Sprintf("i%d", w.lines), what: w.choose("make", "drop", "none")}
}

func (w *writer) branch(body ...line) line {
	what := w.choose("flag", "no flag", "yes", "no")
	if w.parallel {
		what = w.choose("yes", "no")
	}
	one := line{kind: "if", what: what, body: body}
	if w.IntN(4) == 0 {
		one.other = []line{w.end()}
	}
	return one
}

// change gives a name of the task a new value, or the variable that the top declares. The on error of a run gives the value
// too, or ends the steps. Before needs it has no program.
func (w *writer) change(beforeNeeds bool) line {
	one := w.line(w.choose("set", "env"))
	one.what = w.choose("known", "known", "run", "tries")
	if one.what != "tries" {
		return one
	}
	one.what = w.choose("none", "break")
	if !beforeNeeds && w.IntN(2) == 0 {
		one.rescue = append(one.rescue, w.line("act"))
	}
	value := w.line(one.kind)
	value.what = "known"
	one.rescue = append(one.rescue, value)
	if w.IntN(4) == 0 { // below the value, because a return alone counts as an ignored failure
		one.rescue = append(one.rescue, w.end())
	}
	return one
}

// read gives a line env NAME: type in an if, or in an if of an if, with a line of a kind below it. Nothing gives GONE a
// value.
func (w *writer) read(below string) line {
	one := w.line("read")
	one.what = w.choose("GIVEN", "GIVEN", "GIVEN", "GONE")
	branch := w.branch(one, w.line(below))
	if w.IntN(3) == 0 {
		return w.branch(branch)
	}
	return branch
}

// end is a line that ends the task or the function.
func (w *writer) end() line { return w.line(w.choose("return", "fail")) }

// callable gives the steps of a function. Of a value, each way out gives one, so nothing in it returns early.
func (w *writer) callable(isValue bool) []line {
	if isValue {
		branch := w.branch(w.line("fail"))
		branch.other = nil
		if w.IntN(3) == 0 {
			return []line{w.line(w.choose("ask", "act")), w.line("ask"), branch, {kind: "give"}}
		}
		return []line{w.line("act"), branch, {kind: "give"}}
	}
	w.inside = true
	defer func() { w.inside = false }()
	body := w.heavy(1, true)
	if w.IntN(4) == 0 {
		body = append(body, w.read("act"), w.line("act"))
	}
	if w.IntN(3) == 0 {
		body = append(body, w.end())
	}
	return body
}

// command gives a line that starts a program or a function, with the blocks that it can have.
func (w *writer) command(depth int) line {
	one := w.line(w.choose("act", "act", "call"))
	if one.kind == "call" && w.inside {
		one.kind = "act"
	}
	if one.kind == "act" && w.IntN(8) == 0 {
		one.what = "break"
	}
	if one.kind == "call" {
		one.function = w.callable(false)
	}
	if w.IntN(3) == 0 {
		one.rescue = []line{w.line("act")}
		if !w.inside && w.IntN(2) == 0 {
			one.rescue = append(one.rescue, w.change(false))
		}
		if w.IntN(2) == 0 {
			one.rescue = append(one.rescue, w.end())
		}
	}
	if depth < 2 && w.IntN(4) == 0 {
		one.body = w.heavy(depth+1, false)
	}
	return one
}

// light is a line that can come before needs.
func (w *writer) light(nested bool) line {
	kind := w.choose("ask", "look", "print", "stop", "if", "if", "value", "change", "read")
	switch {
	case kind == "read" && !nested:
		return w.read("print")
	case kind == "read":
		return w.line("print")
	case kind == "change":
		return w.change(true)
	case kind == "stop":
		return w.branch(w.line(w.choose("return", "fail")))
	case kind == "if" && nested:
		return w.line("ask")
	case kind == "if":
		return w.branch(w.light(true), w.light(true))
	}
	one := w.line(kind)
	if kind == "value" {
		one.function = w.callable(true)
		if w.IntN(2) == 0 {
			one.rescue = []line{{kind: "blank", what: one.id}}
		}
	}
	return one
}

// heavy gives lines that come only after needs. An on exit does not go in a for or in the block of a command.
func (w *writer) heavy(depth int, takesExit bool) []line {
	kind := w.choose("act", "act", "ask", "stop", "exit", "if", "for", "in", "block", "check", "change", "read")
	if kind == "read" && depth == 0 {
		return []line{w.read("act")}
	}
	if w.inside && kind == "change" || kind == "read" {
		kind = "act"
	}
	switch {
	case kind == "change":
		return []line{w.change(false)}
	case kind == "stop":
		return []line{w.branch(w.line(w.choose("return", "fail")))}
	case kind == "exit" && takesExit:
		exit := w.line(kind)
		exit.body = []line{w.line("act")}
		return []line{exit, w.line("act")}
	case kind == "ask":
		return []line{w.line(kind)}
	case kind == "check": // one that works at once, because the time decides how often another one tries
		one := w.line(kind)
		one.function = []line{w.line("act"), w.line("act")}
		return []line{one}
	case kind == "act" || kind == "exit" || depth > 1:
		one := w.command(depth)
		if one.kind == "call" && len(one.parts()) == len(one.function) && w.IntN(3) == 0 {
			return []line{one, one} // two lines that call the same function
		}
		return []line{one}
	}
	var body []line
	for range 1 + w.IntN(3) {
		body = append(body, w.heavy(depth+1, takesExit && (kind == "if" || kind == "in"))...)
	}
	if kind == "if" {
		return []line{w.branch(body...)}
	}
	outer := w.line(kind)
	if kind == "for" && w.IntN(2) == 0 { // a line that only one item gets to
		last := line{kind: "if", what: "item", id: outer.id, body: w.heavy(2, false)}
		if w.IntN(4) == 0 {
			last.body = []line{w.end()}
		}
		body = append(body, last, w.line("act"))
	}
	outer.body = body
	return []line{outer}
}

func (w *writer) tasks() [][]line {
	tasks := make([][]line, 1+w.IntN(4))
	if w.parallel {
		tasks = make([][]line, 3+w.IntN(4))
	}
	for i := range tasks {
		var body []line
		for range w.IntN(4) {
			body = append(body, w.light(false))
		}
		if w.parallel && w.IntN(4) == 0 { // the tasks below it are only of another needs, or of none
			body = append(body, line{kind: "if", what: "yes", body: []line{w.line("return")}})
		}
		var group []int
		for other := range i {
			if w.IntN(5) < 3 {
				group = append(group, other)
			}
			if goesOn := w.parallel && other < i-1 && w.IntN(3) > 0; len(group) > 0 && !goesOn {
				body = slices.Insert(body, w.IntN(len(body)+1), line{kind: "needs", need: group})
				group = nil
			}
		}
		for range w.IntN(4) {
			body = append(body, w.heavy(0, true)...)
		}
		if len(body) == 0 || body[len(body)-1].kind != "needs" || w.IntN(2) == 0 {
			body = append(body, w.line("act"))
		}
		tasks[i] = body
	}
	return tasks
}

func nameOf(task int, tasks [][]line) string {
	if task == len(tasks)-1 {
		return "goal"
	}
	return fmt.Sprintf("t%d", task)
}

func fileOf(tasks [][]line) string {
	var file strings.Builder
	file.WriteString("sure: yes or no = yes\nenv KIND: text\n")
	written := map[string]bool{}
	for i, body := range tasks {
		steps := textOf(body, tasks, "  ")
		if strings.Contains(steps, "word = ") && !strings.Contains(steps, values) {
			steps += "  print \"word ${word}\"\n" // a value that nothing reads is an error
		}
		if strings.Contains(steps, "${word}") {
			steps = "  word = \"first\"\n" + steps
		}
		fmt.Fprintf(&file, "\ntask %s {\n%s}\n", nameOf(i, tasks), steps)
		each(body, func(l line) {
			if l.function != nil && !written[l.id] {
				written[l.id] = true
				// A function does not have the names of the task.
				text := strings.ReplaceAll(textOf(l.function, tasks, "  "), values, "")
				fmt.Fprintf(&file, "\nfunction f%s {\n%s}\n", l.id, text)
			}
		})
	}
	return file.String()
}

// values are the words of a program of a task that change between the lines.
const values = " ${word} ${KIND}"

func textOf(lines []line, tasks [][]line, indent string) string {
	var text strings.Builder
	for _, l := range lines {
		inside := func() string { return " {\n" + textOf(l.body, tasks, indent+"  ") + indent + "}" }
		// blocks is for a command, whose block can also have an on error.
		blocks := func() string {
			if len(l.rescue) == 0 && len(l.body) == 0 {
				return ""
			}
			rescue := ""
			if len(l.rescue) > 0 {
				rescue = indent + "  on error {\n" + textOf(l.rescue, tasks, indent+"    ") + indent + "  }\n"
			}
			return " {\n" + rescue + textOf(l.body, tasks, indent+"  ") + indent + "}"
		}
		text.WriteString(indent)
		switch l.kind {
		case "act":
			if l.what == "drop" { // any of them, because the folder changes nothing
				text.WriteString(`in "." `)
			}
			fmt.Fprintf(&text, "run go act %s %s%s%s", l.id, l.what, values, blocks())
		case "set", "env":
			name := map[string]string{"set": "word", "env": "KIND"}[l.kind]
			if len(l.rescue) > 0 || l.what == "run" {
				fmt.Fprintf(&text, "%s = run go look %s %s%s", name, l.id, strings.Replace(l.what, "run", "none", 1), blocks())
				break
			}
			fmt.Fprintf(&text, "%s = \"%s\"", name, l.id)
		case "call":
			fmt.Fprintf(&text, "run f%s%s", l.id, blocks())
		case "check":
			fmt.Fprintf(&text, "check f%s {\n%s  timeout 1m\n%s}", l.id, indent, indent)
		case "value":
			fmt.Fprintf(&text, "%s = run f%s%s\n%sprint \"%s ${%s}\"", l.id, l.id, blocks(), indent, l.id, l.id)
		case "blank":
			text.WriteString(l.what + ` = ""`)
		case "give":
			text.WriteString(`return ""`)
		case "look":
			fmt.Fprintf(&text, "%s = run go look %s %s\n%sprint \"%s ${%s}\"", l.id, l.id, l.what, indent, l.id, l.id)
		case "ask":
			fmt.Fprintf(&text, "confirm \"ask %s\"", l.id)
		case "read":
			fmt.Fprintf(&text, "env %s: text\n%sprint \"word ${%s}\"", l.what, indent, l.what)
		case "print", "fail":
			fmt.Fprintf(&text, "%s \"%s \"", l.kind, l.id)
		case "needs":
			if len(l.need) == 1 {
				text.WriteString("needs " + nameOf(l.need[0], tasks))
				break
			}
			text.WriteString("needs parallel {\n")
			for _, task := range l.need {
				text.WriteString(indent + "  " + nameOf(task, tasks) + "\n")
			}
			text.WriteString(indent + "}")
		case "return":
			text.WriteString("return")
		case "if":
			condition := conditions[l.what]
			if l.what == "item" {
				condition = l.id + ` is "b"`
			}
			text.WriteString("if " + condition + inside())
			if len(l.other) > 0 {
				text.WriteString(" else {\n" + textOf(l.other, tasks, indent+"  ") + indent + "}")
			}
		case "for":
			text.WriteString("for " + l.id + ` in ["a", "b"]` + inside())
		case "in":
			text.WriteString(`in "."` + inside())
		case "block":
			fmt.Fprintf(&text, "run go act %s %s%s%s", l.id, l.what, values, inside())
		case "exit":
			text.WriteString("on exit" + inside())
		}
		text.WriteString("\n")
	}
	return text.String()
}

// refusal tells whether a question gets a no. nth counts the earlier times of the same question, in a for.
type refusal func(question string, nth int) bool

func nobodyRefuses(string, int) bool { return false }
func allRefuse(string, int) bool     { return true }

// model runs a file in the written order, and nothing else. Of a needs parallel it runs one task after the other.
type model struct {
	tasks   [][]line
	refuses refusal
	flag    bool
	asked   map[string]int
	trace   []string
	exits   [][]line
	worked  map[int]bool
	// word and kind are the two values of the task that runs, and inside tells whether one of its functions does.
	word, kind string
	inside     bool
	reason     string // of the last failure
	// did has each program with its values, as "i3 first outside", and changed each change of KIND, by its line.
	did     []string
	changed map[string]change
	handled []string // the failures of the task that runs
	lacks   bool     // a line read a variable that is missing
	results map[int][]string
	items   map[string]string // the item of each for
}

// change is what the model knows of a line that changes KIND.
type change struct {
	fromOutside bool // the programs had the value from outside when it ran, at least once
	isLater     bool // another change is above it in the same steps
}

type ending int

const (
	goesOn ending = iota
	returns
	fails
	stops // a failure that no on error handles
)

// follow gives what the file does, in order. A question is "ask i3".
func follow(tasks [][]line, refuses refusal) (m *model, worked bool) {
	m = &model{
		tasks: tasks, refuses: refuses, asked: map[string]int{}, worked: map[int]bool{}, changed: map[string]change{}, results: map[int][]string{},
		items: map[string]string{},
	}
	return m, m.task(len(tasks) - 1)
}

func (m *model) task(i int) bool {
	if worked, seen := m.worked[i]; seen {
		return worked
	}
	word, kind, handled := m.word, m.kind, m.handled
	m.word, m.kind, m.handled = "first", outsideKind, nil
	m.worked[i] = m.whole(m.tasks[i]) < fails
	m.results[i] = m.handled
	m.word, m.kind, m.handled = word, kind, handled
	return m.worked[i]
}

// whole runs a task or a function to its end, with its on exit.
func (m *model) whole(body []line) ending {
	around := m.exits
	m.exits = nil
	end := m.lines(body)
	for _, exit := range slices.Backward(m.exits) {
		first := m.reason
		cleaned := m.lines(exit)
		if end >= fails {
			m.reason = first
		} else if cleaned >= fails {
			end = cleaned
		}
	}
	m.exits = around
	return end
}

func (m *model) lines(lines []line) ending {
	isLater := false
	for _, l := range lines {
		if l.kind == "env" {
			one, seen := m.changed[l.id]
			if !seen { // in the second turn of a for, each line is below all of them
				one.isLater = isLater
			}
			one.fromOutside = one.fromOutside || m.kind == outsideKind
			m.changed[l.id] = one
			isLater = true
		}
		if end := m.line(l); end != goesOn {
			return end
		}
	}
	return goesOn
}

// failed runs the on error of a command, and keeps the failure for the result line.
func (m *model) failed(l line) ending {
	command := "f" + l.id
	if l.kind == "set" || l.kind == "env" {
		command = "go look " + l.id + " " + l.what
	} else if l.function == nil {
		command = "go act " + l.id + " " + l.what + m.values()
	}
	failure := fmt.Sprintf("%s (%s)", command, m.reason)
	end := m.lines(l.rescue)
	if end < fails {
		m.handled = append(m.handled, failure)
	}
	return end
}

// values gives the last words of a program, as a line of dale shows them.
func (m *model) values() string {
	if m.inside {
		return ""
	}
	return " " + diagnostic.Clear(m.word) + " " + diagnostic.Clear(m.kind)
}

func (m *model) line(l line) ending {
	switch l.kind {
	case "act", "look", "block", "call", "check", "value":
		end := goesOn
		if l.function != nil {
			around := m.inside
			m.inside = true
			end = m.whole(l.function)
			m.inside = around
		} else {
			if l.what == "break" {
				end, m.reason = fails, "exit code 1"
			}
			if l.kind != "look" {
				m.did = append(m.did, l.id+m.values()+" with "+m.kind)
			}
			m.trace = append(m.trace, "run "+l.id)
			m.flag = l.what == "make" || m.flag && l.what != "drop"
		}
		if end == fails && len(l.rescue) > 0 {
			if end = m.failed(l); end != goesOn || l.kind != "value" {
				return end
			}
		}
		if end >= fails {
			return end
		}
		if l.kind == "look" || l.kind == "value" {
			m.trace = append(m.trace, "print "+l.id)
		}
		return m.lines(l.body)
	case "set", "env":
		value := l.id
		if l.what != "known" { // the programs write nothing
			value = ""
			m.trace = append(m.trace, "run "+l.id)
		}
		if l.what == "break" {
			m.reason = "exit code 1"
			return m.failed(l)
		}
		if l.kind == "set" {
			m.word = value
		} else {
			m.kind = value
		}
	case "print":
		m.trace = append(m.trace, "print "+l.id)
	case "read":
		if l.what == "GONE" {
			m.lacks = true
			return stops
		}
	case "ask":
		question := "ask " + l.id
		m.trace = append(m.trace, question)
		m.asked[question]++
		if m.refuses(question, m.asked[question]-1) {
			return stops
		}
	case "needs":
		end := goesOn
		for _, task := range l.need {
			if !m.task(task) {
				end = fails
			}
		}
		return end
	case "if":
		if map[string]bool{"flag": m.flag, "no flag": !m.flag, "yes": true, "item": m.items[l.id] == "b"}[l.what] {
			return m.lines(l.body)
		}
		return m.lines(l.other)
	case "for":
		for _, item := range []string{"a", "b"} {
			m.items[l.id] = item
			if end := m.lines(l.body); end != goesOn {
				return end
			}
		}
	case "in":
		return m.lines(l.body)
	case "exit":
		m.exits = append(m.exits, l.body)
	case "return", "give":
		return returns
	case "fail":
		m.reason = l.id + " "
		return fails
	}
	return goesOn
}

// outsideKind is KIND before dale starts.
const outsideKind = "outside"

var questionID = regexp.MustCompile(`ask i\d+`)

// recorder is a screen that writes down each program, print and question that comes.
type recorder struct {
	terminal.Screen
	mu    sync.Mutex // guards trace, and lets one question come at a time
	trace []string
	did   []string // as in model
	// flag lets one program at a time change the flag, because Windows does not delete a file that another one writes.
	flag sync.Mutex
	// answer is nil if there is no person.
	answer func(questions []string) string
}

func (r *recorder) add(entries ...string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.trace = append(r.trace, entries...)
}

// start writes down a program with the words and the KIND that it gets.
func (r *recorder) start(p process.Command) {
	r.add("run " + p.Args[1])
	if p.Args[0] != "act" {
		return
	}
	entry, kind := p.Args[1], ""
	for _, word := range p.Args[3:] {
		entry += " " + diagnostic.Clear(word)
	}
	for _, variable := range p.Env {
		if name, value, _ := strings.Cut(variable, "="); name == "KIND" {
			kind = value
		}
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.did = append(r.did, entry+" with "+kind)
}

// recorded is the programs of a recorder. They only make or drop the flag.
type recorded struct {
	measured
	by *recorder
}

func (r recorded) Start(p process.Command, _ process.UnitID) (process.Running, error) {
	flag := filepath.Join(p.Dir, "flag")
	r.by.start(p)
	r.by.flag.Lock()
	defer r.by.flag.Unlock()
	switch p.Args[2] {
	case "make":
		return r.measured, os.WriteFile(flag, nil, 0o600)
	case "drop":
		return r.measured, os.RemoveAll(flag)
	case "break":
		return refusing{exit: process.Exit{Code: 1}}, nil
	}
	return r.measured, nil
}

func (r *recorder) PrintText(_ terminal.Stream, _ string, text diagnostic.Text) {
	if line := strings.TrimSpace(text.String()); !strings.HasPrefix(line, "word") {
		r.add("print " + line)
	}
}

func (r *recorder) Note(text diagnostic.Text) {
	r.add(questionID.FindAllString(text.String(), -1)...)
}

func (r *recorder) CanAsk() bool { return r.answer != nil }

func (r *recorder) Ask(_ context.Context, text diagnostic.Text) (string, error) {
	if r.answer == nil {
		return "", terminal.ErrNoTerminal
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	questions := questionID.FindAllString(text.String(), -1)
	r.trace = append(r.trace, questions...)
	return r.answer(questions), nil
}

// performed is what came of a run.
type performed struct {
	code    int
	trace   []string
	text    string
	planned *plan.Plan
	dryRun  string
	did     []string // as in model
}

func performWith(t *testing.T, file string, approved bool, answer func([]string) string) performed {
	t.Helper()
	r := &recorder{answer: answer}
	history := &kept{runs: map[string]schedule.PastRun{}}
	var p performed
	p.code, p.text = runWith(t, file, func(o *run.Options) {
		r.Screen, o.Screen, o.Programs, o.Confirmed, o.History, p.planned = o.Screen, r, recorded{by: r}, approved, history, o.Plan
		steps, err := o.Plan.TextWithSteps() // before the run, which changes the values
		if err != nil {
			t.Fatal(err)
		}
		p.dryRun = steps.String()
	})
	p.trace, p.did = r.trace, r.did
	for task, ran := range history.runs {
		if ran.Duration < 0 || ran.Duration > time.Hour {
			t.Fatalf("%s wrote the duration %v\n%s", task, ran.Duration, file)
		}
	}
	return p
}

// answers is a person who says no to what refuses says, and yes to the rest.
func answers(refuses refusal) func([]string) string {
	seen := map[string]int{}
	return func(asked []string) string {
		answer := "y"
		for _, question := range asked {
			if refuses(question, seen[question]) {
				answer = "n"
			}
			seen[question]++
		}
		return answer
	}
}

// ofEach gives the lines of each task, because the order between parallel tasks depends on the time.
func ofEach(tasks [][]line, trace []string) [][]string {
	owner := map[string]int{}
	for i, body := range tasks {
		each(body, func(l line) { owner[l.id] = i })
	}
	parts := make([][]string, len(tasks))
	for _, entry := range trace {
		_, id, _ := strings.Cut(entry, " ")
		parts[owner[id]] = append(parts[owner[id]], entry)
	}
	return parts
}

func each(lines []line, do func(line)) {
	for _, l := range lines {
		do(l)
		each(l.parts(), do)
	}
}

func isQuestion(entry string) bool { return strings.HasPrefix(entry, "ask ") }

func questionsOf(trace []string) []string {
	return slices.DeleteFunc(slices.Clone(trace), func(entry string) bool { return !isQuestion(entry) })
}

func workOf(trace []string) []string { return slices.DeleteFunc(slices.Clone(trace), isQuestion) }

// The seed is fixed, so a file that fails fails again. A change of the generator can take another seed.
func TestARandomFileRunsInTheWrittenOrderAndNothingBelowAQuestionRunsWithoutAYes(t *testing.T) {
	t.Setenv("KIND", outsideKind)
	t.Setenv("GIVEN", "given")
	for name, parallel := range map[string]bool{"one task at a time": false, "parallel tasks": true} {
		t.Run(name, func(t *testing.T) {
			w := &writer{Rand: rand.New(rand.NewPCG(1, 1)), parallel: parallel}
			refused, stopped := 0, 0
			for range 300 {
				m, isRefused := compareWithTheModel(t, w)
				if isRefused {
					refused++
				} else if m.lacks {
					stopped++
				}
			}
			if refused == 0 || stopped == 0 && !parallel { // the plan knows each answer of the parallel files
				t.Errorf("a missing variable refused %d calls and stopped %d at a line, want some of each", refused, stopped)
			}
		})
	}
}

func compareWithTheModel(t *testing.T, w *writer) (m *model, isRefused bool) {
	t.Helper()
	tasks := w.tasks()
	file := fileOf(tasks)
	parts := func(trace []string) [][]string {
		if w.parallel {
			return ofEach(tasks, trace)
		}
		return [][]string{trace}
	}
	m, worked := follow(tasks, nobodyRefuses)
	want := m.trace
	if _, err := planOf(t, file); err != nil {
		// An earlier line that fails hides the one that needs the variable.
		if worked || !strings.Contains(err.Error(), "GONE") {
			t.Fatalf("dale refuses the call: %v\n%s", err, file)
		}
		return m, true
	}

	p := performWith(t, file, true, nil)
	if (p.code == 0) != worked || !sameWork(parts(p.trace), parts(want)) {
		t.Fatalf("with --confirm, the code is %d and dale did\n%q\nwant\n%q\n%s", p.code, p.trace, want, file)
	}
	for i, wanted := range parts(want) {
		expectQuestions(t, file, parts(p.trace)[i], wanted, worked)
	}
	expectPlan(t, file, p.planned, want, worked)
	expectDryRun(t, file, p)
	expectValues(t, file, p, m)
	expectHandled(t, file, p, m)
	expectPrograms(t, file, p.planned, tasks, want)

	if isNamed := strings.Contains(p.dryRun, "needs the environment variable GONE"); m.lacks && !isNamed {
		t.Fatalf("a line needs GONE, and --dry-run does not say it:\n%s\n%s", p.dryRun, file)
	}

	questions := questionsOf(want)
	if len(questions) == 0 {
		return m, false
	}
	// expectStop takes a call that stopped before its first line, or one that did all above the question, the on exit and
	// the parallel tasks.
	expectStop := func(why string, got []string, refuses refusal) {
		stopped, _ := follow(tasks, refuses)
		if len(workOf(got)) > 0 && !sameWork(parts(got), parts(stopped.trace)) {
			t.Fatalf("with %s, dale did\n%q\nwant\n%q\n%s", why, got, stopped.trace, file)
		}
	}
	at := w.IntN(len(questions))
	refused, earlier := questions[at], 0
	for _, question := range questions[:at] {
		if question == refused {
			earlier++
		}
	}
	refuses := func(question string, nth int) bool { return question == refused && nth == earlier }
	p = performWith(t, file, false, answers(refuses))
	expectStop("a no to "+refused, p.trace, refuses)
	if strings.Contains(p.text, "nothing was run") && slices.ContainsFunc(actsOf(tasks), func(act string) bool { return slices.Contains(p.trace, act) }) {
		t.Fatalf("a no to %s says that nothing was run, and dale did\n%q\n%s", refused, p.trace, file)
	}

	p = performWith(t, file, false, nil)
	if p.code == 0 || p.code != 2 && !w.parallel { // the code of another task that failed can win
		t.Fatalf("without a person, the code is %d\n%s", p.code, file)
	}
	expectStop("nobody to ask", p.trace, allRefuse)
	return m, false
}

func sameWork(got, want [][]string) bool {
	return slices.EqualFunc(got, want, func(a, b []string) bool { return slices.Equal(workOf(a), workOf(b)) })
}

// actsOf gives the programs that do more than give a value.
func actsOf(tasks [][]line) (acts []string) {
	for _, body := range tasks {
		each(body, func(l line) {
			if l.kind == "act" || l.kind == "block" {
				acts = append(acts, "run "+l.id)
			}
		})
	}
	return acts
}

// expectQuestions checks that no question is lost, and that each one comes before all that is below it. A question of the
// start can be about a task that a failure then leaves out.
func expectQuestions(t *testing.T, file string, got, want []string, worked bool) {
	t.Helper()
	for i, entry := range want {
		if !isQuestion(entry) {
			continue
		}
		at := slices.Index(got, entry)
		if first := slices.Index(want, entry); at < 0 || i == first && len(workOf(got[:at])) > len(workOf(want[:i])) {
			t.Fatalf("%s is missing or comes late: dale did\n%q\nwant\n%q\n%s", entry, got, want, file)
		}
	}
	if worked && len(questionsOf(got)) != len(questionsOf(want)) {
		t.Fatalf("dale asked too much:\n%q\nwant\n%q\n%s", got, want, file)
	}
}

// expectPlan checks that the plan, and so --dry-run, knows each question of the run.
func expectPlan(t *testing.T, file string, planned *plan.Plan, want []string, worked bool) {
	t.Helper()
	sure := map[string]bool{}
	for _, q := range planned.Questions {
		question := q.Step.Text.Parts[0].Text
		sure[question] = sure[question] || q.Sure
	}
	for _, question := range questionsOf(want) {
		if _, known := sure[question]; !known {
			t.Fatalf("the plan forgot %s\n%s", question, file)
		}
	}
	for question, isSure := range sure {
		if worked && isSure && !slices.Contains(want, question) {
			t.Fatalf("%s is sure, and it did not come\n%s", question, file)
		}
	}
}

var shownID = regexp.MustCompile(`\b(go act|go look|ask) i\d+\b`)

// expectDryRun checks that --dry-run shows all that the run did, and just the questions that the call knows.
func expectDryRun(t *testing.T, file string, p performed) {
	t.Helper()
	shown := map[string]bool{}
	for _, one := range shownID.FindAllString(p.dryRun, -1) {
		kind, id, _ := strings.Cut(strings.TrimPrefix(one, "go "), " ")
		if kind != "ask" {
			kind = "run"
		}
		shown[kind+" "+id] = true
	}
	for _, entry := range p.trace {
		if !strings.HasPrefix(entry, "print ") && !shown[entry] {
			t.Fatalf("%s came, and --dry-run does not show it:\n%s\n%s", entry, p.dryRun, file)
		}
	}
	for _, q := range p.planned.Questions {
		if question := q.Step.Text.Parts[0].Text; !shown[question] {
			t.Fatalf("the call knows %s, and --dry-run does not show it:\n%s\n%s", question, p.dryRun, file)
		}
	}
	for entry := range shown {
		isKnown := slices.ContainsFunc(p.planned.Questions, func(q plan.Question) bool { return q.Step.Text.Parts[0].Text == entry })
		if isQuestion(entry) && !isKnown {
			t.Fatalf("--dry-run shows %s, and the call does not know it:\n%s\n%s", entry, p.dryRun, file)
		}
	}
}

var (
	shownAct    = regexp.MustCompile(`go act (i\d+) (?:make|drop|none|break)(?: (\S+) (\S+))?`)
	shownChange = regexp.MustCompile(`KIND = (?:"(i\d+)"|run go look (i\d+) (?:none|break))(   replaces the one from outside)?`)
)

// expectValues checks that each program gets the values of its moment, and that --dry-run shows no other one: a value that
// changes appears as its name, and each line that changes a variable of the programs appears.
func expectValues(t *testing.T, file string, p performed, m *model) {
	t.Helper()
	got, want := slices.Sorted(slices.Values(p.did)), slices.Sorted(slices.Values(m.did))
	if !slices.Equal(got, want) {
		t.Fatalf("the programs got\n%q\nwant\n%q\n%s", got, want, file)
	}
	shown := map[string][]string{}
	for _, found := range shownAct.FindAllStringSubmatch(p.dryRun, -1) {
		shown[found[1]] = found[2:]
	}
	for _, entry := range m.did {
		words, _, _ := strings.Cut(entry, " with ")
		values := strings.Fields(words)
		for i, value := range values[1:] {
			if text := shown[values[0]][i]; text != value && !strings.HasPrefix(text, "${") {
				t.Fatalf("%s ran, and --dry-run shows %s:\n%s\n%s", entry, text, p.dryRun, file)
			}
		}
	}
	notes := map[string]bool{}
	for _, found := range shownChange.FindAllStringSubmatch(p.dryRun, -1) {
		notes[found[1]+found[2]] = found[3] != ""
	}
	for id, one := range m.changed {
		hasNote, isShown := notes[id]
		if !isShown || one.fromOutside && !hasNote || one.isLater && hasNote {
			t.Fatalf("%s changes KIND, from outside: %v, below another change: %v. --dry-run shows it: %v, with the note: %v\n%s\n%s",
				id, one.fromOutside, one.isLater, isShown, hasNote, p.dryRun, file)
		}
	}
}

// expectHandled checks that the result line names the failures as they were when they came.
func expectHandled(t *testing.T, file string, p performed, m *model) {
	t.Helper()
	for i, failures := range m.results {
		if !m.worked[i] {
			continue
		}
		want := ""
		if len(failures) > 0 {
			count := map[bool]string{true: "1 failure", false: fmt.Sprintf("%d failures", len(failures))}[len(failures) == 1]
			want = count + " handled: " + strings.Join(failures[:min(len(failures), 2)], ", ")
		}
		line := regexp.MustCompile(`(?m)^` + nameOf(i, m.tasks) + ` +done.*$`).FindString(p.text)
		if line == "" || !strings.Contains(line, want) || want == "" && strings.Contains(line, "handled") {
			t.Fatalf("the result line is %q, want %q in it:\n%s\n%s", line, want, p.text, file)
		}
	}
}

// expectPrograms checks that dale looks before the start for the program in the last line of each task that ran it.
func expectPrograms(t *testing.T, file string, planned *plan.Plan, tasks [][]line, want []string) {
	t.Helper()
	for i, body := range tasks {
		last, name := body[len(body)-1], nameOf(i, tasks)
		isDemanded := slices.ContainsFunc(planned.Uses, func(use plan.Use) bool { return use.Task == name && use.Need == plan.Always })
		if last.kind == "act" && slices.Contains(want, "run "+last.id) && !isDemanded {
			t.Fatalf("dale does not look for the program of %s before the start\n%s", name, file)
		}
	}
}

// thinking is a screen with a person who needs an hour for each yes.
type thinking struct {
	terminal.Screen
	now *time.Time
}

func (thinking) CanAsk() bool { return true }

func (s thinking) Ask(context.Context, diagnostic.Text) (string, error) {
	*s.now = s.now.Add(time.Hour)
	return "y", nil
}

func TestTheTimeOfThePersonIsNotOfTheTask(t *testing.T) {
	for name, steps := range map[string]string{
		"before the steps":  "print \"x\"\n  confirm \"Go?\"\n  run go",
		"between two steps": "run go\n  confirm \"Go?\"\n  run go",
		"at the end":        "print \"x\"\n  confirm \"Go?\"",
	} {
		t.Run(name, func(t *testing.T) {
			code, text := runWith(t, "task goal {\n  "+steps+"\n}\n", func(o *run.Options) {
				now := time.Now()
				o.Now = func() time.Time { return now }
				o.Screen, o.Programs = thinking{o.Screen, &now}, refusing{}
			})
			if code != 0 || !strings.Contains(text, "goal   done\n") {
				t.Errorf("the code is %d, and the time is in the result:\n%s", code, text)
			}
		})
	}
}

func TestTheTimeOfThePersonIsNotOfATimeoutAroundTheQuestion(t *testing.T) {
	for name, steps := range map[string]string{
		"one timeout":                      "run f {\n    timeout 1m\n  }",
		"the inner timeout is the nearest": "run g {\n    timeout 2m\n  }",
		"the outer timeout is the nearest": "run g {\n    timeout 30s\n  }",
	} {
		t.Run(name, func(t *testing.T) {
			file := "task goal {\n  " + steps + "\n}\nfunction g {\n  run f {\n    timeout 1m\n  }\n  run go\n}\nfunction f {\n  run go\n  confirm \"Go?\"\n  run go\n}\n"
			code, text := runWith(t, file, func(o *run.Options) {
				now := time.Now()
				o.Now = func() time.Time { return now }
				o.Screen, o.Programs = thinking{o.Screen, &now}, refusing{}
			})
			if code != 0 {
				t.Errorf("the hour of the person ends a timeout:\n%s", text)
			}
		})
	}
}

// noted is a screen that calls after when dale wrote a note.
type noted struct {
	terminal.Screen
	after func()
}

func (n noted) Note(text diagnostic.Text) {
	n.Screen.Note(text)
	n.after()
}

func TestACtrlCWhileATaskWaitsForRoomAfterItsQuestionStopsIt(t *testing.T) {
	code, text := runWith(t, "task goal {\n  print \"x\"\n  confirm \"Go?\"\n  run go\n}\n", func(o *run.Options) {
		press := ctrlC(o)
		o.Gate.Hold(1) // so that no task gets room
		o.Confirmed, o.Programs = true, refusing{}
		o.Screen = noted{o.Screen, func() { time.AfterFunc(50*time.Millisecond, press) }}
	})
	expectEnd(t, code, text, 130, "goal   stopped")
}
