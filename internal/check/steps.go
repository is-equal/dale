package check

import (
	"github.com/is-equal/dale/internal/diag"
	"github.com/is-equal/dale/internal/lang"
	"github.com/is-equal/dale/internal/syntax"
)

// steps checks the steps of a block. ends tells whether every path of the block ends in fail, skip, return or
// wait, so that nothing after it runs.
func (b *body) steps(steps []syntax.Step, st state) (after state, ends bool) {
	for i, step := range steps {
		last := i == len(steps)-1
		var stops bool
		st, stops = b.step(step, st, last)
		ends = ends || stops
		if cause := whyNothingFollows(step); cause != "" && !last {
			b.report(diag.New(diag.NeverRuns, steps[i+1].Place(), cause))
			break
		}
	}
	return st, ends
}

func whyNothingFollows(step syntax.Step) string {
	switch step.(type) {
	case *syntax.Fail:
		return "fail always stops the task"
	case *syntax.Skip:
		return "skip always goes to the next item"
	case *syntax.Return:
		return "return always ends the function"
	case *syntax.Wait:
		return "wait stays until the task ends"
	}
	return ""
}

func (b *body) step(step syntax.Step, st state, last bool) (after state, ends bool) {
	b.acted = b.acted || isAct(step)
	switch s := step.(type) {
	case *syntax.Assign:
		b.assign(s, st)
	case *syntax.EnvSet:
		b.envSet(s, st)
	case *syntax.EnvPath:
		b.envPath(s, st)
	case *syntax.Run:
		return b.run(s, st)
	case *syntax.In:
		b.path(s.Folder, st, "in")
		return b.block(&s.Body, st, surroundings{block: "in", noConfirm: "in"})
	case *syntax.Check:
		return b.check(s, st), false
	case *syntax.Spawn:
		b.spawn(s, st)
	case *syntax.Wait:
		b.wait(s)
		return st, true
	case *syntax.If:
		return b.ifStep(s, st)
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
		return st, true
	case *syntax.Skip:
		if !b.here.loop {
			b.report(diag.New(diag.SkipOutside, s.At))
		}
		return st, true
	case *syntax.Return:
		b.returnStep(s, st)
		return st, true
	case *syntax.TemporaryFolder:
		b.report(diag.New(diag.ResultUnused, s.At, string(lang.TemporaryFolder)))
	case *syntax.Action:
		b.action(s, st, unknownType)
		if !lang.Changes(s.Form) {
			b.report(diag.New(diag.ResultUnused, s.At, string(s.Form)))
		}
	}
	return st, false
}

// isAct tells whether no confirm can come after the step. An if counts through the steps inside it.
func isAct(step syntax.Step) bool {
	switch s := step.(type) {
	case *syntax.Confirm, *syntax.If:
		return false
	case *syntax.Assign:
		_, creates := s.Value.(*syntax.TemporaryFolder)
		return creates
	}
	return true
}

func (b *body) block(block *syntax.Block, st state, around surroundings) (after state, ends bool) {
	before := b.here
	defer func() { b.here = before }()
	if before.noConfirm != "" {
		around.noConfirm = before.noConfirm
	}
	around.loop = around.loop || before.loop
	around.exitCode = around.exitCode || before.exitCode
	b.here = around
	return b.steps(block.Steps, st)
}

func (b *body) ifStep(s *syntax.If, st state) (after state, ends bool) {
	known := true
	var paths []path
	rest := st
	for i := range s.Branches {
		branch := &s.Branches[i]
		yes, no := b.ask(branch.Question, rest)
		b.warnCondition(branch.Question, branch.At)
		known = known && b.project.known[branch.Question]
		changed, stops := b.block(&branch.Body, yes, surroundings{block: "if", output: b.here.output})
		paths = append(paths, path{changed, stops, "if " + b.questionText(branch.Question)})
		rest = no
	}
	otherwise := path{state: rest, when: "in the other cases"}
	if s.Else != nil {
		otherwise.when = "in the else"
		otherwise.state, otherwise.ends = b.block(s.Else, rest, surroundings{block: "if", output: b.here.output})
	}
	return merge(known, append(paths, otherwise)...)
}

func (b *body) forStep(s *syntax.For, st state) state {
	item := b.items(s.Items, st)
	known := b.known(s.Items)
	b.forget(st, s.Body.Steps)
	inside := st.copy()
	if b.isFree(st, s.Name, "value") {
		b.create(inside, &value{name: s.Name.Name, role: LocalValue, typ: item, at: s.Name.At, fixed: "it is the name of a for"}, holding{known: known})
		item = inside[s.Name.Name].value.typ
	}
	b.mean(&s.Name, LocalValue, item, known)
	after, ends := b.block(&s.Body, inside, surroundings{block: "for", noConfirm: "for", loop: true, output: b.here.output})
	if ends {
		return st
	}
	merged, _ := merge(false, path{state: st}, path{state: after.only(st)})
	return merged
}

// forget prepares the state for a block that runs many times or later: a name that the steps change has no
// known value, and can be nil.
func (b *body) forget(st state, steps []syntax.Step) {
	first, nils := assigned(steps)
	for name := range first {
		h, exists := st[name]
		if !exists {
			continue
		}
		h.known, h.constant = false, ""
		if h.nilBecause == "" {
			h.nilBecause = nils[name]
		}
		st[name] = h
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
	if action, ok := e.(*syntax.Action); ok && typ.CanBeNil && action.Else != nil {
		b.report(diag.New(diag.NilValue, action.Else.Place(), "the list").Because("with else [], the for does not run"))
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
	if b.inBody("on exit", s.At) && last {
		b.report(diag.New(diag.OnExitLast, s.At))
	}
	// The block runs at the end, when a line below can have changed the values.
	inside := st.copy()
	for name, h := range inside {
		if _, changes := b.first[name]; !changes {
			continue
		}
		h.known, h.constant = false, ""
		if h.nilBecause == "" {
			h.nilBecause = b.nils[name]
		}
		inside[name] = h
	}
	b.block(&s.Body, inside, surroundings{block: "on exit", noConfirm: "on exit", exitCode: true})
}

// inBody reports a step that goes only in the body of a task, or for on exit also of a function.
func (b *body) inBody(word string, at diag.Place) bool {
	if b.here.block == "" && (b.function == nil || word == "on exit") {
		return true
	}
	b.report(diag.New(diag.SpawnPlace, at, word))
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
			b.report(diag.New(diag.FunctionNotProgram, program.Words[0].At, name, "spawn", "each run of spawn starts a program that stays open"))
		}
	}
}

func (b *body) wait(s *syntax.Wait) {
	if b.inBody("wait", s.At) && !b.spawned {
		b.report(diag.New(diag.WaitNoSpawn, s.At))
	}
}

func (b *body) confirm(s *syntax.Confirm, st state) {
	if b.here.noConfirm != "" {
		b.report(diag.New(diag.ConfirmPlace, s.At, b.here.noConfirm))
	}
	if b.here.noConfirm == "" && b.acted {
		b.report(diag.New(diag.ConfirmLate, s.At))
	}
	b.value(s.Text, st, textType)
	for _, part := range s.Text.Parts {
		if part.Name == nil {
			continue
		}
		if h, ok := st[part.Name.Name]; ok && h.value.typ.Secret && !h.value.guessed {
			b.report(diag.New(diag.WrongType, part.Name.At, part.Name.Name, "secret", "confirm shows its text to a person, and nobody can see a secret"))
		}
	}
}

func (b *body) returnStep(s *syntax.Return, st state) {
	if b.function == nil {
		b.report(diag.New(diag.ReturnInTask, b.wordIn(s.At, "return")))
		return
	}
	if s.Value == nil {
		b.returns = append(b.returns, returned{at: s.At})
		return
	}
	typ := b.value(s.Value, st, unknownType)
	b.returns = append(b.returns, returned{s.Value.Place(), &typ})
}
