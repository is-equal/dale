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
}

var conditions = map[string]string{
	"flag": `file "flag" exists`, "no flag": `not file "flag" exists`, "yes": "sure", "no": "not sure",
}

// writer makes files. In one with parallel tasks no line asks about the flag, because the time then gives the answer.
type writer struct {
	*rand.Rand
	parallel bool
	lines    int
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
	return line{kind: "if", what: what, body: body}
}

// light is a line that can come before needs.
func (w *writer) light(nested bool) line {
	kind := w.choose("ask", "look", "print", "stop", "if", "if")
	switch {
	case kind == "stop":
		return w.branch(w.line(w.choose("return", "fail")))
	case kind == "if" && nested:
		return w.line("ask")
	case kind == "if":
		return w.branch(w.light(true), w.light(true))
	}
	return w.line(kind)
}

// heavy gives lines that come only after needs. An on exit does not go in a for or in the block of a command.
func (w *writer) heavy(depth int, takesExit bool) []line {
	kind := w.choose("act", "act", "ask", "stop", "exit", "if", "for", "in", "block")
	switch {
	case kind == "stop":
		return []line{w.branch(w.line(w.choose("return", "fail")))}
	case kind == "exit" && takesExit:
		exit := w.line(kind)
		exit.body = []line{w.line("act")}
		return []line{exit, w.line("act")}
	case kind == "ask":
		return []line{w.line(kind)}
	case kind == "act" || kind == "exit" || depth > 1:
		return []line{w.line("act")}
	}
	var body []line
	for range 1 + w.IntN(3) {
		body = append(body, w.heavy(depth+1, takesExit && (kind == "if" || kind == "in"))...)
	}
	if kind == "if" {
		return []line{w.branch(body...)}
	}
	outer := w.line(kind)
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
	file.WriteString("sure: yes or no = yes\n")
	for i, body := range tasks {
		fmt.Fprintf(&file, "\ntask %s {\n%s}\n", nameOf(i, tasks), textOf(body, tasks, "  "))
	}
	return file.String()
}

func textOf(lines []line, tasks [][]line, indent string) string {
	var text strings.Builder
	for _, l := range lines {
		inside := func() string { return " {\n" + textOf(l.body, tasks, indent+"  ") + indent + "}" }
		text.WriteString(indent)
		switch l.kind {
		case "act":
			fmt.Fprintf(&text, "run go act %s %s", l.id, l.what)
		case "look":
			fmt.Fprintf(&text, "%s = run go look %s %s\n%sprint \"%s ${%s}\"", l.id, l.id, l.what, indent, l.id, l.id)
		case "ask":
			fmt.Fprintf(&text, "confirm \"ask %s\"", l.id)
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
			text.WriteString("if " + conditions[l.what] + inside())
		case "for":
			text.WriteString("for " + l.id + ` in ["a", "b"]` + inside())
		case "in":
			text.WriteString(`in "."` + inside())
		case "block":
			fmt.Fprintf(&text, "run go act %s %s%s", l.id, l.what, inside())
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
}

type ending int

const (
	goesOn ending = iota
	returns
	fails
)

// follow gives what the file does, in order. A question is "ask i3".
func follow(tasks [][]line, refuses refusal) (trace []string, worked bool) {
	m := &model{tasks: tasks, refuses: refuses, asked: map[string]int{}, worked: map[int]bool{}}
	worked = m.task(len(tasks) - 1)
	return m.trace, worked
}

func (m *model) task(i int) bool {
	if worked, seen := m.worked[i]; seen {
		return worked
	}
	around := m.exits
	m.exits = nil
	m.worked[i] = m.lines(m.tasks[i]) != fails
	for _, exit := range slices.Backward(m.exits) {
		m.lines(exit)
	}
	m.exits = around
	return m.worked[i]
}

func (m *model) lines(lines []line) ending {
	for _, l := range lines {
		if end := m.line(l); end != goesOn {
			return end
		}
	}
	return goesOn
}

func (m *model) line(l line) ending {
	switch l.kind {
	case "act", "look", "block":
		m.trace = append(m.trace, "run "+l.id)
		m.flag = l.what == "make" || m.flag && l.what != "drop"
		if l.kind == "look" {
			m.trace = append(m.trace, "print "+l.id)
		}
		return m.lines(l.body)
	case "print":
		m.trace = append(m.trace, "print "+l.id)
	case "ask":
		question := "ask " + l.id
		m.trace = append(m.trace, question)
		m.asked[question]++
		if m.refuses(question, m.asked[question]-1) {
			return fails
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
		if map[string]bool{"flag": m.flag, "no flag": !m.flag, "yes": true}[l.what] {
			return m.lines(l.body)
		}
	case "for":
		return m.lines(slices.Concat(l.body, l.body))
	case "in":
		return m.lines(l.body)
	case "exit":
		m.exits = append(m.exits, l.body)
	case "return":
		return returns
	case "fail":
		return fails
	}
	return goesOn
}

var questionID = regexp.MustCompile(`ask i\d+`)

// recorder is a screen that writes down each program, print and question that comes.
type recorder struct {
	terminal.Screen
	mu    sync.Mutex // guards trace, and lets one question come at a time
	trace []string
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

// recorded is the programs of a recorder. They only make or drop the flag.
type recorded struct {
	measured
	by *recorder
}

func (r recorded) Start(p process.Command, _ process.UnitID) (process.Running, error) {
	flag := filepath.Join(p.Dir, "flag")
	r.by.add("run " + p.Args[1])
	r.by.flag.Lock()
	defer r.by.flag.Unlock()
	switch p.Args[2] {
	case "make":
		return r.measured, os.WriteFile(flag, nil, 0o600)
	case "drop":
		return r.measured, os.RemoveAll(flag)
	}
	return r.measured, nil
}

func (r *recorder) PrintText(_ terminal.Stream, _ string, text diagnostic.Text) {
	r.add("print " + strings.TrimSpace(text.String()))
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
}

func performWith(t *testing.T, file string, approved bool, answer func([]string) string) performed {
	t.Helper()
	r := &recorder{answer: answer}
	history := &kept{runs: map[string]schedule.PastRun{}}
	var p performed
	p.code, p.text = runWith(t, file, func(o *run.Options) {
		r.Screen, o.Screen, o.Programs, o.Confirmed, o.History, p.planned = o.Screen, r, recorded{by: r}, approved, history, o.Plan
	})
	p.trace = r.trace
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
		each(l.body, do)
	}
}

func isQuestion(entry string) bool { return strings.HasPrefix(entry, "ask ") }

func questionsOf(trace []string) []string {
	return slices.DeleteFunc(slices.Clone(trace), func(entry string) bool { return !isQuestion(entry) })
}

func workOf(trace []string) []string { return slices.DeleteFunc(slices.Clone(trace), isQuestion) }

// The seed is fixed, so a file that fails fails again. A change of the generator can take another seed.
func TestARandomFileRunsInTheWrittenOrderAndNothingBelowAQuestionRunsWithoutAYes(t *testing.T) {
	for name, parallel := range map[string]bool{"one task at a time": false, "parallel tasks": true} {
		t.Run(name, func(t *testing.T) {
			w := &writer{Rand: rand.New(rand.NewPCG(1, 1)), parallel: parallel}
			for range 300 {
				compareWithTheModel(t, w)
			}
		})
	}
}

func compareWithTheModel(t *testing.T, w *writer) {
	t.Helper()
	tasks := w.tasks()
	file := fileOf(tasks)
	parts := func(trace []string) [][]string {
		if w.parallel {
			return ofEach(tasks, trace)
		}
		return [][]string{trace}
	}
	want, worked := follow(tasks, nobodyRefuses)

	p := performWith(t, file, true, nil)
	if (p.code == 0) != worked || !sameWork(parts(p.trace), parts(want)) {
		t.Fatalf("with --confirm, the code is %d and dale did\n%q\nwant\n%q\n%s", p.code, p.trace, want, file)
	}
	for i, wanted := range parts(want) {
		expectQuestions(t, file, parts(p.trace)[i], wanted, worked)
	}
	expectPlan(t, file, p.planned, want, worked)
	expectPrograms(t, file, p.planned, tasks, want)

	questions := questionsOf(want)
	if len(questions) == 0 {
		return
	}
	// expectStop takes a call that stopped before its first line, or one that did all above the question, the on exit and
	// the parallel tasks.
	expectStop := func(why string, got []string, refuses refusal) {
		stopped, _ := follow(tasks, refuses)
		if len(workOf(got)) > 0 && !sameWork(parts(got), parts(stopped)) {
			t.Fatalf("with %s, dale did\n%q\nwant\n%q\n%s", why, got, stopped, file)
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
		sure[q.Step.Text.Parts[0].Text] = q.Sure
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
