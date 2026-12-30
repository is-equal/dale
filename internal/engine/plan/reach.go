package plan

import (
	"slices"

	"github.com/is-equal/dale/internal/diagnostic"
	"github.com/is-equal/dale/internal/engine/eval"
	"github.com/is-equal/dale/internal/language/check"
	"github.com/is-equal/dale/internal/language/syntax"
	"github.com/is-equal/dale/internal/language/value"
)

// outcome is what the plan knows about the lines below a step, or below a list of them.
type outcome struct {
	ends    bool // no line below runs
	returns bool // a return can end the steps
	// fails tells whether a failure can end the steps, and failsLate whether one can come after them, in an on exit. A no and
	// a missing variable are none, because no on error handles them.
	fails, failsLate bool
}

// either is for two sides when only the run knows which one runs.
func (o outcome) either(other outcome) outcome {
	return outcome{
		ends: o.ends && other.ends, returns: o.returns || other.returns, fails: o.fails || other.fails, failsLate: o.failsLate || other.failsLate,
	}
}

// then is for a step, or for an item of a for, that comes after the others.
func (o outcome) then(next outcome) outcome {
	all := o.either(next)
	all.ends = o.ends || next.ends
	return all
}

// follower goes through the steps of one task that the call can run, in order, with the values that the plan knows. The
// search for the questions and --dry-run both use it, so --dry-run shows each question and each needs that counts. A step
// that only the run knows about is one that can run. It does not enter the folder of an in, because no value that dale reads
// from a path is known before the run.
type follower struct {
	shower
	// asks and needs get each question and each line needs, with what the plan knows about its moment.
	asks  func(frame *eval.Frame, step *syntax.Confirm, now moment)
	needs func(step *syntax.Needs, now moment)
	// lacks gets each variable that a line reads and that has no value or a wrong one.
	lacks func(one lack, now moment)
	// reached gets each step that can run. It can be nil.
	reached map[syntax.Step]bool
	// loop is the for whose items the walk follows now, or the one that it shows once. It is nil outside.
	loop *loop
	// body has the steps of the task or of the function that it follows now.
	body []syntax.Step
	// visits and brief stop functions that call others twice, as in walker. visits begins with the count of the tasks before
	// this one, which is the same in each walk, because the end of a function that stays out is not known.
	visits int
	brief  map[*check.Function]bool
	// shown is visits for what a for shows once, of all the tasks of a walk.
	shown *int
	// acted tells whether a line of the task ran that does more than keep a value that the plan knows, or ask before the
	// first task. Such a line runs before the tasks of a needs below it.
	acted bool
	// explain decides which lines that give a known value appear, and toSecrets has, for the first step of each body, the
	// names that a line gives to a secret. See explain.go.
	explain   *explaining
	toSecrets map[syntax.Step]map[string]bool
}

// loop is what the walk through each item of a for learned. The for appears only once, because a list can be long.
type loop struct {
	reached map[syntax.Step]bool
	// sure tells whether a question comes for sure for one of the items.
	sure map[*syntax.Confirm]bool
	// lacks has what a line lacks for one of the items.
	lacks map[*syntax.EnvDecl]lack
	// isShown tells whether the walk shows the for now, and does not learn.
	isShown bool
	// begin is visits before the first item.
	begin int
}

// maxItemVisits is how many steps the walk follows for the items of one for. After it, only the run knows what the other
// items do.
const maxItemVisits = 1000

func newFollower(world *eval.World, task *Task, shown *int) *follower {
	f := &follower{
		shower: shower{world: world, task: task}, body: task.Check.Decl.Body.Steps, visits: task.visitsBefore, brief: map[*check.Function]bool{},
		shown: shown, explain: newExplaining(nil), toSecrets: map[syntax.Step]map[string]bool{},
	}
	f.named = func(name string) { f.explain.named[f.spot(name)] = true }
	return f
}

func (f *follower) follow(now moment) outcome {
	return f.steps(f.task.Frame.Clone(), f.body, &now, false)
}

// steps gives no step after one that ends the others. It changes now after each line that only the run knows. unsure tells
// whether only the run knows if the steps run.
func (f *follower) steps(frame *eval.Frame, steps []syntax.Step, now *moment, unsure bool) outcome {
	var all outcome
	for _, step := range steps {
		if f.loop != nil && f.loop.isShown && !f.loop.reached[step] {
			continue // no item gets to it
		}
		f.reach(step)
		f.visits++
		one := f.step(frame, step, now, unsure)
		all = all.then(one)
		now.Sure = now.Sure && !one.returns
		now.below(one)
		if one.ends {
			break
		}
	}
	return all
}

func (f *follower) reach(step syntax.Step) {
	switch {
	case f.loop != nil && f.loop.isShown:
		return
	case f.loop != nil:
		f.loop.reached[step] = true
	}
	if f.reached != nil {
		f.reached[step] = true
	}
}

// step counts first that the folder of an in can be missing, because no on error of the command handles that.
func (f *follower) step(frame *eval.Frame, step syntax.Step, now *moment, unsure bool) outcome {
	if !entersFolder(step) {
		return f.stepHere(frame, step, now, unsure)
	}
	folder := outcome{fails: true}
	now.below(folder)
	return folder.then(f.stepHere(frame, step, now, unsure))
}

func entersFolder(step syntax.Step) bool {
	_, isIn := step.(*syntax.In)
	return isIn || slices.ContainsFunc(check.CommandsOf(step), func(c *syntax.Command) bool { return c.Folder != nil })
}

func (f *follower) stepHere(frame *eval.Frame, step syntax.Step, now *moment, unsure bool) outcome {
	project := f.world.Project
	// Every other line can show or change something, so a question below it waits for its turn.
	//exhaustive:ignore
	switch step := step.(type) {
	case *syntax.Needs:
		group := f.task.Group(step)
		if f.acted {
			group.belowSteps = true
		}
		f.needs(step, *now)
		// A failure of a needed task stops the task that asked, also in a parallel, and the task that asked fails too.
		if i := slices.IndexFunc(group.Tasks, func(needed *Task) bool { return needed.fails }); i >= 0 {
			if !f.acted || now.Sure {
				f.task.failsAfter = group.Tasks[i]
			}
			return outcome{ends: true, fails: true}
		}
		return outcome{}
	case *syntax.Confirm:
		f.acted = f.acted || !now.AtStart
		f.asks(frame, step, *now)
		return outcome{}
	case *syntax.If:
		return f.choose(frame, step, now, unsure)
	case *syntax.Assign:
		name := diagnostic.FromFile(step.Name.Name)
		// A variable of the environment changes the programs, so its line also appears with a known value.
		isVariable := project.MeaningOf(&step.Name).Role == check.EnvValue
		var notes []diagnostic.Text
		if isVariable {
			notes = f.replaces(frame, &step.Name, step.Value)
		}
		line, below := f.assignment(frame, step, diagnostic.Say("<name> = ", name), step.Value, notes, *now)
		isKnown := preview(project, frame, step) == nil && project.Known(step.Value)
		below.fails = below.fails || !isKnown && !isRun(step.Value)
		f.acted = f.acted || !isKnown
		if line != (diagnostic.Text{}) && (!isKnown || isVariable || unsure && f.explains(&step.Name)) {
			f.add(line)
		}
		forgetAfter(frame, step)
		now.AtStart, now.waits = now.AtStart && isKnown, now.waits || !callCanTell(project, step)
		return below
	case *syntax.EnvSet:
		name := diagnostic.FromFile(step.Name.Name)
		line, below := f.assignment(frame, step, diagnostic.Say("env <name> = ", name), step.Value, f.replaces(frame, &step.Name, step.Value), *now)
		if line != (diagnostic.Text{}) {
			f.add(line)
		}
		// A wrong value of a line that may not run stays as ${NAME}.
		isKnown := previewEnv(project, frame, step) == nil && project.Known(step.Value)
		below.fails = below.fails || !isKnown && !isRun(step.Value)
		forgetAfter(frame, step)
		now.AtStart, now.waits = now.AtStart && isKnown, now.waits || !callCanTell(project, step)
		return below
	case *syntax.EnvDecl:
		if !project.ReadsInIf(step) {
			break
		}
		if err := frame.Declare(step); err != nil {
			f.lacks(lackOf(frame, step, err, step.At), *now)
			now.AtStart = false
		}
		return outcome{}
	}
	here := *now
	now.AtStart, now.waits = false, true
	f.acted = true
	return f.work(frame, step, here, now, unsure)
}

// work follows a step that can show or change something. here is the moment of the step, and now the one of a line below.
func (f *follower) work(frame *eval.Frame, step syntax.Step, here moment, now *moment, unsure bool) (result outcome) {
	// The method step takes the steps that are not here.
	//exhaustive:ignore
	switch step := step.(type) {
	case *syntax.Run:
		return f.run(frame, step, here, now, unsure)
	case *syntax.Check:
		rescue, handled, note := f.onError(frame, step.OnError)
		notes := append(f.stdin(frame, step.Stdin), diagnostic.Say("up to <time>", diagnostic.FromFile(step.Timeout.Raw)))
		command := f.command(frame, diagnostic.Say("check "), &step.Command, append(notes, note...), calling{here, true})
		f.lines = append(f.lines, handled...)
		forgetAfter(frame, step)
		return afterCommand(command, outcome{}, step.OnError, rescue)
	case *syntax.Action:
		if step.Form != syntax.ListAdd {
			f.meetUnknown(step)
			return outcome{}
		}
		return outcome{fails: !f.listAdd(frame, step)}
	case *syntax.Print: // it changes nothing
		_, isKnown := f.known(frame, step.Value)
		return outcome{fails: !isKnown}
	case *syntax.In:
		f.block(diagnostic.Say("in <folder>", f.value(frame, step.Folder)), func() { result = f.steps(frame, step.Body.Steps, now, unsure) })
	case *syntax.For:
		return f.repeat(frame, step, now)
	case *syntax.OnExit:
		atExit := frame.Clone()
		forgetBefore(atExit, step, f.body)
		// Once the steps passed the line, the block runs, also after a failure below it.
		exit := moment{Sure: here.Sure, Handled: here.Handled}
		f.block(diagnostic.Say("on exit"), func() { result = f.steps(atExit, step.Body.Steps, &exit, true) })
		return outcome{failsLate: result.fails || result.failsLate}
	case *syntax.Fail:
		f.add(diagnostic.Say("fail <text>", f.text(frame, step.Text.Parts).Quoted()))
		return outcome{ends: true, fails: true}
	case *syntax.Return:
		if unsure {
			f.add(diagnostic.Say("return"))
		}
		return outcome{ends: true, returns: true}
	default:
		f.meetUnknown(step)
	}
	return result
}

func (f *follower) run(frame *eval.Frame, step *syntax.Run, here moment, now *moment, unsure bool) outcome {
	rescue, handled, note := f.onError(frame, step.OnError)
	notes := append(f.stdin(frame, step.Stdin), note...)
	hasSteps := len(handled) > 0 || step.Then != nil && len(step.Then.Steps) > 0
	goesOn := goesOnAfter(step.OnError, rescue)
	done := f.commandOf(frame, diagnostic.Text{}, &step.Command, notes, calling{here, goesOn}, hasSteps)
	var then outcome
	if step.Then != nil && !done.ends {
		inside := *now
		inside.Handled = inside.Handled || goesOn
		inside.below(done)
		inside.Handled = now.Handled
		block := ofBlock(frame, step.OnError != nil && !endsAll(step.OnError.Steps))
		follow := func() { then = f.steps(block, step.Then.Steps, &inside, unsure || step.OnError != nil) }
		f.inside(func() {
			if f.world.Project.CallOf(&step.Command) == nil {
				follow()
				return
			}
			f.block(diagnostic.Say("then"), follow) // without it, they look like steps of the function
		})
	}
	f.lines = append(f.lines, handled...)
	forgetAfter(frame, step)
	return afterCommand(done, then, step.OnError, rescue)
}

// goesOnAfter tells whether the task can go on after a failure of a command. A block that always ends in fail stops it, and
// a return stops only the function around it.
func goesOnAfter(onError *syntax.Block, rescue outcome) bool {
	return onError != nil && (!rescue.ends || rescue.returns)
}

// afterCommand joins what the blocks of a command do. command ends if it always fails, then is for the steps after a
// success, and rescue is for the on error.
func afterCommand(command, then outcome, onError *syntax.Block, rescue outcome) outcome {
	switch {
	case onError == nil:
		return command.then(then)
	case command.ends:
		return rescue
	case !command.fails:
		return then
	}
	return then.either(rescue)
}

// onError gives the lines of the block, and a note for the command if the lines below it can run after the failure.
func (f *follower) onError(frame *eval.Frame, block *syntax.Block) (result outcome, lines, note []diagnostic.Text) {
	if block == nil {
		return outcome{}, nil, nil
	}
	before := f.lines
	f.lines = nil
	f.inside(func() {
		f.block(diagnostic.Say("on error"), func() { result = f.steps(frame.Clone(), block.Steps, &moment{}, true) })
	})
	lines, f.lines = f.lines, before
	if !result.ends {
		note = []diagnostic.Text{diagnostic.Say("continues if it fails")}
	}
	return result, lines, note
}

// calling is the moment of a command, and whether the task can go on after its failure, because of an on error or because
// a check tries again.
type calling struct {
	moment
	goesOn bool
}

// commandOf is command for a step that can have steps of its own. The folder is only of the command, and steps below a line
// "in" would seem to run there too.
func (f *follower) commandOf(frame *eval.Frame, before diagnostic.Text, c *syntax.Command, notes []diagnostic.Text, by calling, hasSteps bool) outcome {
	if !hasSteps || c.Folder == nil {
		return f.command(frame, before, c, notes, by)
	}
	folder := diagnostic.Say("in <folder>", f.value(frame, c.Folder))
	return f.commandHere(frame, before, c, append([]diagnostic.Text{folder}, notes...), by)
}

// command is for a program, or for a function with its steps. Its outcome ends if the function always ends in a fail.
func (f *follower) command(frame *eval.Frame, before diagnostic.Text, c *syntax.Command, notes []diagnostic.Text, by calling) (result outcome) {
	if c.Folder != nil {
		f.block(diagnostic.Say("in <folder>", f.value(frame, c.Folder)), func() { result = f.commandHere(frame, before, c, notes, by) })
		return result
	}
	return f.commandHere(frame, before, c, notes, by)
}

// commandHere is command without the line of its in.
func (f *follower) commandHere(frame *eval.Frame, before diagnostic.Text, c *syntax.Command, notes []diagnostic.Text, by calling) (result outcome) {
	call := f.world.Project.CallOf(c)
	if call == nil {
		f.add(withNotes(before, diagnostic.Join(f.words(frame, c.Words), " "), notes))
		return outcome{fails: true}
	}
	if before == (diagnostic.Text{}) {
		before = diagnostic.Say("function ")
	}
	f.add(withNotes(before, f.call(frame, call), notes))
	isTired := f.visits > maxVisits
	if isTired && f.brief[call.Function] {
		return outcome{fails: true}
	}
	f.brief[call.Function] = isTired
	inside := (&walker{world: f.world}).enter(frame, call, situation{need: InIf})
	caller := f.body
	f.body = call.Function.Decl.Body.Steps
	f.inside(func() {
		for _, one := range inside.lacks {
			f.lacks(lackOf(inside.frame, one.decl, one.err, c.Words[0].At), by.moment)
		}
		now := moment{AtStart: by.AtStart && inside.isKnown, Sure: by.Sure, Handled: by.Handled || by.goesOn, waits: by.waits}
		start := outcome{fails: inside.canFail}
		now.below(start)
		result = start.then(f.steps(inside.frame, f.body, &now, false))
	})
	f.body = caller
	// A return ends only the function.
	return outcome{ends: result.ends && !result.returns, fails: result.fails || result.failsLate}
}

// isRun tells whether a value comes from a command, whose outcome says whether the line can fail.
func isRun(e syntax.Expr) bool {
	_, ok := e.(*syntax.Capture)
	return ok
}

// assignment gives an empty line for a name that hides all its values, because the file can have a part of the secret, and
// for a run, which has more than one line. A name that only gets a secret shows the name of the secret. A value that a
// line gives to a secret is ***, see givesSecret.
func (f *follower) assignment(frame *eval.Frame, step syntax.Step, before diagnostic.Text, e syntax.Expr, notes []diagnostic.Text, now moment) (line diagnostic.Text, below outcome) {
	frame.HideNext(step)
	if capture, ok := e.(*syntax.Capture); ok {
		rescue, handled, note := f.onError(frame, capture.OnError)
		command := f.commandOf(frame, diagnostic.Say("<name>run ", before), &capture.Command, append(notes, note...), calling{now, goesOnAfter(capture.OnError, rescue)}, len(handled) > 0)
		f.lines = append(f.lines, handled...)
		return diagnostic.Text{}, afterCommand(command, outcome{}, capture.OnError, rescue)
	}
	name := syntax.Changed(step)
	if frame.HidesAll(name) {
		return diagnostic.Text{}, outcome{}
	}
	if f.givesSecret(frame, name) {
		return withNotes(before, diagnostic.Say("***"), notes), outcome{}
	}
	return withNotes(before, f.value(frame, e), notes), outcome{}
}

// replaces gives the note of a line that takes the value from outside away from the programs.
func (f *follower) replaces(frame *eval.Frame, variable *syntax.Name, by syntax.Expr) []diagnostic.Text {
	if v, isKnown := f.known(frame, by); !frame.ReplacesOutside(variable.Name, v.Reveal(), isKnown) {
		return nil
	}
	return []diagnostic.Text{diagnostic.Say("replaces the one from outside")}
}

// listAdd tells whether the plan knows the new list.
func (f *follower) listAdd(frame *eval.Frame, step *syntax.Action) (isKnown bool) {
	name := step.Subject.(*syntax.Name)
	item := f.value(frame, step.Argument)
	if f.world.Project.Known(step.Argument) {
		if err := frame.Add(step, eval.NeverOver); err == nil {
			return true
		}
	}
	frame.Forget(name)
	if !frame.HidesAll(name) {
		f.add(diagnostic.Say("list <name> add <item>", diagnostic.FromFile(name.Name), item))
	}
	return false
}

// choose follows only the side that runs, or each side that only the run can choose.
func (f *follower) choose(frame *eval.Frame, step *syntax.If, now *moment, unsure bool) outcome {
	before, titles := len(f.lines), 0
	otherwise := step.Else
	all := outcome{ends: true}
	waits := now.waits || !callCanTell(f.world.Project, step)
	var sides [][]syntax.Step // the ones that can run
	for i, branch := range step.Branches {
		yes, known := answer(f.world.Project, frame, branch.Question)
		if !known {
			f.acted = true // only the run answers, so it reads the disk or a value of a program at this line
			title := diagnostic.Say("if ")
			if titles > 0 {
				title = diagnostic.Say("else if ")
			}
			f.add(diagnostic.Concat(title, f.written(branch.Question)))
			titles++
			sides = append(sides, branch.Body.Steps)
			f.inside(func() { all = all.either(f.steps(frame.Clone(), branch.Body.Steps, &moment{waits: waits}, true)) })
			continue
		}
		if yes {
			otherwise = &step.Branches[i].Body
			break
		}
	}
	if titles == 0 {
		if otherwise == nil {
			return outcome{}
		}
		return f.steps(frame, otherwise.Steps, now, unsure)
	}
	now.AtStart, now.waits = false, waits
	var last outcome
	if otherwise != nil {
		f.block(diagnostic.Say("else"), func() { last = f.steps(frame.Clone(), otherwise.Steps, &moment{waits: waits}, true) })
	}
	if len(f.lines) == before+titles {
		f.lines = f.lines[:before]
	}
	forgetAfter(frame, step)
	if otherwise != nil {
		giveFromEach(frame, append(sides, otherwise.Steps)...)
	}
	return all.either(last).either(outcome{ends: true, fails: true}) // the question can fail too, as one about a closed folder
}

// repeat follows the steps for each item that the plan knows, and shows them once, with the name of the item.
func (f *follower) repeat(frame *eval.Frame, step *syntax.For, now *moment) outcome {
	list, known := f.known(frame, step.Items)
	if known && len(list.Items()) == 0 {
		return outcome{}
	}
	title := diagnostic.Say("for <name> in <items>", diagnostic.FromFile(step.Name.Name), f.value(frame, step.Items))
	once := func(frame *eval.Frame) (result outcome) {
		forgetAfter(frame, step) // an earlier item can have changed them
		f.block(title, func() { result = f.steps(frame, step.Body.Steps, &moment{waits: true}, true) })
		return result
	}
	if !known {
		result := once(frame.Clone())
		forgetAfter(frame, step)
		return result.either(outcome{fails: true})
	}
	if f.loop != nil && f.loop.isShown {
		return once(frame)
	}
	shown, outer := frame.Clone(), f.loop
	if outer == nil {
		f.loop = &loop{reached: map[syntax.Step]bool{}, sure: map[*syntax.Confirm]bool{}, lacks: map[*syntax.EnvDecl]lack{}, begin: f.visits}
	}
	result := f.items(frame, step, list, *now)
	if outer == nil {
		f.showLoop(func() { once(shown) })
		f.loop = nil
	}
	frame.Forget(&step.Name)
	return result
}

// doubts tells whether the variable can have no value, or has a wrong one.
func doubts(one lack) bool { return !eval.IsGiven(one.err) || eval.IsMaybeNot(one.err) }

// items follows the steps for each item, and shows nothing.
func (f *follower) items(frame *eval.Frame, step *syntax.For, list value.Value, now moment) (all outcome) {
	asks, lacks, silent := f.asks, f.lacks, f.silent
	f.silent = true
	f.lacks = func(one lack, now moment) {
		if before, exists := f.loop.lacks[one.decl]; !exists || doubts(one) && (!doubts(before) || !eval.IsGiven(one.err)) {
			f.loop.lacks[one.decl] = one
		}
		lacks(one, now)
	}
	f.asks = func(_ *eval.Frame, step *syntax.Confirm, now moment) {
		f.loop.sure[step] = f.loop.sure[step] || now.Sure
	}
	defer func() { f.asks, f.lacks, f.silent = asks, lacks, silent }()
	for _, item := range list.Items() {
		if f.visits-f.loop.begin > maxItemVisits {
			forgetAfter(frame, step)
			rest := f.steps(frame, step.Body.Steps, &moment{waits: true}, true)
			forgetAfter(frame, step)
			return all.then(rest.either(outcome{fails: true}))
		}
		frame.Set(step.Name.Name, item)
		one := f.steps(frame, step.Body.Steps, &now, true)
		if all = all.then(one); all.ends {
			break
		}
	}
	return all
}

// showLoop gives the for to the ones that ask for the questions and the lines, with what the items taught. It counts its
// own visits, because the walk through the items decides what the plan knows below it.
func (f *follower) showLoop(show func()) {
	learned, asks, lacks, visits, brief := f.loop, f.asks, f.lacks, f.visits, f.brief
	learned.isShown = true
	f.asks = func(frame *eval.Frame, step *syntax.Confirm, _ moment) {
		asks(frame, step, moment{Sure: learned.sure[step], waits: true})
	}
	f.lacks = func(one lack, now moment) {
		if real, exists := learned.lacks[one.decl]; exists && doubts(one) {
			lacks(real, now)
		}
	}
	f.visits, f.brief = *f.shown, map[*check.Function]bool{}
	show()
	*f.shown = f.visits
	f.asks, f.lacks, f.visits, f.brief = asks, lacks, visits, brief
}
