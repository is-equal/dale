package run

import (
	"errors"
	"slices"

	"github.com/is-equal/dale/internal/diagnostic"
	"github.com/is-equal/dale/internal/engine/eval"
	"github.com/is-equal/dale/internal/engine/plan"
	"github.com/is-equal/dale/internal/language/syntax"
	"github.com/is-equal/dale/internal/terminal"
)

// question is a confirm. raw is its text without the escapes, for a line that puts it in quotes.
type question struct {
	task      diagnostic.Text
	text, raw diagnostic.Text
}

// approval is a question that the person already answered with a yes, before the first task.
type approval struct {
	step *syntax.Confirm
	text diagnostic.Text
}

// askFirst asks together what the plan already knows. ready is false if the call ends here, with the code.
func (r *runner) askFirst() (code int, ready bool) {
	if err := r.checkPerson(); err != nil {
		return r.refuse(err), false
	}
	var asked []question
	for _, q := range r.Plan.Questions {
		if !q.AtStart {
			continue
		}
		k := r.tasks[q.Task]
		one, err := k.question(q.Frame, q.Step)
		if err != nil {
			return r.refuse(err), false
		}
		asked = append(asked, one)
		k.approved = append(k.approved, approval{q.Step, one.text}) // the call goes on only after a yes to all of them
	}
	if len(asked) == 0 {
		return 0, true
	}
	if err := r.ask(asked, nil, diagnostic.Place{}); err != nil {
		return r.refuse(err), false
	}
	return 0, true
}

// checkPerson gives the error of a call without a person if a question comes for sure, also in the middle, because to
// stop there costs more.
func (r *runner) checkPerson() error {
	if r.Confirmed || r.Screen.CanAsk() {
		return nil
	}
	var sure []question
	for _, q := range r.Plan.Questions {
		if q.Sure {
			sure = append(sure, question{task: r.tasks[q.Task].view.Title, text: r.Plan.QuestionText(q)})
		}
	}
	if len(sure) == 0 {
		return nil
	}
	return r.needsPerson(sure, nil)
}

func (r *runner) refuse(err error) int {
	if errors.Is(err, errInterrupted) {
		return r.StoppedBy().Code
	}
	f := asFailure(err)
	r.Screen.Error(f.text())
	return f.problem.Code
}

// confirm asks at its line, unless the person already answered. The steps below it run only without an error.
func (s *scope) confirm(step *syntax.Confirm) error {
	k := s.task
	one, err := k.question(s.frame, step)
	if err != nil {
		return err
	}
	if len(k.approved) > 0 && k.approved[0] == (approval{step, one.text}) {
		k.approved = k.approved[1:]
		return nil
	}
	k.arrived()
	began := k.r.Now()
	err = k.r.ask([]question{one}, k, step.At)
	s.leaveOut(k.r.Now().Sub(began))
	return s.withoutYes(err)
}

// withoutYes makes the failure final, because an on error around the function would answer in the place of the person.
func (s *scope) withoutYes(err error) error {
	f := asFailure(err)
	if f == nil {
		return err
	}
	return &failure{problem: s.withCallers(f.problem), final: true}
}

func (k *task) question(frame *eval.Frame, step *syntax.Confirm) (question, error) {
	text, err := frame.OneLine(step.Text)
	return question{k.view.Title, text, frame.Preview(step.Text)}, err
}

// ask gives nil only if the person or --confirm approved all the questions. by is the task whose line asks, at that place,
// or nil before the first task.
func (r *runner) ask(asked []question, by *task, at diagnostic.Place) error {
	if r.Confirmed {
		for _, q := range asked {
			r.Screen.Note(diagnostic.Say("confirmed by --confirm: <task>, <question>", q.task, q.raw.Quoted()))
		}
		return nil
	}
	ctx, cancel := untilClosed(r.Interrupted)
	defer cancel()
	answer, err := r.Screen.Ask(ctx, diagnostic.Say("<questions>\nContinue? [y/N] ", r.questionText(asked, by)))
	if errors.Is(err, terminal.ErrNoTerminal) {
		d := r.needsPerson(asked, by)
		d.Place = at
		if r.worked.Load() {
			d = d.WithCause(diagnostic.Say("there is no terminal to ask, and other steps already ran"))
		}
		return d
	}
	if r.interrupted() {
		return errInterrupted
	}
	if err == nil && slices.Contains([]string{"y", "Y", "yes"}, answer) {
		return nil
	}
	if by == nil {
		return diagnostic.New(diagnostic.SaidNo, diagnostic.Place{})
	}
	return r.noAtItsLine(by, at)
}

// noAtItsLine never says that nothing was run, because a program can have given a value to a line above the question.
func (r *runner) noAtItsLine(k *task, at diagnostic.Place) error {
	stopped := diagnostic.Make(diagnostic.NoInTheMiddle, at, k.view.Title)
	// First this, because another task can work and end between the two questions.
	continues := r.continuesWithout(k)
	switch {
	case r.worked.Load():
		return stopped
	case continues:
		return stopped.WithCause(diagnostic.Say("the answer was not yes, and the other tasks continue"))
	}
	return stopped.WithCause(diagnostic.Say("the answer was not yes"))
}

func (r *runner) continuesWithout(k *task) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.othersContinue(k)
}

// needsNames tells whether a question must say its task. A question at its line comes alone, and only its name tells it
// from the one of a parallel task.
func (r *runner) needsNames(asked []question, by *task) bool {
	return len(asked) > 1 || by != nil && len(r.Plan.Tasks) > 1
}

// questionText has the plan until a program worked, because then the person still decides about all of it.
func (r *runner) questionText(asked []question, by *task) diagnostic.Text {
	lines := make([]diagnostic.Text, len(asked))
	for i, q := range asked {
		lines[i] = q.text
		if r.needsNames(asked, by) {
			lines[i] = diagnostic.Say("<task>: <question>", q.task, q.text)
		}
	}
	text := diagnostic.Join(lines, "\n")
	if r.worked.Load() {
		return text
	}
	return diagnostic.Say("Plan\n<plan>\n\n<questions>", r.Plan.Text(), text)
}

func (r *runner) needsPerson(asked []question, by *task) diagnostic.Problem {
	d := diagnostic.New(diagnostic.NeedsPerson, diagnostic.Place{}, goalOf(r.Plan).Name())
	for _, q := range asked {
		line := diagnostic.Say("Question: <question>", q.text)
		if r.needsNames(asked, by) {
			line = diagnostic.Say("Question of <task>: <question>", q.task, q.text)
		}
		d = d.WithQuestion(line)
	}
	return d.WithNext(r.Next)
}

func goalOf(p *plan.Plan) *plan.Task { return p.Tasks[len(p.Tasks)-1] }
