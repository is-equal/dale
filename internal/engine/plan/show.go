package plan

import (
	"slices"
	"strconv"

	"github.com/is-equal/dale/internal/diagnostic"
	"github.com/is-equal/dale/internal/engine/eval"
	"github.com/is-equal/dale/internal/language/check"
	"github.com/is-equal/dale/internal/language/syntax"
	"github.com/is-equal/dale/internal/language/value"
)

// Text is the list of the tasks that the question shows.
func (p *Plan) Text() diagnostic.Text {
	lines := make([]diagnostic.Text, len(p.Tasks))
	for i, task := range p.Tasks {
		lines[i] = diagnostic.Say("  <task>", p.title(task))
	}
	return diagnostic.Join(lines, "\n")
}

func (p *Plan) title(task *Task) diagnostic.Text {
	room := diagnostic.Spaces(digits(len(p.Tasks)) - digits(task.Number))
	title := diagnostic.Say("<room><number>  <label>", room, diagnostic.Count(task.Number), task.Label())
	if task.unreached {
		return diagnostic.Say("<title>   skipped", title)
	}
	return title
}

func digits(n int) int { return len(strconv.Itoa(n)) }

// TextWithSteps is the plan that --dry-run shows: also the steps of each task, the questions and the tasks
// that can run at the same time. Its error is a step that it cannot show.
func (p *Plan) TextWithSteps() (diagnostic.Text, error) {
	var lines []diagnostic.Text
	s := &shower{world: p.World, brief: map[*check.Function]bool{}}
	for _, block := range p.blocks() {
		indent := 2
		if len(block.tasks) > 1 {
			lines = append(lines, diagnostic.Say("  At the same time"))
			indent = 4
		}
		for i, task := range block.tasks {
			line := []diagnostic.Text{diagnostic.Spaces(indent), p.title(task)}
			if after := block.after[i]; len(after) > 0 {
				line = append(line, diagnostic.Say(", after <numbers>", listed(after)))
			}
			s.begin(task, p.Questions)
			if !task.unreached {
				s.steps(task.Frame.Clone(), task.Check.Decl.Body.Steps, false)
			}
			if len(s.asks) > 0 {
				line = append(line, diagnostic.Say("   <asks>", diagnostic.Join(s.asks, ", ")))
			}
			lines = append(lines, diagnostic.Concat(line...))
			for _, step := range s.lines {
				lines = append(lines, diagnostic.Concat(diagnostic.Spaces(indent+digits(len(p.Tasks))+4), step))
			}
		}
	}
	return diagnostic.Join(lines, "\n"), s.unknown
}

// shower writes the steps that will run. It leaves out what only shows a text or keeps a value that the plan
// knows, because that value is already in the lines that use it.
type shower struct {
	world *eval.World
	task  *Task
	lines []diagnostic.Text // of the task
	asks  []diagnostic.Text // of the task, before the first one runs
	// moments has the questions of the task that the call can reach.
	moments map[*syntax.Confirm]moment
	depth   int
	unknown error // the first step that it cannot show
	// visits and brief stop functions that call others twice, as in walker.
	visits int
	brief  map[*check.Function]bool
}

func (s *shower) begin(task *Task, questions []Question) {
	s.task, s.lines, s.asks, s.moments = task, nil, nil, map[*syntax.Confirm]moment{}
	for _, q := range questions {
		if q.Task == task {
			s.moments[q.Step] = q.moment
		}
	}
}

func (s *shower) add(line diagnostic.Text) {
	s.lines = append(s.lines, diagnostic.Concat(diagnostic.Spaces(2*s.depth), line))
}

func (s *shower) inside(show func()) {
	s.depth++
	show()
	s.depth--
}

// block leaves the title out if there is nothing to show below it.
func (s *shower) block(title diagnostic.Text, show func()) {
	before := len(s.lines)
	s.add(title)
	s.inside(show)
	if len(s.lines) == before+1 {
		s.lines = s.lines[:before]
	}
}

// steps tells whether the task or the function always ends in one of the steps. unsure tells whether only
// the run knows if they run.
func (s *shower) steps(frame *eval.Frame, steps []syntax.Step, unsure bool) (ends bool) {
	for _, step := range steps {
		s.visits++
		if s.step(frame, step, unsure) {
			return true
		}
	}
	return false
}

func (s *shower) step(frame *eval.Frame, step syntax.Step, unsure bool) (ends bool) {
	project := s.world.Project
	switch step := step.(type) {
	case *syntax.Run:
		return s.run(frame, step, unsure)
	case *syntax.Check:
		onError, note := s.onError(frame, step.OnError)
		notes := append(s.stdin(frame, step.Stdin), diagnostic.Say("up to <time>", diagnostic.FromFile(step.Timeout.Raw)))
		s.command(frame, diagnostic.Say("check "), &step.Command, append(notes, note...))
		s.lines = append(s.lines, onError...)
	case *syntax.Assign:
		name := diagnostic.FromFile(step.Name.Name)
		line := s.assignment(frame, &step.Name, diagnostic.Say("<name> = ", name), step.Value)
		if err := preview(project, frame, step); line != (diagnostic.Text{}) && (err != nil || !project.Known(step.Value)) {
			s.add(line)
		}
	case *syntax.EnvSet:
		name := diagnostic.FromFile(step.Name.Name)
		if line := s.assignment(frame, &step.Name, diagnostic.Say("env <name> = ", name), step.Value); line != (diagnostic.Text{}) {
			s.add(line)
		}
		if v, known := s.known(frame, step.Value); known {
			frame.SetEnv(step, v)
		} else {
			frame.Forget(step.Name.Name)
		}
	case *syntax.Action:
		if step.Form != syntax.ListAdd {
			s.meetUnknown(step)
			return false
		}
		s.listAdd(frame, step)
	case *syntax.Print: // it changes nothing
	case *syntax.Needs:
		s.needs(step)
	case *syntax.Confirm:
		s.confirm(frame, step)
	case *syntax.In:
		s.block(diagnostic.Say("in <folder>", s.value(frame, step.Folder)), func() { ends = s.steps(frame, step.Body.Steps, unsure) })
		return ends
	case *syntax.If:
		return s.choose(frame, step, unsure)
	case *syntax.For:
		s.repeat(frame, step)
	case *syntax.OnExit:
		s.block(diagnostic.Say("on exit"), func() { s.steps(frame.Clone(), step.Body.Steps, true) })
	case *syntax.Fail:
		s.add(diagnostic.Say("fail <text>", s.text(frame, step.Text.Parts).Quoted()))
		return true
	case *syntax.Return:
		if unsure {
			s.add(diagnostic.Say("return"))
		}
		return true
	default:
		s.meetUnknown(step)
	}
	return false
}

// needs has a line only below another one, to show where the tasks run. They have their own place in the plan.
func (s *shower) needs(step *syntax.Needs) {
	if len(s.lines) == 0 {
		return
	}
	var labels []diagnostic.Text
	for _, task := range s.task.Group(step).Tasks {
		labels = append(labels, task.Label())
	}
	s.add(diagnostic.Say("needs <tasks>", diagnostic.Join(labels, ", ")))
}

// confirm shows a question of the start beside the task, and another one at its line.
func (s *shower) confirm(frame *eval.Frame, step *syntax.Confirm) {
	now, verb := s.moments[step], diagnostic.Say("may ask")
	if now.Sure {
		verb = diagnostic.Say("asks")
	}
	line := diagnostic.Say("<verb> <text>", verb, s.text(frame, step.Text.Parts).Quoted())
	if now.AtStart {
		s.asks = append(s.asks, line)
		return
	}
	s.add(line)
}

func (s *shower) meetUnknown(step syntax.Step) {
	if s.unknown == nil {
		s.unknown = UnknownStep(step)
	}
}

func (s *shower) run(frame *eval.Frame, step *syntax.Run, unsure bool) (ends bool) {
	onError, note := s.onError(frame, step.OnError)
	s.command(frame, diagnostic.Text{}, &step.Command, append(s.stdin(frame, step.Stdin), note...))
	if step.Then != nil {
		s.inside(func() { ends = s.steps(frame, step.Then.Steps, unsure || step.OnError != nil) })
	}
	s.lines = append(s.lines, onError...)
	return ends && step.OnError == nil
}

// onError gives the lines of the block, or a note for the command if there is nothing to show. The task goes on
// after such a block, because fail and return have a line.
func (s *shower) onError(frame *eval.Frame, block *syntax.Block) (lines, note []diagnostic.Text) {
	if block == nil {
		return nil, nil
	}
	before := s.lines
	s.lines = nil
	s.inside(func() {
		s.block(diagnostic.Say("on error"), func() { s.steps(frame.Clone(), block.Steps, true) })
	})
	lines, s.lines = s.lines, before
	if len(lines) == 0 {
		return nil, []diagnostic.Text{diagnostic.Say("continues if it fails")}
	}
	return lines, nil
}

func (s *shower) stdin(frame *eval.Frame, in *syntax.Stdin) []diagnostic.Text {
	if in == nil {
		return nil
	}
	if in.File {
		return []diagnostic.Text{diagnostic.Say("stdin file <path>", s.value(frame, in.Value))}
	}
	if name, ok := in.Value.(*syntax.Name); ok {
		return []diagnostic.Text{diagnostic.Say("stdin <name>", diagnostic.FromFile(name.Name))}
	}
	return []diagnostic.Text{diagnostic.Say("stdin <text>", s.value(frame, in.Value))}
}

// command shows a program, or a function with its steps.
func (s *shower) command(frame *eval.Frame, before diagnostic.Text, c *syntax.Command, notes []diagnostic.Text) {
	if c.Folder != nil {
		withoutFolder := &syntax.Command{Words: c.Words}
		s.block(diagnostic.Say("in <folder>", s.value(frame, c.Folder)), func() { s.command(frame, before, withoutFolder, notes) })
		return
	}
	call := s.world.Project.CallOf(c)
	if call == nil {
		s.add(withNotes(before, diagnostic.Join(s.words(frame, c.Words), " "), notes))
		return
	}
	if before == (diagnostic.Text{}) {
		before = diagnostic.Say("function ")
	}
	s.add(withNotes(before, s.call(frame, call), notes))
	isTired := s.visits > maxVisits
	if isTired && s.brief[call.Function] {
		return
	}
	s.brief[call.Function] = isTired
	inside := (&walker{world: s.world}).enter(frame, call, situation{need: InIf})
	inside.SetArgs(s.args(frame, call.Rest))
	s.inside(func() { s.steps(inside, call.Function.Decl.Body.Steps, false) })
}

func withNotes(before, command diagnostic.Text, notes []diagnostic.Text) diagnostic.Text {
	line := []diagnostic.Text{before, command}
	for _, note := range notes {
		line = append(line, diagnostic.Say("   <note>", note))
	}
	return diagnostic.Concat(line...)
}

func (s *shower) call(frame *eval.Frame, call *check.Call) diagnostic.Text {
	words := []diagnostic.Text{diagnostic.FromFile(call.Function.Decl.Name.Name)}
	for _, p := range call.Function.Params {
		word, given := call.Args[p.Name]
		if !given {
			continue
		}
		shown := diagnostic.Join(s.words(frame, []syntax.Word{word}), ",")
		// The file can have a part of the secret.
		isWritten := slices.ContainsFunc(word.Parts, func(part syntax.Part) bool { return part.Name == nil })
		if p.Type.Secret && isWritten {
			shown = value.Mark(p.Name)
		}
		words = append(words, diagnostic.Say("<name>=<value>", diagnostic.FromFile(p.Name), shown))
	}
	if len(call.Rest) > 0 {
		words = append(append(words, diagnostic.Say("--")), s.words(frame, call.Rest)...)
	}
	return diagnostic.Join(words, " ")
}

// args gives no value if the plan does not know one of the words.
func (s *shower) args(frame *eval.Frame, rest []syntax.Word) value.Value {
	for _, word := range rest {
		if !s.world.Project.KnownWord(word) {
			return value.Value{}
		}
	}
	words, err := frame.Words(rest)
	if err != nil {
		return value.Value{}
	}
	return value.NewList(words...)
}

// assignment is empty for a secret, because the file can have a part of its text.
func (s *shower) assignment(frame *eval.Frame, name *syntax.Name, before diagnostic.Text, e syntax.Expr) diagnostic.Text {
	if capture, ok := e.(*syntax.Capture); ok {
		s.command(frame, diagnostic.Say("<name>run ", before), &capture.Command, nil)
		return diagnostic.Text{}
	}
	if frame.IsSecret(name) {
		return diagnostic.Text{}
	}
	return diagnostic.Concat(before, s.value(frame, e))
}

func (s *shower) listAdd(frame *eval.Frame, step *syntax.Action) {
	name := step.Subject.(*syntax.Name)
	item := s.value(frame, step.Argument)
	if s.world.Project.Known(step.Argument) {
		if err := frame.Add(step, eval.NeverOver); err == nil {
			return
		}
	}
	frame.Forget(name.Name)
	if !frame.IsSecret(name) {
		s.add(diagnostic.Say("list <name> add <item>", diagnostic.FromFile(name.Name), item))
	}
}

// choose shows only the steps of the side that runs, or the questions that only the run answers.
func (s *shower) choose(frame *eval.Frame, step *syntax.If, unsure bool) (ends bool) {
	before, titles := len(s.lines), 0
	otherwise := step.Else
	for i, branch := range step.Branches {
		yes, known := answer(s.world.Project, frame, branch.Question)
		if !known {
			title := diagnostic.Say("if ")
			if titles > 0 {
				title = diagnostic.Say("else if ")
			}
			s.add(diagnostic.Concat(title, written(s.world.Project, branch.Question)))
			titles++
			s.inside(func() { s.steps(frame.Clone(), branch.Body.Steps, true) })
			continue
		}
		if yes {
			otherwise = &step.Branches[i].Body
			break
		}
	}
	if titles == 0 {
		return otherwise != nil && s.steps(frame, otherwise.Steps, unsure)
	}
	if otherwise != nil {
		s.block(diagnostic.Say("else"), func() { s.steps(frame.Clone(), otherwise.Steps, true) })
	}
	if len(s.lines) == before+titles {
		s.lines = s.lines[:before]
	}
	for _, body := range bodies(step) {
		forgetChanges(frame, body)
	}
	return false
}

// known gives the value of an expression, also without the disk.
func (s *shower) known(frame *eval.Frame, e syntax.Expr) (v value.Value, known bool) {
	if !s.world.Project.Known(e) {
		return value.Value{}, false
	}
	v, err := frame.Expr(e, eval.NeverOver)
	return v, err == nil
}

// repeat shows the steps once, with the name of the item, because a list can be long.
func (s *shower) repeat(frame *eval.Frame, step *syntax.For) {
	if list, known := s.known(frame, step.Items); known && len(list.Items()) == 0 {
		return
	}
	title := diagnostic.Say("for <name> in <items>", diagnostic.FromFile(step.Name.Name), s.value(frame, step.Items))
	forgetChanges(frame, step.Body.Steps)
	frame.Forget(step.Name.Name)
	s.block(title, func() { s.steps(frame, step.Body.Steps, true) })
	forgetChanges(frame, step.Body.Steps)
}

// forgetChanges takes the value out of each name that steps change, because the plan does not know whether they
// run or how many times.
func forgetChanges(frame *eval.Frame, steps []syntax.Step) {
	has(steps, func(step syntax.Step) bool {
		if name := syntax.Changed(step); name != nil {
			frame.Forget(name.Name)
		}
		return false
	})
}

// value shows a known value, or else the text of the file with the names that have one filled in.
func (s *shower) value(frame *eval.Frame, e syntax.Expr) diagnostic.Text {
	if v, known := s.known(frame, e); known {
		return eval.Shown(v)
	}
	// The last line shows every other value as the file writes it.
	//exhaustive:ignore
	switch e := e.(type) {
	case *syntax.Text:
		return s.text(frame, e.Parts).Quoted()
	case *syntax.List:
		items := make([]diagnostic.Text, len(e.Items))
		for i, item := range e.Items {
			items[i] = s.value(frame, item)
		}
		return eval.ShownList(items)
	}
	return written(s.world.Project, e)
}

// written gives a piece as the file has it, with *** for what it compares with a secret.
func written(project *check.Project, piece check.Piece) diagnostic.Text {
	text, start := []rune(project.Written(piece)), piece.Place()
	hidden := besideSecrets(project, piece)
	slices.Reverse(hidden)
	for _, at := range hidden {
		from := at.Column - start.Column
		if at.Line == start.Line && from < len(text) {
			text = slices.Replace(text, from, min(from+at.Width, len(text)), []rune("***")...)
		}
	}
	return diagnostic.FromFile(string(text))
}

// besideSecrets gives the places, in order, of the texts and numbers that a piece compares with a secret,
// because they can be the secret.
func besideSecrets(project *check.Project, piece check.Piece) []diagnostic.Place {
	var found []diagnostic.Place
	// Every part of the tree is a piece, and only these can hold a comparison.
	//exhaustive:ignore
	switch piece := piece.(type) {
	case *syntax.Logic:
		for _, part := range piece.Parts {
			found = append(found, besideSecrets(project, part)...)
		}
	case *syntax.Not:
		return besideSecrets(project, piece.Question)
	case *syntax.Asked:
		return besideSecrets(project, piece.Value)
	case *syntax.Conditional:
		return besideSecrets(project, piece.Question)
	case *syntax.Comparison:
		// Only the right side can be a text.
		found = besideSecrets(project, piece.Left)
		if project.IsSecret(piece.Left) {
			found = append(found, literal(piece.Right)...)
		}
	case *syntax.Action:
		if !project.IsSecret(piece.Subject) {
			return nil
		}
		if piece.Pattern != nil {
			return []diagnostic.Place{piece.Pattern.At}
		}
		return literal(piece.Argument)
	}
	return found
}

// literal gives the place of a value that the file writes, or of each one in a list. An empty text has nothing to hide.
func literal(e syntax.Expr) []diagnostic.Place {
	switch e := e.(type) {
	case *syntax.Text:
		if len(e.Parts) == 0 {
			return nil
		}
	case *syntax.List:
		var found []diagnostic.Place
		for _, item := range e.Items {
			found = append(found, literal(item)...)
		}
		return found
	case *syntax.Number, *syntax.Version, *syntax.Wildcard:
	default:
		return nil
	}
	return []diagnostic.Place{e.Place()}
}

// words shows each argument of a command. A name without a known value stays as ${name}.
func (s *shower) words(frame *eval.Frame, words []syntax.Word) []diagnostic.Text {
	var shown []diagnostic.Text
	for _, word := range words {
		if word.Spread == nil {
			shown = append(shown, s.text(frame, word.Parts).Clear())
			continue
		}
		list, known := s.known(frame, word.Spread)
		if !known {
			shown = append(shown, value.Mark(word.Spread.Name+"..."))
			continue
		}
		for _, item := range list.Items() {
			shown = append(shown, item.Text().Clear())
		}
	}
	return shown
}

func (s *shower) text(frame *eval.Frame, parts []syntax.Part) diagnostic.Text {
	texts := make([]diagnostic.Text, len(parts))
	for i, part := range parts {
		if part.Name == nil {
			texts[i] = diagnostic.FromFile(part.Text)
			continue
		}
		v, known := s.known(frame, part.Name)
		if !known {
			texts[i] = value.Mark(part.Name.Name)
			continue
		}
		texts[i] = v.Text()
	}
	return diagnostic.Concat(texts...)
}
