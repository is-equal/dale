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
	"testing"
	"time"

	"github.com/is-equal/dale/internal/diagnostic"
	"github.com/is-equal/dale/internal/engine/plan"
	"github.com/is-equal/dale/internal/engine/process"
	"github.com/is-equal/dale/internal/engine/run"
	"github.com/is-equal/dale/internal/terminal"
)

// line is one line of a random file. The programs make or drop the file flag, so the order changes the answers.
type line struct {
	kind string
	id   string
	what string // the change of an act, or the condition of an if
	task int    // of a needs
	body []line
}

var conditions = map[string]string{
	"flag": `file "flag" exists`, "no flag": `not file "flag" exists`, "yes": "sure", "no": "not sure",
}

type writer struct {
	*rand.Rand
	lines int
}

func (w *writer) choose(options ...string) string { return options[w.IntN(len(options))] }

func (w *writer) line(kind string) line {
	w.lines++
	return line{kind: kind, id: fmt.Sprintf("i%d", w.lines), what: w.choose("make", "drop", "none")}
}

func (w *writer) branch(body ...line) line {
	return line{kind: "if", what: w.choose("flag", "no flag", "yes", "no"), body: body}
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
	for i := range tasks {
		var body []line
		for range w.IntN(4) {
			body = append(body, w.light(false))
		}
		for other := range i {
			if w.IntN(5) < 3 {
				body = slices.Insert(body, w.IntN(len(body)+1), line{kind: "needs", task: other})
			}
		}
		for range w.IntN(4) {
			body = append(body, w.heavy(0, true)...)
		}
		tasks[i] = append(body, w.line("act"))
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
			text.WriteString("needs " + nameOf(l.task, tasks))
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

// model runs a file in the written order, and nothing else. refused is the number of the question that gets a no.
type model struct {
	tasks   [][]line
	refused int
	flag    bool
	asked   int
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

const nobody = -1

// follow gives what the file does, in order. A question is "ask i3".
func follow(tasks [][]line, refused int) (trace []string, worked bool) {
	m := &model{tasks: tasks, refused: refused, worked: map[int]bool{}}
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
		m.trace = append(m.trace, "ask "+l.id)
		m.asked++
		if m.asked-1 == m.refused {
			return fails
		}
	case "needs":
		if !m.task(l.task) {
			return fails
		}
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
	trace []string
	// answer is nil if there is no person.
	answer func(questions []string) string
}

// recorded is the programs of a recorder. They only make or drop the flag.
type recorded struct {
	refusing
	by *recorder
}

func (r recorded) Start(p process.Command, _ process.UnitID) (process.Running, error) {
	flag := filepath.Join(p.Dir, "flag")
	r.by.trace = append(r.by.trace, "run "+p.Args[1])
	switch p.Args[2] {
	case "make":
		return r.refusing, os.WriteFile(flag, nil, 0o600)
	case "drop":
		return r.refusing, os.RemoveAll(flag)
	}
	return r.refusing, nil
}

func (r *recorder) PrintText(_ terminal.Stream, _ string, text diagnostic.Text) {
	r.trace = append(r.trace, "print "+strings.TrimSpace(text.String()))
}

func (r *recorder) Note(text diagnostic.Text) {
	r.trace = append(r.trace, questionID.FindAllString(text.String(), -1)...)
}

func (r *recorder) CanAsk() bool { return r.answer != nil }

func (r *recorder) Ask(_ context.Context, text diagnostic.Text) (string, error) {
	if r.answer == nil {
		return "", terminal.ErrNoTerminal
	}
	questions := questionID.FindAllString(text.String(), -1)
	r.trace = append(r.trace, questions...)
	return r.answer(questions), nil
}

// performWith runs the file and gives what came, and the questions of the plan.
func performWith(t *testing.T, file string, approved bool, answer func([]string) string) (code int, trace []string, planned []plan.Question) {
	t.Helper()
	r := &recorder{answer: answer}
	code, _ = runWith(t, file, func(o *run.Options) {
		r.Screen, o.Screen, o.Programs, o.Confirmed, planned = o.Screen, r, recorded{by: r}, approved, o.Plan.Questions
	})
	return code, r.trace, planned
}

func isQuestion(entry string) bool { return strings.HasPrefix(entry, "ask ") }

func questionsOf(trace []string) []string {
	return slices.DeleteFunc(slices.Clone(trace), func(entry string) bool { return !isQuestion(entry) })
}

func workOf(trace []string) []string { return slices.DeleteFunc(slices.Clone(trace), isQuestion) }

// The seed is fixed, so a file that fails fails again. A change of the generator can take another seed.
func TestARandomFileRunsInTheWrittenOrderAndNothingBelowAQuestionRunsWithoutAYes(t *testing.T) {
	w := &writer{Rand: rand.New(rand.NewPCG(1, 1))}
	for range 300 {
		tasks := w.tasks()
		file := fileOf(tasks)
		want, worked := follow(tasks, nobody)

		code, got, planned := performWith(t, file, true, nil)
		if (code == 0) != worked || !slices.Equal(workOf(got), workOf(want)) {
			t.Fatalf("with --confirm, the code is %d and dale did\n%q\nwant\n%q\n%s", code, got, want, file)
		}
		expectQuestions(t, file, got, want, worked)
		expectPlan(t, file, planned, want, worked)

		questions := questionsOf(want)
		if len(questions) == 0 {
			continue
		}
		refused := w.IntN(len(questions))
		left := 0 // the earlier times of the same question, in a for
		for _, question := range questions[:refused] {
			if question == questions[refused] {
				left++
			}
		}
		_, got, _ = performWith(t, file, false, func(asked []string) string {
			if !slices.Contains(asked, questions[refused]) {
				return "y"
			}
			left--
			return map[bool]string{true: "n", false: "y"}[left < 0]
		})
		expectStop(t, file, "a no to "+questions[refused], got, tasks, refused)

		code, got, _ = performWith(t, file, false, nil)
		if code != 2 {
			t.Fatalf("without a person, the code is %d\n%s", code, file)
		}
		expectStop(t, file, "nobody to ask", got, tasks, 0)
	}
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
func expectPlan(t *testing.T, file string, planned []plan.Question, want []string, worked bool) {
	t.Helper()
	sure := map[string]bool{}
	for _, q := range planned {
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

// expectStop takes a call that stopped before its first line, or one that did all above the question and the on exit.
func expectStop(t *testing.T, file, why string, got []string, tasks [][]line, refused int) {
	t.Helper()
	want, _ := follow(tasks, refused)
	if work := workOf(got); len(work) > 0 && !slices.Equal(work, workOf(want)) {
		t.Fatalf("with %s, dale did\n%q\nwant\n%q\n%s", why, got, want, file)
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
