package plan

import (
	"slices"
	"strconv"
	"strings"

	"charm.land/lipgloss/v2"

	"github.com/is-equal/dale/internal/diagnostic"
	"github.com/is-equal/dale/internal/engine/eval"
	"github.com/is-equal/dale/internal/language/check"
	"github.com/is-equal/dale/internal/language/syntax"
	"github.com/is-equal/dale/internal/language/value"
)

// gap is between a line and what it says at its end.
const gap = "   "

// Text is the list of the tasks that the question shows.
func (p *Plan) Text() string {
	lines := make([]string, len(p.Tasks))
	for i, task := range p.Tasks {
		lines[i] = "  " + p.title(task)
	}
	return strings.Join(lines, "\n")
}

func (p *Plan) title(task *Task) string {
	width := len(strconv.Itoa(len(p.Tasks)))
	return lipgloss.PlaceHorizontal(width, lipgloss.Right, strconv.Itoa(task.Number)) + "  " + task.Label()
}

// TextWithSteps is the plan that --dry-run shows: also the steps of each task, the questions and the tasks
// that can run at the same time. Its error is a step that it cannot show.
func (p *Plan) TextWithSteps() (string, error) {
	var lines []string
	s := &shower{world: p.World, brief: map[*check.Function]bool{}}
	for _, block := range p.blocks() {
		indent := "  "
		if len(block.tasks) > 1 {
			lines = append(lines, "  At the same time")
			indent = "    "
		}
		for i, task := range block.tasks {
			line := indent + p.title(task)
			if after := block.after[i]; len(after) > 0 {
				line += ", after " + listed(after)
			}
			s.lines, s.asks = nil, nil
			s.steps(task.Frame.Clone(), task.Check.Decl.Body.Steps, false)
			if len(s.asks) > 0 {
				line += gap + strings.Join(s.asks, ", ")
			}
			lines = append(lines, line)
			for _, step := range s.lines {
				lines = append(lines, indent+strings.Repeat(" ", len(strconv.Itoa(len(p.Tasks)))+4)+step)
			}
		}
	}
	return strings.Join(lines, "\n"), s.unknown
}

// shower writes the steps that will run. It leaves out what only shows a text or keeps a value that the plan
// knows, because that value is already in the lines that use it.
type shower struct {
	world   *eval.World
	lines   []string // of the task
	asks    []string // of the task
	depth   int
	unknown error // the first step that it cannot show
	// visits and brief stop functions that call others twice, as in walker.
	visits int
	brief  map[*check.Function]bool
}

func (s *shower) add(line string) {
	s.lines = append(s.lines, strings.Repeat("  ", s.depth)+line)
}

func (s *shower) inside(show func()) {
	s.depth++
	show()
	s.depth--
}

// block leaves the title out if there is nothing to show below it.
func (s *shower) block(title string, show func()) {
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
		notes := append(s.stdin(frame, step.Stdin), "up to "+step.Timeout.Raw)
		s.command(frame, "check ", &step.Command, append(notes, note...))
		s.lines = append(s.lines, onError...)
	case *syntax.Assign:
		line := s.assignment(frame, &step.Name, step.Name.Name+" = ", step.Value)
		if err := preview(project, frame, step); line != "" && (err != nil || !project.Known(step.Value)) {
			s.add(line)
		}
	case *syntax.EnvSet:
		if line := s.assignment(frame, &step.Name, "env "+step.Name.Name+" = ", step.Value); line != "" {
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
	case *syntax.Confirm:
		verb := "asks "
		if unsure {
			verb = "may ask "
		}
		s.asks = append(s.asks, verb+diagnostic.Quoted(s.text(frame, step.Text.Parts)))
	case *syntax.In:
		s.block("in "+s.value(frame, step.Folder), func() { ends = s.steps(frame, step.Body.Steps, unsure) })
		return ends
	case *syntax.If:
		return s.choose(frame, step, unsure)
	case *syntax.For:
		s.repeat(frame, step)
	case *syntax.OnExit:
		s.block("on exit", func() { s.steps(frame.Clone(), step.Body.Steps, true) })
	case *syntax.Fail:
		s.add("fail " + diagnostic.Quoted(s.text(frame, step.Text.Parts)))
		return true
	case *syntax.Return:
		if unsure {
			s.add("return")
		}
		return true
	default:
		s.meetUnknown(step)
	}
	return false
}

func (s *shower) meetUnknown(step syntax.Step) {
	if s.unknown == nil {
		s.unknown = UnknownStep(step)
	}
}

func (s *shower) run(frame *eval.Frame, step *syntax.Run, unsure bool) (ends bool) {
	onError, note := s.onError(frame, step.OnError)
	s.command(frame, "", &step.Command, append(s.stdin(frame, step.Stdin), note...))
	if step.Then != nil {
		s.inside(func() { ends = s.steps(frame, step.Then.Steps, unsure || step.OnError != nil) })
	}
	s.lines = append(s.lines, onError...)
	return ends && step.OnError == nil
}

// onError gives the lines of the block, or a note for the command if there is nothing to show. The task goes on
// after such a block, because fail and return have a line.
func (s *shower) onError(frame *eval.Frame, block *syntax.Block) (lines, note []string) {
	if block == nil {
		return nil, nil
	}
	before := s.lines
	s.lines = nil
	s.inside(func() {
		s.block("on error", func() { s.steps(frame.Clone(), block.Steps, true) })
	})
	lines, s.lines = s.lines, before
	if len(lines) == 0 {
		return nil, []string{"continues if it fails"}
	}
	return lines, nil
}

func (s *shower) stdin(frame *eval.Frame, in *syntax.Stdin) []string {
	if in == nil {
		return nil
	}
	if in.File {
		return []string{"stdin file " + s.value(frame, in.Value)}
	}
	if name, ok := in.Value.(*syntax.Name); ok {
		return []string{"stdin " + name.Name}
	}
	return []string{"stdin " + s.value(frame, in.Value)}
}

// command shows a program, or a function with its steps.
func (s *shower) command(frame *eval.Frame, before string, c *syntax.Command, notes []string) {
	if c.Folder != nil {
		withoutFolder := &syntax.Command{Words: c.Words}
		s.block("in "+s.value(frame, c.Folder), func() { s.command(frame, before, withoutFolder, notes) })
		return
	}
	notes = append([]string{""}, notes...)
	call := s.world.Project.CallOf(c)
	if call == nil {
		s.add(before + strings.Join(s.words(frame, c.Words), " ") + strings.Join(notes, gap))
		return
	}
	if before == "" {
		before = "function "
	}
	s.add(before + s.call(frame, call) + strings.Join(notes, gap))
	isTired := s.visits > maxVisits
	if isTired && s.brief[call.Function] {
		return
	}
	s.brief[call.Function] = isTired
	inside := (&walker{world: s.world}).enter(frame, call, situation{need: InIf})
	inside.SetArgs(s.args(frame, call.Rest))
	s.inside(func() { s.steps(inside, call.Function.Decl.Body.Steps, false) })
}

func (s *shower) call(frame *eval.Frame, call *check.Call) string {
	words := []string{call.Function.Decl.Name.Name}
	for _, p := range call.Function.Params {
		word, given := call.Args[p.Name]
		if !given {
			continue
		}
		shown := strings.Join(s.words(frame, []syntax.Word{word}), ",")
		// The file can have a part of the secret.
		isWritten := slices.ContainsFunc(word.Parts, func(part syntax.Part) bool { return part.Name == nil })
		if p.Type.Secret && isWritten {
			shown = "${" + p.Name + "}"
		}
		words = append(words, p.Name+"="+shown)
	}
	if len(call.Rest) > 0 {
		words = append(append(words, "--"), s.words(frame, call.Rest)...)
	}
	return strings.Join(words, " ")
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
func (s *shower) assignment(frame *eval.Frame, name *syntax.Name, before string, e syntax.Expr) string {
	if capture, ok := e.(*syntax.Capture); ok {
		s.command(frame, before+"run ", &capture.Command, nil)
		return ""
	}
	if frame.IsSecret(name) {
		return ""
	}
	return before + s.value(frame, e)
}

func (s *shower) listAdd(frame *eval.Frame, step *syntax.Action) {
	name := step.Subject.(*syntax.Name)
	item := s.value(frame, step.Argument)
	if s.world.Project.Known(step.Argument) {
		if _, err := frame.Add(step); err == nil {
			return
		}
	}
	frame.Forget(name.Name)
	if !frame.IsSecret(name) {
		s.add("list " + name.Name + " add " + item)
	}
}

// choose shows only the steps of the side that runs, or the questions that only the run answers.
func (s *shower) choose(frame *eval.Frame, step *syntax.If, unsure bool) (ends bool) {
	before, titles := len(s.lines), 0
	otherwise := step.Else
	for i, branch := range step.Branches {
		yes, known := s.answer(frame, branch.Question)
		if !known {
			title := "if "
			if titles > 0 {
				title = "else if "
			}
			s.add(title + written(s.world.Project, branch.Question))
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
		s.block("else", func() { s.steps(frame.Clone(), otherwise.Steps, true) })
	}
	if len(s.lines) == before+titles {
		s.lines = s.lines[:before]
	}
	for _, body := range bodies(step) {
		forgetChanges(frame, body)
	}
	return false
}

// answer looks at Known first, because a question about a file reads the disk. One known part can decide an
// and or an or.
func (s *shower) answer(frame *eval.Frame, q syntax.Question) (yes, known bool) {
	switch q := q.(type) {
	case *syntax.Not:
		yes, known = s.answer(frame, q.Question)
		return !yes, known
	case *syntax.Logic:
		decisive, all := q.Op == "or", true
		for _, part := range q.Parts {
			yes, known = s.answer(frame, part)
			if known && yes == decisive {
				return yes, true
			}
			all = all && known
		}
		return !decisive, all
	}
	if !s.world.Project.Known(q) {
		return false, false
	}
	yes, err := frame.Question(q)
	return yes, err == nil
}

// known gives the value of an expression, also without the disk.
func (s *shower) known(frame *eval.Frame, e syntax.Expr) (v value.Value, known bool) {
	if !s.world.Project.Known(e) {
		return value.Value{}, false
	}
	v, err := frame.Expr(e)
	return v, err == nil
}

// repeat shows the steps once, with the name of the item, because a list can be long.
func (s *shower) repeat(frame *eval.Frame, step *syntax.For) {
	if list, known := s.known(frame, step.Items); known && len(list.Items()) == 0 {
		return
	}
	title := "for " + step.Name.Name + " in " + s.value(frame, step.Items)
	forgetChanges(frame, step.Body.Steps)
	frame.Forget(step.Name.Name)
	s.block(title, func() { s.steps(frame, step.Body.Steps, true) })
	forgetChanges(frame, step.Body.Steps)
}

// forgetChanges takes the value out of each name that steps change, because the plan does not know whether they
// run or how many times.
func forgetChanges(frame *eval.Frame, steps []syntax.Step) {
	has(steps, func(step syntax.Step) bool {
		switch step := step.(type) {
		case *syntax.Assign:
			frame.Forget(step.Name.Name)
		case *syntax.EnvSet:
			frame.Forget(step.Name.Name)
		case *syntax.Action:
			if name, ok := step.Subject.(*syntax.Name); ok && step.Form == syntax.ListAdd {
				frame.Forget(name.Name)
			}
		}
		return false
	})
}

// value shows a known value, or else the text of the file with the names that have one filled in.
func (s *shower) value(frame *eval.Frame, e syntax.Expr) string {
	if v, known := s.known(frame, e); known {
		return eval.Shown(v)
	}
	switch e := e.(type) {
	case *syntax.Text:
		return diagnostic.Quoted(s.text(frame, e.Parts))
	case *syntax.List:
		items := make([]string, len(e.Items))
		for i, item := range e.Items {
			items[i] = s.value(frame, item)
		}
		return "[" + strings.Join(items, ", ") + "]"
	}
	return written(s.world.Project, e)
}

// written gives a piece as the file has it, with *** for what it compares with a secret.
func written(project *check.Project, piece check.Piece) string {
	text, start := []rune(project.Written(piece)), piece.Place()
	hidden := besideSecrets(project, piece)
	slices.Reverse(hidden)
	for _, at := range hidden {
		from := at.Column - start.Column
		if at.Line == start.Line && from < len(text) {
			text = slices.Replace(text, from, min(from+at.Width, len(text)), []rune("***")...)
		}
	}
	return string(text)
}

// besideSecrets gives the places, in order, of the texts and numbers that a piece compares with a secret,
// because they can be the secret.
func besideSecrets(project *check.Project, piece check.Piece) []diagnostic.Place {
	var found []diagnostic.Place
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

// literal gives the place of a value that the file writes. An empty text has nothing to hide.
func literal(e syntax.Expr) []diagnostic.Place {
	switch e := e.(type) {
	case *syntax.Text:
		if len(e.Parts) == 0 {
			return nil
		}
	case *syntax.Number, *syntax.Version, *syntax.Wildcard:
	default:
		return nil
	}
	return []diagnostic.Place{e.Place()}
}

// words shows each argument of a command. A name without a known value stays as ${name}.
func (s *shower) words(frame *eval.Frame, words []syntax.Word) []string {
	var shown []string
	for _, word := range words {
		if word.Spread == nil {
			shown = append(shown, diagnostic.Clear(s.text(frame, word.Parts)))
			continue
		}
		list, known := s.known(frame, word.Spread)
		if !known {
			shown = append(shown, "${"+word.Spread.Name+"...}")
			continue
		}
		for _, item := range list.Items() {
			shown = append(shown, diagnostic.Clear(item.String()))
		}
	}
	return shown
}

func (s *shower) text(frame *eval.Frame, parts []syntax.Part) string {
	var text strings.Builder
	for _, part := range parts {
		if part.Name == nil {
			text.WriteString(part.Text)
			continue
		}
		v, known := s.known(frame, part.Name)
		if !known {
			text.WriteString("${" + part.Name.Name + "}")
			continue
		}
		text.WriteString(v.String())
	}
	return text.String()
}
