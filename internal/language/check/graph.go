package check

import (
	"maps"
	"slices"
	"strings"

	"github.com/is-equal/dale/internal/diagnostic"
	"github.com/is-equal/dale/internal/language/syntax"
)

// edge goes to a task or a function that another one asks for.
type edge[T any] struct {
	to T
	at diagnostic.Place
}

// visit gives the nodes so that each one comes after the ones that it asks for. It calls onCycle with the nodes
// of each cycle and with the place of the line that closes it.
func visit[T comparable](nodes []T, next func(T) []edge[T], onCycle func([]T, diagnostic.Place)) []T {
	var order, open []T
	done := map[T]bool{}
	var enter func(T)
	enter = func(node T) {
		open = append(open, node)
		for _, e := range next(node) {
			if start := slices.Index(open, e.to); start >= 0 {
				onCycle(slices.Clone(open[start:]), e.at)
				continue
			}
			if !done[e.to] {
				enter(e.to)
			}
		}
		open = open[:len(open)-1]
		done[node] = true
		order = append(order, node)
	}
	for _, node := range nodes {
		if !done[node] {
			enter(node)
		}
	}
	return order
}

// cycleText says a cycle, as in "build needs test, and test needs build".
func cycleText(names []string, verb string) string {
	var says []string
	for i, name := range names {
		says = append(says, name+" "+verb+" "+names[(i+1)%len(names)])
	}
	last := len(says) - 1
	if last == 0 {
		return says[0]
	}
	return strings.Join(says[:last], ", ") + ", and " + says[last]
}

// functionOrder gives the functions so that each one comes after the ones that it calls.
func (c *checker) functionOrder() []*Function {
	c.inCycle = map[*Function]bool{}
	calls := func(f *Function) []edge[*Function] { return c.callsOf(f.Decl.Body.Steps) }
	return visit(c.project.Functions, calls, func(cycle []*Function, at diagnostic.Place) {
		var names []string
		for _, function := range cycle {
			c.inCycle[function] = true
			names = append(names, function.Decl.Name.Name)
		}
		d := diagnostic.New(diagnostic.CallsItself, at, names[0])
		if len(names) > 1 {
			d = d.WithCause(diagnostic.Outside(cycleText(names, "calls")))
		}
		c.report(d)
	})
}

// callsOf gives the functions that the steps call, in the order of the text.
func (c *checker) callsOf(steps []syntax.Step) []edge[*Function] {
	var calls []edge[*Function]
	walk(steps, func(step syntax.Step) { calls = append(calls, c.callsIn(step)...) })
	return calls
}

// callsIn is callsOf for the step itself, without its blocks.
func (c *checker) callsIn(step syntax.Step) []edge[*Function] {
	var calls []edge[*Function]
	for _, command := range CommandsOf(step) {
		first := command.Words[0]
		if function := c.project.Function(plainWord(first)); function != nil {
			calls = append(calls, edge[*Function]{function, first.At})
		}
	}
	return calls
}

// CommandsOf gives the commands of a step itself, and not the ones of its blocks.
func CommandsOf(step syntax.Step) []*syntax.Command {
	switch s := step.(type) {
	case *syntax.Run:
		return []*syntax.Command{&s.Command}
	case *syntax.Check:
		return []*syntax.Command{&s.Command}
	case *syntax.Assign:
		return captured(s.Value)
	case *syntax.EnvSet:
		return captured(s.Value)
	case *syntax.Return:
		return captured(s.Value)
	case *syntax.Print:
		return captured(s.Value)
	case *syntax.Spawn: // it refuses a function, and nobody asks here for its programs
	case *syntax.EnvDecl, *syntax.EnvPath, *syntax.In, *syntax.Wait, *syntax.If, *syntax.For, *syntax.OnExit, *syntax.Confirm, *syntax.Needs,
		*syntax.Fail, *syntax.Skip, *syntax.Action, *syntax.TemporaryFolder:
	}
	return nil
}

func captured(e syntax.Expr) []*syntax.Command {
	// The parser takes no run inside another value.
	//exhaustive:ignore
	switch e := e.(type) {
	case *syntax.Capture:
		return []*syntax.Command{&e.Command}
	case *syntax.Conditional:
		return append(captured(e.Then), captured(e.Else)...)
	}
	return nil
}

func (c *checker) checkNeeds() {
	needs := func(task *Task) []edge[*Task] {
		var edges []edge[*Task]
		for _, line := range syntax.NeedsOf(task.Decl.Body.Steps) {
			for _, call := range line.Calls {
				if target := c.project.Task(call.Task.Name); target != nil {
					edges = append(edges, edge[*Task]{target, call.Task.At})
				}
			}
		}
		return edges
	}
	order := visit(c.project.Tasks, needs, func(cycle []*Task, at diagnostic.Place) {
		var names []string
		for _, task := range cycle {
			names = append(names, task.Decl.Name.Name)
		}
		c.report(diagnostic.New(diagnostic.NeedsCycle, at, names[0], cycleText(names, "needs")))
	})
	c.reportPlansTooBig(order, needs)
}

// MaxTasks is the most tasks that the plan of a call has. The same task with another value counts again.
const MaxTasks = 1000

// reportPlansTooBig reports a task that needs more than MaxTasks tasks, with itself, because each call of it stops. Each
// line needs always runs, and only the plan knows the values, so a task with fewer can still be too big. Only the first
// such task of each path has the error: a call that reaches it stops too. order has each task after the ones it needs.
func (c *checker) reportPlansTooBig(order []*Task, needsOf func(*Task) []edge[*Task]) {
	if len(order) <= MaxTasks {
		return
	}
	for _, task := range plansTooBig(order, needsOf) {
		c.report(diagnostic.Make(diagnostic.PlanTooBig, task.Decl.Name.At, diagnostic.Count(MaxTasks)).
			WithCause(diagnostic.Say("a call runs up to <count> tasks, and <task> needs more, with itself",
				diagnostic.Count(MaxTasks), diagnostic.FromFile(task.Decl.Name.Name))))
	}
}

// plansTooBig gives the tasks that need more than MaxTasks, with themselves, and need no other such task. It counts with
// indexes and not with maps, because a hostile file can have a thousand tasks that each reach a thousand others.
func plansTooBig(order []*Task, needsOf func(*Task) []edge[*Task]) []*Task {
	index := make(map[*Task]int, len(order))
	for i, task := range order {
		index[task] = i
	}
	needs := make([][]int, len(order))
	for i, task := range order {
		for _, e := range needsOf(task) {
			needs[i] = append(needs[i], index[e.to])
		}
	}
	var found []*Task
	tooBig := make([]bool, len(order))
	countedBy := make([]int, len(order)) // 1 + the task of the last count that reached it
	for i, task := range order {
		if slices.ContainsFunc(needs[i], func(other int) bool { return tooBig[other] }) {
			tooBig[i] = true
			continue
		}
		count, open := 0, []int{i}
		countedBy[i] = i + 1
		for len(open) > 0 && count <= MaxTasks {
			next := open[len(open)-1]
			open, count = open[:len(open)-1], count+1
			for _, other := range needs[next] {
				if countedBy[other] != i+1 {
					countedBy[other] = i + 1
					open = append(open, other)
				}
			}
		}
		if count > MaxTasks {
			tooBig[i] = true
			found = append(found, task)
		}
	}
	return found
}

// connect fills what a task gets from its functions and from the top of the files.
func (c *checker) connect(functions, tasks []*body) {
	of := map[*Function]*body{}
	for _, b := range functions {
		of[b.function] = b
	}
	topLines := map[string][]lines{}
	for _, step := range c.project.Top {
		name, at := topName(step), step.Place()
		topLines[name] = append(topLines[name], lines{at.File, at.Line, at.Line})
	}
	for i, task := range c.project.Tasks {
		reads, changes := map[string]bool{}, maps.Clone(tasks[i].changesTop)
		c.addReads(reads, c.topEnv)
		c.addReads(reads, tasks[i].reads)
		task.parts = []lines{linesOf(task.Decl.Node, task.Decl.Body)}
		called := c.allCalls(task.Decl.Body.Steps)
		givers := c.givers(task, called)
		task.addMayNeed(task.inIfs, func(Variable) bool { return false })
		sure := map[*Function]syntax.Ending{}
		c.surelyCalled(task.Decl.Body.Steps, sure)
		for _, function := range called {
			c.addReads(reads, of[function].reads)
			maps.Copy(changes, of[function].changesTop)
			variables := slices.Clone(function.Env)
			for i := range variables {
				_, variables[i].Surely = sure[function]
			}
			task.addMayNeed(append(variables, function.inIfs...), func(variable Variable) bool {
				own := 0
				if variable.Default != nil {
					own = 1
				}
				return givers[variable.Name] > own
			})
			task.parts = append(task.parts, linesOf(function.Decl.Node, function.Decl.Body))
		}
		for _, variable := range c.topVariables {
			if reads[variable.Name] {
				task.Env = append(task.Env, variable)
			}
		}
		maps.Copy(changes, reads)
		task.parts = append(task.parts, topLines[""]...)
		for name := range changes {
			task.parts = append(task.parts, topLines[name]...)
		}
	}
	c.warnEnvPlace(functions, tasks)
}

// topName gives the name that a task has to use for the line to count, or nothing if the line is for all tasks.
func topName(step syntax.Step) string {
	// Every other line of the top is for all tasks.
	//exhaustive:ignore
	switch s := step.(type) {
	case *syntax.EnvDecl:
		return s.Name.Name
	case *syntax.Assign:
		return s.Name.Name
	}
	return ""
}

// addMayNeed lists the variables that an if or a function declares. isGiven tells whether another line can give the value.
func (t *Task) addMayNeed(variables []Variable, isGiven func(Variable) bool) {
	for _, variable := range variables {
		variable.IsGiven = isGiven(variable)
		before := slices.IndexFunc(t.MayNeed, variable.asksLike)
		if before < 0 {
			t.MayNeed = append(t.MayNeed, variable)
		} else if variable.Surely && !t.MayNeed[before].Surely {
			t.MayNeed[before] = variable
		}
	}
}

// surelyCalled adds the functions that each run of the steps reaches, with how the steps of each one surely end. It gives
// how the steps themselves end. A block that may not run counts for nothing, but a return in it can leave out the lines
// below. A fail there does not count, because then the call stops too.
func (c *checker) surelyCalled(steps []syntax.Step, sure map[*Function]syntax.Ending) syntax.Ending {
	for _, step := range steps {
		ends := syntax.Ends(step)
		blocks := syntax.Blocks(step)
		for _, call := range c.callsIn(step) {
			if _, known := sure[call.to]; !known {
				sure[call.to] = syntax.NoEnding
				if len(blocks) == 0 { // with an on error, a failure in the function can leave out its other lines
					sure[call.to] = c.surelyCalled(call.to.Decl.Body.Steps, sure)
				}
			}
			if sure[call.to] == syntax.EndOfTask {
				ends = syntax.EndOfTask
			}
		}
		// Any other block may not run.
		//exhaustive:ignore
		switch s := step.(type) {
		case *syntax.In:
			ends = c.surelyCalled(s.Body.Steps, sure)
		case *syntax.Run:
			if s.Then != nil && s.OnError == nil {
				ends = max(ends, c.surelyCalled(s.Then.Steps, sure))
			}
		case *syntax.OnExit: // it runs at the end, also after a return
			c.surelyCalled(s.Body.Steps, sure)
			continue
		}
		if ends != syntax.NoEnding {
			return ends
		}
		if canReturn(blocks) {
			return syntax.EndOfFunction
		}
	}
	return syntax.NoEnding
}

func canReturn(blocks []*syntax.Block) bool {
	returns := false
	for _, block := range blocks {
		walk(block.Steps, func(step syntax.Step) { returns = returns || syntax.Ends(step) == syntax.EndOfFunction })
	}
	return returns
}

// asksLike tells whether two variables ask the same of the environment.
func (v Variable) asksLike(other Variable) bool {
	return v.Name == other.Name && (v.Default == nil) == (other.Default == nil) && v.Type.Kind == other.Type.Kind &&
		v.Type.Secret == other.Type.Secret && slices.Equal(v.Type.Options, other.Type.Options)
}

// givers counts, for each variable, the lines that can give a function its value: env NAME = …, the header of the task, and
// a declaration with a default.
func (c *checker) givers(task *Task, functions []*Function) map[string]int {
	count := map[string]int{}
	find := func(step syntax.Step) {
		// No other line gives a variable a value.
		//exhaustive:ignore
		switch line := step.(type) {
		case *syntax.EnvSet:
			count[line.Name.Name]++
		case *syntax.EnvDecl:
			if line.Default != nil {
				count[line.Name.Name]++
			}
		}
	}
	walk(task.Decl.Body.Steps, find)
	for _, decl := range task.Decl.Env {
		count[decl.Name.Name]++
	}
	for _, function := range functions {
		walk(function.Decl.Body.Steps, find)
		for _, variable := range function.Env {
			if variable.Default != nil {
				count[variable.Name]++
			}
		}
	}
	return count
}

// allCalls gives the functions that the steps call, also through another function.
func (c *checker) allCalls(steps []syntax.Step) []*Function {
	var all []*Function
	var add func([]syntax.Step)
	add = func(steps []syntax.Step) {
		for _, call := range c.callsOf(steps) {
			if !slices.Contains(all, call.to) {
				all = append(all, call.to)
				add(call.to.Decl.Body.Steps)
			}
		}
	}
	add(steps)
	return all
}

// addReads adds the names of the top, and the ones that their values read.
func (c *checker) addReads(all, names map[string]bool) {
	for name := range names {
		if !all[name] {
			all[name] = true
			c.addReads(all, c.topReads[name])
		}
	}
}

// variablesIn gives the variables of the top that names of the top read, in the order of the text.
func (c *checker) variablesIn(names map[string]bool) []Variable {
	if len(names) == 0 {
		return nil
	}
	all := map[string]bool{}
	c.addReads(all, names)
	var variables []Variable
	for _, variable := range c.topVariables {
		if all[variable.Name] {
			variables = append(variables, variable)
		}
	}
	return variables
}

func (c *checker) warnEnvPlace(functions, tasks []*body) {
	if len(tasks) < 2 {
		return
	}
	forAll := map[string]bool{}
	c.addReads(forAll, c.topEnv)
	for _, reads := range c.topReads {
		c.addReads(forAll, reads)
	}
	for _, variable := range c.topVariables {
		for _, read := range variable.Reads {
			forAll[read.Name] = true
		}
	}
	for _, b := range functions {
		maps.Copy(forAll, b.reads)
		maps.Copy(forAll, b.changesTop)
	}
	users := map[string][]string{}
	for i, b := range tasks {
		uses := maps.Clone(b.reads)
		maps.Copy(uses, b.changesTop)
		for name := range uses {
			users[name] = append(users[name], c.project.Tasks[i].Decl.Name.Name)
		}
	}
	for _, variable := range c.topVariables {
		name := variable.Name
		// A default also goes to the programs of the other tasks, which can read it, so the line cannot move.
		if variable.Default == nil && !forAll[name] && len(users[name]) == 1 {
			c.report(diagnostic.New(diagnostic.WarnEnvPlace, variable.Place, users[name][0], name))
		}
	}
}
