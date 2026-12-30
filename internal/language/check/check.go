package check

import (
	"cmp"
	"slices"
	"strings"

	"github.com/is-equal/dale/internal/diagnostic"
	"github.com/is-equal/dale/internal/language/syntax"
)

// checker has what all tasks and functions share.
type checker struct {
	project *Project
	lines   map[string][]string
	found   []diagnostic.Problem
	// facts has what an earlier pass learned about a name, because a line can depend on a line below it: a value
	// that receives a secret at the end of a for is a secret at its start.
	facts map[fact]bool
	top   state
	// topUsed has the names of the top that something reads.
	topUsed map[string]bool
	// topReads has the variables of the environment that each value of the top reads.
	topReads map[string]map[string]bool
	// topEnv has the variables that the lines env … = of the top read, which are for all tasks.
	topEnv map[string]bool
	// topVariables has the variables that the top declares.
	topVariables []Variable
	// inCycle has the functions that call themselves, whose type nobody can know.
	inCycle map[*Function]bool
	changes int
	// others has the lists that began with [] and get something that is not a yes or no. It becomes facts, which need one
	// more pass over all the files, only if asksItem says that a question takes an item of such a list alone.
	others   []fact
	asksItem bool
}

type fact struct {
	kind  factKind
	scope string
	name  string
}

type factKind int

const (
	isSecret factKind = iota
	canBeNil
	// getsOther is about a list that began with [] and gets something that is not a yes or no.
	getsOther
)

// Check looks at a whole project: tasks.dale first, and then the files that it includes, in the order of the
// lines include. The files have no error of syntax, except for one that stops only its task. The diagnostics are in the
// order of the files and have the warnings too, whose texts dale shows only in --check.
func Check(files ...*syntax.File) (*Project, []diagnostic.Problem) {
	c := &checker{lines: map[string][]string{}, facts: map[fact]bool{}}
	for _, file := range files {
		c.lines[file.Path] = strings.Split(file.Source, "\n")
	}
	for {
		learned := len(c.facts)
		c.pass(files)
		if len(c.facts) == learned {
			break
		}
	}
	return c.project, inOrder(files, c.found)
}

func (c *checker) pass(files []*syntax.File) {
	c.found, c.topVariables = nil, nil
	c.others, c.asksItem = nil, false
	c.top = state{own: map[string]holding{}}
	c.topUsed, c.topEnv = map[string]bool{}, map[string]bool{}
	c.topReads = map[string]map[string]bool{}
	c.project = &Project{
		types:   map[syntax.Expr]Type{},
		names:   map[*syntax.Name]Meaning{},
		known:   map[Piece]bool{},
		calls:   map[*syntax.Command]*Call{},
		outputs: map[syntax.Step]OutputUse{},
		inIfs:   map[*syntax.EnvDecl]bool{},
		written: c.raw,

		taskNamed:     map[string]*Task{},
		functionNamed: map[string]*Function{},
		calledSecret:  map[*syntax.Name]bool{},
	}
	c.collect(files)
	order := c.functionOrder()
	c.checkTop()
	var functions, tasks []*body
	for _, function := range order {
		functions = append(functions, c.checkFunction(function))
	}
	for _, task := range c.project.Tasks {
		tasks = append(tasks, c.checkTask(task))
	}
	c.checkPipe(order)
	c.checkNeeds()
	c.checkTopUse()
	c.connect(functions, tasks)
	if c.asksItem {
		for _, other := range c.others {
			c.facts[other] = true
		}
	}
}

func (c *checker) report(d diagnostic.Problem) { c.found = append(c.found, d) }

// inOrder sorts by place, and keeps one diagnostic of each place, because one mistake gives one error. An error that
// stops each call wins over one that stops only its task.
func inOrder(files []*syntax.File, found []diagnostic.Problem) []diagnostic.Problem {
	order := map[string]int{}
	for i, file := range files {
		order[file.Path] = i
	}
	slices.SortStableFunc(found, func(a, b diagnostic.Problem) int {
		return cmp.Or(
			cmp.Compare(order[a.Place.File], order[b.Place.File]),
			cmp.Compare(a.Place.Line, b.Place.Line),
			cmp.Compare(a.Place.Column, b.Place.Column),
			cmp.Compare(a.Severity, b.Severity),
			compareYes(a.StopsOnlyItsTask(), b.StopsOnlyItsTask()),
		)
	})
	return slices.CompactFunc(found, func(a, b diagnostic.Problem) bool {
		return a.Place.File == b.Place.File && a.Place.Line == b.Place.Line && a.Place.Column == b.Place.Column
	})
}

// compareYes puts no before yes.
func compareYes(a, b bool) int {
	switch {
	case a == b:
		return 0
	case b:
		return -1
	}
	return 1
}
