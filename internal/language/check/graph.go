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
			d = d.Because(cycleText(names, "calls"))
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

// sureCalls is callsOf without the calls that may not run: the ones in an if, in a for or in an on error, and the ones
// below a step that can end with return.
func (c *checker) sureCalls(steps []syntax.Step) []edge[*Function] {
	var calls []edge[*Function]
	for _, step := range steps {
		calls = append(calls, c.callsIn(step)...)
		// The blocks of the other steps may not run.
		//exhaustive:ignore
		switch s := step.(type) {
		case *syntax.In:
			calls = append(calls, c.sureCalls(s.Body.Steps)...)
		case *syntax.OnExit:
			calls = append(calls, c.sureCalls(s.Body.Steps)...)
		case *syntax.Run:
			if s.Then != nil && s.OnError == nil {
				calls = append(calls, c.sureCalls(s.Then.Steps)...)
			}
		}
		returns := false
		walk([]syntax.Step{step}, func(inside syntax.Step) { returns = returns || syntax.Ends(inside) == syntax.EndOfFunction })
		if returns {
			break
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
	visit(c.project.Tasks, needs, func(cycle []*Task, at diagnostic.Place) {
		var names []string
		for _, task := range cycle {
			names = append(names, task.Decl.Name.Name)
		}
		c.report(diagnostic.New(diagnostic.NeedsCycle, at, names[0], cycleText(names, "needs")))
	})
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
		task.parts = []lines{{task.Decl.At.File, task.Decl.At.Line, task.Decl.Body.End.Line}}
		for _, function := range c.allCalls(task.Decl.Body.Steps) {
			c.addReads(reads, of[function].reads)
			maps.Copy(changes, of[function].changesTop)
			c.addFunctionEnv(task, function)
			task.parts = append(task.parts, lines{function.Decl.At.File, function.Decl.At.Line, function.Decl.Body.End.Line})
		}
		for _, variable := range c.topVariables {
			if reads[variable.Name] {
				task.addEnv(variable)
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

func (t *Task) addEnv(variable Variable) {
	if !slices.ContainsFunc(t.Env, variable.asksLike) {
		t.Env = append(t.Env, variable)
	}
}

// asksLike tells whether two variables ask the same of the environment.
func (v Variable) asksLike(other Variable) bool {
	return v.Name == other.Name && (v.Default == nil) == (other.Default == nil) && v.Type.Kind == other.Type.Kind &&
		v.Type.Secret == other.Type.Secret && slices.Equal(v.Type.Options, other.Type.Options)
}

// addFunctionEnv adds the variables of a function that the task calls. If another function asks something else of the
// same variable, this one counts too, because each reads the environment by itself. It does not count if the function may
// not run, or if every way to it goes through a caller that gives the variable, because then the value comes from there.
func (c *checker) addFunctionEnv(task *Task, function *Function) {
	for _, variable := range function.Env {
		isDouble := slices.ContainsFunc(task.Env, func(v Variable) bool { return v.Name == variable.Name && !v.asksLike(variable) })
		if isDouble && (gives(task.Env[:len(task.Decl.Env)], task.Decl.Body.Steps, variable.Name) ||
			!c.reaches(task.Decl.Body.Steps, function, variable.Name, map[*Function]bool{})) {
			continue
		}
		task.addEnv(variable)
	}
}

// reaches tells whether the steps surely call a function, also through other ones that do not give the variable.
func (c *checker) reaches(steps []syntax.Step, wanted *Function, variable string, seen map[*Function]bool) bool {
	return slices.ContainsFunc(c.sureCalls(steps), func(call edge[*Function]) bool {
		next := call.to
		if next == wanted || seen[next] {
			return next == wanted
		}
		seen[next] = true
		return !gives(next.Env, next.Decl.Body.Steps, variable) && c.reaches(next.Decl.Body.Steps, wanted, variable, seen)
	})
}

// gives tells whether a task or a function declares a variable or changes it with env NAME = value.
func gives(header []Variable, steps []syntax.Step, variable string) bool {
	found := slices.ContainsFunc(header, func(v Variable) bool { return v.Name == variable })
	walk(steps, func(step syntax.Step) {
		set, ok := step.(*syntax.EnvSet)
		found = found || ok && set.Name.Name == variable
	})
	return found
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
		if !forAll[name] && len(users[name]) == 1 {
			c.report(diagnostic.New(diagnostic.WarnEnvPlace, variable.Place, users[name][0], name))
		}
	}
}
