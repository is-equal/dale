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
		lines[i] = diagnostic.Say("  <task><state>", p.title(task), state(task))
	}
	return diagnostic.Join(lines, "\n")
}

func (p *Plan) title(task *Task) diagnostic.Text {
	room := diagnostic.Spaces(digits(len(p.Tasks)) - digits(task.Number))
	return diagnostic.Say("<room><number>  <label>", room, diagnostic.Count(task.Number), task.Label())
}

// state is for a task that surely does not end well: its steps do not run, or a task that it needs fails.
func state(task *Task) diagnostic.Text {
	switch {
	case task.unreached:
		return diagnostic.Say("   skipped")
	case task.failsAfter != nil:
		return diagnostic.Say("   fails because <task> fails", task.failsAfter.Label())
	}
	return diagnostic.Text{}
}

func digits(n int) int { return len(strconv.Itoa(n)) }

// TextWithSteps is the plan that --dry-run shows: also the steps of each task, the questions and the tasks
// that can run at the same time. Its error is a step that it cannot show.
func (p *Plan) TextWithSteps() (diagnostic.Text, error) {
	var lines []diagnostic.Text
	var unknown error
	shown := 0 // see follower
	// The steps come first, because they tell which needs come after a step. The order of the tasks stays, for shown.
	steps := map[*Task]*follower{}
	for _, task := range p.Tasks {
		steps[task] = p.stepsOf(task, &shown)
	}
	for _, block := range p.blocks() {
		indent := 2
		if block.isTogether() {
			lines = append(lines, diagnostic.Say("  At the same time"))
			indent = 4
		}
		for i, task := range block.tasks {
			line := []diagnostic.Text{diagnostic.Spaces(indent), p.title(task)}
			if after := block.after[i]; len(after) > 0 {
				line = append(line, diagnostic.Say(", after <numbers>", listed(after)))
			}
			line = append(line, state(task))
			s := steps[task]
			if unknown == nil {
				unknown = s.unknown
			}
			if len(s.atStart) > 0 {
				line = append(line, diagnostic.Say("   <asks>", diagnostic.Join(s.atStart, ", ")))
			}
			lines = append(lines, diagnostic.Concat(line...))
			for _, step := range s.lines {
				lines = append(lines, diagnostic.Concat(diagnostic.Spaces(indent+digits(len(p.Tasks))+4), step))
			}
		}
	}
	return diagnostic.Join(lines, "\n"), unknown
}

// stepsOf follows the task a second time if a line in a block that may not run explains a later name, see explain.go.
func (p *Plan) stepsOf(task *Task, shown *int) *follower {
	before := *shown
	f := p.showSteps(task, shown, nil)
	if show := f.explain.needed(); show != nil {
		*shown = before
		f = p.showSteps(task, shown, show)
	}
	return f
}

func (p *Plan) showSteps(task *Task, shown *int, explain map[spot]bool) *follower {
	f := newFollower(p.World, task, shown)
	f.explain.show = explain
	if task.unreached {
		return f
	}
	f.asks = f.showQuestion
	f.needs = func(step *syntax.Needs, _ moment) { f.showNeeds(step) }
	f.lacks = func(one lack, _ moment) {
		// The plan names the secrets that the call surely needs together, below the tasks.
		name := one.decl.Name.Name
		switch {
		case slices.Contains(p.MissingSecrets, name):
		case eval.IsMaybeNot(one.err):
			f.add(diagnostic.Say("may need the environment variable <name>, because only some ways to this line give it a right value", diagnostic.FromFile(name)))
		case !eval.IsGiven(one.err):
			f.add(diagnostic.Say("needs the environment variable <name>, which is missing or has a wrong value", diagnostic.FromFile(name)))
		}
	}
	f.follow(task.start)
	return f
}

// shower writes the steps that will run. It leaves out what only shows a text or keeps a value that the plan
// knows, because that value is already in the lines that use it.
type shower struct {
	world   *eval.World
	task    *Task
	lines   []diagnostic.Text // of the task
	atStart []diagnostic.Text // the questions of the task before the first one runs
	depth   int
	unknown error // the first step that it cannot show
	// silent is for a walk whose lines nobody reads. Then it makes no text of a value, because each call pays for it.
	silent bool
	// named gets each name that a line shows without its value. It can be nil.
	named func(name string)
}

func (s *shower) name(name string) {
	if s.named != nil {
		s.named(name)
	}
}

func (s *shower) add(line diagnostic.Text) {
	if s.silent {
		return
	}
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
	if !s.silent && len(s.lines) == before+1 {
		s.lines = s.lines[:before]
	}
}

// showNeeds has a line only where the task waits below its start, to show where: below a line that does something, also one
// that the plan leaves out, such as a print. The tasks have their own place in the plan.
func (s *shower) showNeeds(step *syntax.Needs) {
	group := s.task.Group(step)
	if !group.belowSteps {
		return
	}
	var labels []diagnostic.Text
	for _, task := range group.Tasks {
		labels = append(labels, task.Label())
	}
	s.add(diagnostic.Say("needs <tasks>", diagnostic.Join(labels, ", ")))
}

// showQuestion shows a question of the start beside the task, and another one at its line.
func (s *shower) showQuestion(frame *eval.Frame, step *syntax.Confirm, now moment) {
	verb := diagnostic.Say("may ask")
	if now.Sure {
		verb = diagnostic.Say("asks")
	}
	line := diagnostic.Say("<verb> <text>", verb, s.text(frame, step.Text.Parts).Quoted())
	if now.AtStart {
		s.atStart = append(s.atStart, line)
		return
	}
	s.add(line)
}

func (s *shower) meetUnknown(step syntax.Step) {
	if s.unknown == nil {
		s.unknown = UnknownStep(step)
	}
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
		// The file can have a part of the secret, and a known name that is no secret can have all of it.
		showsValue := slices.ContainsFunc(word.Parts, func(part syntax.Part) bool {
			if part.Name == nil {
				return true
			}
			_, isKnown := s.known(frame, part.Name)
			return isKnown && !frame.IsSecret(part.Name)
		})
		if p.Type.Secret && showsValue {
			shown = value.Mark(p.Name)
		}
		words = append(words, diagnostic.Say("<name>=<value>", diagnostic.FromFile(p.Name), shown))
	}
	if len(call.Rest) > 0 {
		words = append(append(words, diagnostic.Say("--")), s.words(frame, call.Rest)...)
	}
	return diagnostic.Join(words, " ")
}

// known gives the value of an expression, also without the disk.
func (s *shower) known(frame *eval.Frame, e syntax.Expr) (v value.Value, known bool) {
	if !s.world.Project.Known(e) {
		return value.Value{}, false
	}
	v, err := frame.Expr(e, eval.NeverOver)
	return v, err == nil
}

// value shows a known value, or else the text of the file with the names that have one filled in.
func (s *shower) value(frame *eval.Frame, e syntax.Expr) diagnostic.Text {
	if s.silent {
		return diagnostic.Text{}
	}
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
	s.names(e)
	return written(s.world.Project, e)
}

func (s *shower) written(piece check.Piece) diagnostic.Text {
	if s.silent {
		return diagnostic.Text{}
	}
	s.names(piece)
	return written(s.world.Project, piece)
}

// written gives a piece as the file has it, with *** for what it compares with a secret.
func written(project *check.Project, piece check.Piece) diagnostic.Text {
	if syntax.GoesOn(piece) {
		return onOneLine(project, piece)
	}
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

// onOneLine is written for a question, or a value with one, that takes several lines.
func onOneLine(project *check.Project, piece check.Piece) diagnostic.Text {
	group := func(question syntax.Question) diagnostic.Text {
		if _, isLogic := question.(*syntax.Logic); isLogic {
			return diagnostic.Say("(<question>)", written(project, question))
		}
		return written(project, question)
	}
	// written gives every other piece.
	//exhaustive:ignore
	switch piece := piece.(type) {
	case *syntax.Logic:
		parts := make([]diagnostic.Text, len(piece.Parts))
		for i, part := range piece.Parts {
			parts[i] = group(part)
		}
		if piece.Op == "or" {
			return diagnostic.Join(parts, " or ")
		}
		return diagnostic.Join(parts, " and ")
	case *syntax.Not:
		return diagnostic.Say("not (<question>)", written(project, piece.Question))
	case *syntax.Comparison:
		right := written(project, piece.Right)
		if project.IsSecret(piece.Left) && len(literal(piece.Right)) > 0 {
			right = diagnostic.Say("***")
		}
		return diagnostic.Say("<left> <sign> <right>", written(project, piece.Left), diagnostic.FromFile(piece.Op), right)
	case *syntax.List:
		items := make([]diagnostic.Text, len(piece.Items))
		for i, item := range piece.Items {
			items[i] = written(project, item)
		}
		return eval.ShownList(items)
	case *syntax.Conditional:
		return diagnostic.Say("<value> if <question> else <other>", written(project, piece.Then), written(project, piece.Question), written(project, piece.Else))
	}
	return diagnostic.FromFile(project.Written(piece))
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
	if s.silent {
		return nil
	}
	var shown []diagnostic.Text
	for _, word := range words {
		if word.Spread == nil {
			shown = append(shown, s.text(frame, word.Parts).Clear())
			continue
		}
		list, known := s.known(frame, word.Spread)
		if !known {
			s.name(word.Spread.Name)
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
	if s.silent {
		return diagnostic.Text{}
	}
	texts := make([]diagnostic.Text, len(parts))
	for i, part := range parts {
		if part.Name == nil {
			texts[i] = diagnostic.FromFile(part.Text)
			continue
		}
		v, known := s.known(frame, part.Name)
		if !known {
			s.name(part.Name.Name)
			texts[i] = value.Mark(part.Name.Name)
			continue
		}
		texts[i] = v.Text()
	}
	return diagnostic.Concat(texts...)
}
