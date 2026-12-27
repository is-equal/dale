package check

import (
	"github.com/is-equal/dale/internal/diagnostic"
	"github.com/is-equal/dale/internal/language/syntax"
)

// steps checks the steps of a block. ends tells whether every path of the block ends in fail, skip, return or
// wait, so that nothing after it runs.
func (b *body) steps(steps []syntax.Step, st state) (after state, ends bool) {
	for i, step := range steps {
		last := i == len(steps)-1
		var stops bool
		st, stops = b.step(step, st, last)
		nothingFollows := syntax.Ends(step) != syntax.NoEnding
		ends = ends || stops || nothingFollows
		if nothingFollows && !last {
			b.report(diagnostic.New(diagnostic.NeverRuns, steps[i+1].Place(), b.whyNothingFollows(step)))
			break
		}
	}
	return st, ends
}

func (b *body) whyNothingFollows(step syntax.Step) string {
	// The steps below any other step can run, see syntax.Ends.
	//exhaustive:ignore
	switch step.(type) {
	case *syntax.Fail:
		return "fail always stops the task"
	case *syntax.Skip:
		return "skip always goes to the next item"
	case *syntax.Return:
		if b.function == nil {
			return "return always ends the task"
		}
		return "return always ends the function"
	case *syntax.Wait:
		return "wait stays until the task ends"
	}
	return ""
}

// step tells in ends whether every path of its blocks ends.
func (b *body) step(step syntax.Step, st state, last bool) (after state, ends bool) {
	reads := b.outputReads
	switch s := step.(type) {
	case *syntax.Assign:
		b.assign(s, st)
		b.noteSecretOutput(reads, b.project.IsSecret(&s.Name))
		b.warnLateSecret(onlyName(s.Value), st, b.project.IsSecret(&s.Name))
	case *syntax.EnvSet:
		b.envSet(s, st)
		b.noteSecretOutput(reads, b.project.IsSecret(&s.Name))
		b.warnLateSecret(onlyName(s.Value), st, b.project.IsSecret(&s.Name))
	case *syntax.EnvPath:
		b.envPath(s, st)
	case *syntax.Run:
		return b.run(s, st)
	case *syntax.In:
		b.path(s.Folder, st, "in")
		return b.block(&s.Body, st, surroundings{goesOn: !last, inFolder: true, output: b.here.output})
	case *syntax.Check:
		return b.check(s, st), false
	case *syntax.Spawn:
		b.spawn(s, st)
	case *syntax.Wait:
		b.wait(s)
	case *syntax.If:
		return b.ifStep(s, st, last)
	case *syntax.For:
		return b.forStep(s, st), false
	case *syntax.OnExit:
		b.onExit(s, st, last)
	case *syntax.Print:
		b.value(s.Value, st, unknownType)
	case *syntax.Confirm:
		b.confirm(s, st)
	case *syntax.Fail:
		b.value(s.Text, st, textType)
	case *syntax.Skip:
		if !b.here.loop {
			b.report(diagnostic.New(diagnostic.SkipOutside, s.At))
		}
	case *syntax.Return:
		b.returnStep(s, st)
	case *syntax.TemporaryFolder:
		b.report(diagnostic.New(diagnostic.ResultUnused, s.At, string(syntax.FormTemporaryFolder)))
	case *syntax.Action:
		b.value(s, st, unknownType)
		if s.Form == syntax.ListAdd {
			b.noteSecretOutput(reads, b.project.IsSecret(s.Subject))
			b.warnLateSecret(onlyName(s.Argument), st, b.project.IsSecret(s.Subject))
		}
		if !syntax.Changes(s.Form) {
			b.report(diagnostic.New(diagnostic.ResultUnused, s.At, string(s.Form)))
		}
	case *syntax.EnvDecl: // only the plan refuses it, because the other tasks can run
		b.inBlock[s.Name.Name] = s
	case *syntax.Needs: // checkTask looks at all of them first, because the plan reads them before any line runs
	}
	return st, false
}

func (b *body) block(block *syntax.Block, st state, around surroundings) (after state, ends bool) {
	before := b.here
	defer func() { b.here = before }()
	if before.noConfirm != "" {
		around.noConfirm = before.noConfirm
	}
	if before.noExit != "" {
		around.noExit = before.noExit
	}
	around.goesOn = around.goesOn || before.goesOn
	around.inFolder = around.inFolder || before.inFolder
	around.nested = true
	around.loop = around.loop || before.loop
	around.exitCode = around.exitCode || before.exitCode
	b.here = around
	return b.steps(block.Steps, st)
}

func (b *body) ifStep(s *syntax.If, st state, last bool) (after state, ends bool) {
	around := surroundings{output: b.here.output, goesOn: !last}
	known := true
	var paths []path
	rest := st
	for i := range s.Branches {
		branch := &s.Branches[i]
		yes, no := b.ask(branch.Question, rest)
		b.warnCondition(branch.Question, branch.At)
		known = known && b.project.known[branch.Question]
		changed, stops := b.block(&branch.Body, yes, around)
		paths = append(paths, path{changed, stops, "if " + b.questionText(branch.Question)})
		rest = no
	}
	otherwise := path{state: rest, when: "in the other cases"}
	if s.Else != nil {
		otherwise.when = "in the else"
		otherwise.state, otherwise.ends = b.block(s.Else, rest, around)
	}
	return st.merge(known, append(paths, otherwise)...)
}

// nameOfFor is why the name of a for cannot change.
const nameOfFor = "it is the name of a for"

func (b *body) forStep(s *syntax.For, st state) state {
	item := b.items(s.Items, st)
	known := b.known(s.Items)
	first, nils := assigned(s.Body.Steps)
	forget(st, first, nils)
	inside := st.copy()
	if b.isFree(st, s.Name, "value") {
		b.create(inside, &named{name: s.Name.Name, role: LocalValue, typ: item, at: s.Name.At, fixed: nameOfFor}, holding{known: known})
		item = inside.value(s.Name.Name).typ
	}
	b.mean(&s.Name, LocalValue, item, known)
	after, ends := b.block(&s.Body, inside, surroundings{noExit: "for", loop: true, output: b.here.output})
	if ends {
		return st
	}
	merged, _ := st.merge(false, path{state: st}, path{state: after.only(st)})
	return merged
}

// forget prepares the state for a block that runs many times or later: a name that the steps change has no
// known value, and can be nil.
func forget(st state, first map[string]diagnostic.Place, nils map[string]string) {
	for name := range first {
		h, exists := st.get(name)
		if !exists {
			continue
		}
		h.known, h.constant = false, ""
		if h.nilBecause == "" {
			h.nilBecause = nils[name]
		}
		st.set(name, h)
	}
}

// items gives the type of the items of a for.
func (b *body) items(e syntax.Expr, st state) Type {
	if numbers, ok := e.(*syntax.Range); ok {
		b.number(numbers.From, st, "to takes two numbers")
		b.number(numbers.To, st, "to takes two numbers")
		return b.record(e, numberType, b.known(numbers.From) && b.known(numbers.To))
	}
	typ := b.value(e, st, unknownType)
	if action, ok := e.(*syntax.Action); ok && typ.CanBeNil && action.Default != nil {
		b.report(diagnostic.New(diagnostic.NilValue, action.Default.Place(), "the list").Because("with default [], the for does not run"))
	}
	if typ.unknown() {
		return typ
	}
	if !typ.List {
		b.reportWrong(e, typ, "for needs a list")
		return unknownType
	}
	typ.CanBeNil = false
	if typ.Kind == syntax.UnknownType {
		return textType.hiddenLike(typ)
	}
	return itemOf(typ)
}

func (b *body) onExit(s *syntax.OnExit, st state, last bool) {
	if b.here.noExit != "" {
		b.reportExitPlace(s.At)
	} else if last && !b.here.goesOn {
		b.report(diagnostic.New(diagnostic.OnExitLast, s.At))
	}
	// The block runs at the end, when a line below can have changed the values.
	inside := st.copy()
	forget(inside, b.first, b.nils)
	b.block(&s.Body, inside, surroundings{noConfirm: "on exit", noExit: "on exit", exitCode: true})
}

func (b *body) reportExitPlace(at diagnostic.Place) {
	d := diagnostic.New(diagnostic.OnExitPlace, at, b.here.noExit)
	if b.here.noExit == "for" {
		d = d.Because("it runs only at the end, when each value has what the last item gave it.\n" +
			"Put it before the for, with a for of its own inside")
	}
	b.report(d)
}

// inBody reports a step that goes only in the body of a task.
func (b *body) inBody(word string, at diagnostic.Place) bool {
	if !b.here.nested && b.function == nil {
		return true
	}
	b.report(diagnostic.New(diagnostic.SpawnPlace, at, word))
	return false
}

func (b *body) spawn(s *syntax.Spawn, st state) {
	b.inBody("spawn", s.At)
	b.spawned = true
	for _, program := range s.Programs {
		if program.Name != nil {
			b.value(program.Name, st, textType)
		}
		if call := b.command(&program.Command, st); call != nil {
			name := call.Function.Decl.Name.Name
			b.report(diagnostic.New(diagnostic.FunctionNotProgram, program.Words[0].At, name, "spawn", "each run of spawn starts a program that stays open"))
		}
	}
}

func (b *body) wait(s *syntax.Wait) {
	if b.inBody("wait", s.At) && !b.spawned {
		b.report(diagnostic.New(diagnostic.WaitNoSpawn, s.At))
	}
}

func (b *body) confirm(s *syntax.Confirm, st state) {
	if b.here.noConfirm != "" {
		b.reportConfirmPlace(s.At)
	}
	b.value(s.Text, st, textType)
	for _, part := range s.Text.Parts {
		if part.Name == nil {
			continue
		}
		if h, ok := st.get(part.Name.Name); ok && h.value.typ.Secret {
			b.report(diagnostic.New(diagnostic.WrongType, part.Name.At, part.Name.Name, "secret", "confirm shows its text to a person, and nobody can see a secret"))
		}
	}
}

func (b *body) reportConfirmPlace(at diagnostic.Place) {
	d := diagnostic.New(diagnostic.ConfirmPlace, at, b.here.noConfirm)
	if b.function != nil {
		d = d.Because("a question goes in the steps of a task").
			WithNext(diagnostic.FromFile("put confirm in the task, before run " + b.function.Decl.Name.Name))
	}
	b.report(d)
}

func (b *body) returnStep(s *syntax.Return, st state) {
	if b.function == nil {
		if s.Value != nil {
			b.report(diagnostic.New(diagnostic.ReturnInTask, b.wordIn(s.At, "return")))
		}
		return
	}
	if s.Value == nil {
		b.returns = append(b.returns, returned{at: s.At})
		return
	}
	typ := b.value(s.Value, st, unknownType)
	b.returns = append(b.returns, returned{s.Value.Place(), s.Value, &typ})
}
