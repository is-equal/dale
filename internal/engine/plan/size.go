package plan

import (
	"errors"
	"slices"

	"github.com/is-equal/dale/internal/diagnostic"
	"github.com/is-equal/dale/internal/engine/eval"
	"github.com/is-equal/dale/internal/language/check"
	"github.com/is-equal/dale/internal/language/syntax"
	"github.com/is-equal/dale/internal/system"
)

// TooBig gives an error for each task whose call without values has a plan that Build refuses. The check of the file counts
// only the names of the tasks, and a needs with a value can make the same task another one. Only the first such task of
// each path has the error, because a call that reaches it stops too. A task that needs a value from the call has none,
// because only the call knows the value.
func TooBig(world *eval.World, env system.Env) ([]diagnostic.Problem, error) {
	tasks := world.Project.Tasks
	if !hasValuesInNeeds(tasks) {
		return nil, nil // each task is then one task of the plan, and the check of the file counts them
	}
	top, wrong, err := world.Top(env)
	if err != nil {
		return nil, err
	}
	lacks := slices.ContainsFunc(tasks, func(task *check.Task) bool { return len(lackedBy(env, task, wrong)) > 0 })
	tooBig := map[string]bool{} // the keys of the calls that have the error
	var found []diagnostic.Problem
	for _, task := range mayBeTooBig(world.Project) {
		b := &builder{plan: &Plan{World: world}, top: top, seen: map[string]*Task{}, lacks: lacks, tooBig: tooBig}
		root, err := b.header(Goal{Task: task}, false)
		if err != nil {
			continue // the call needs a value, or the value of a param is wrong, which the call says
		}
		_, err = b.add(Goal{Task: task}, false)
		if errors.Is(err, errReachesTooBig) {
			tooBig[root.key()] = true
			continue
		}
		if errors.Is(err, errTooManyTasks) {
			tooBig[root.key()] = true
			found = append(found, diagnostic.Make(diagnostic.PlanTooBig, task.Decl.Name.At, diagnostic.Count(check.MaxTasks)))
		}
	}
	return found, nil
}

// errReachesTooBig stops the plan of a call that reaches a call that TooBig already found.
var errReachesTooBig = errors.New("the plan reaches a call that is too big")

func hasValuesInNeeds(tasks []*check.Task) bool {
	return slices.ContainsFunc(tasks, func(task *check.Task) bool {
		return slices.ContainsFunc(syntax.NeedsOf(task.Decl.Body.Steps), func(needs *syntax.Needs) bool {
			return slices.ContainsFunc(needs.Calls, func(call *syntax.Call) bool { return len(call.Args) > 0 })
		})
	})
}

// mayBeTooBig gives the tasks that can need more than check.MaxTasks, each after the ones that it needs. Each task of a
// plan comes from its own path of calls of needs from the task of the call, so a task with fewer paths fits. The count
// stops above the limit, because a hostile file can have more paths than a number holds.
func mayBeTooBig(project *check.Project) []*check.Task {
	paths := map[*check.Task]int{}
	var found []*check.Task
	for _, task := range neededFirst(project.Tasks) {
		count := 1
		for _, needs := range syntax.NeedsOf(task.Decl.Body.Steps) {
			for _, call := range needs.Calls {
				count = min(count+paths[project.Task(call.Task.Name)], check.MaxTasks+1)
			}
		}
		paths[task] = count
		if count > check.MaxTasks {
			found = append(found, task)
		}
	}
	return found
}

// neededFirst puts each task after the ones that it needs.
func neededFirst(tasks []*check.Task) []*check.Task {
	var order []*check.Task
	seen := map[*check.Task]bool{}
	for _, task := range tasks {
		for _, one := range reachable(task) {
			if !seen[one] {
				seen[one] = true
				order = append(order, one)
			}
		}
	}
	return order
}
