package plan

import (
	"math/big"
	"slices"

	"github.com/is-equal/dale/internal/diagnostic"
)

// sort puts each task after the ones that it waits for, and gives it its number. A needs below a line that surely ends its
// task starts nothing, so only a task that the call leaves out gets its place from such a line.
func (p *Plan) sort() {
	goal, seen := p.Tasks[len(p.Tasks)-1], map[*Task]bool{}
	p.Tasks = nil
	var add func(*Task)
	add = func(task *Task) {
		if seen[task] {
			return
		}
		seen[task] = true
		for _, group := range task.Needs {
			for _, needed := range group.Tasks {
				if group.Reached || needed.unreached {
					add(needed)
				}
			}
		}
		p.Tasks = append(p.Tasks, task)
		task.Number = len(p.Tasks)
	}
	add(goal)
}

// tasksBefore gives, for each task of the plan, the ones that always end before it starts, and in apart the ones that never
// run at the same time as one of its lines. A set has one bit for each task, in the order of the plan. Two tasks can run at
// the same time if neither is in apart of the other. A task that the call leaves out waits for none, and none waits for it.
func (p *Plan) tasksBefore() (starts, apart []*big.Int) {
	// ends has the tasks that end before each one ends, and needed the ones that end before it starts. A step above a
	// needs runs before the tasks of the group, so they are in the first set only.
	ends, needed, before := make([]*big.Int, len(p.Tasks)), make([]*big.Int, len(p.Tasks)), make([]*big.Int, len(p.Tasks))
	// opened has the tasks that surely ended, or wait at a needs below a step of their own, when each one starts. Such a
	// task runs none of its lines until the one ends, because the one is in that needs or starts after the task ended.
	opened := make([]*big.Int, len(p.Tasks))
	for i, task := range p.Tasks {
		ends[i], needed[i] = new(big.Int), new(big.Int)
		for _, group := range task.Needs {
			addTasks(ends[i], group, ends)
			if !group.belowSteps {
				addTasks(needed[i], group, ends)
			}
		}
	}

	// The plan has each task after its needs, so a walk from the end sees every request of a task before it. The
	// first request that comes starts the task, so only what ended before all of them is certain.
	for i := len(p.Tasks) - 1; i >= 0; i-- {
		if before[i] == nil {
			before[i], opened[i] = new(big.Int), new(big.Int)
		}
		ended := new(big.Int).Set(before[i])
		for _, group := range p.Tasks[i].Needs {
			if !group.Reached {
				continue
			}
			waiting := new(big.Int).Or(ended, opened[i])
			if group.belowSteps {
				waiting.SetBit(waiting, i, 1)
			}
			for _, task := range group.Tasks {
				at := task.Number - 1
				if before[at] == nil {
					before[at], opened[at] = new(big.Int).Set(ended), new(big.Int).Set(waiting)
				}
				before[at].And(before[at], ended)
				opened[at].And(opened[at], waiting)
			}
			addTasks(ended, group, ends)
		}
	}
	starts, apart = make([]*big.Int, len(p.Tasks)), make([]*big.Int, len(p.Tasks))
	for i := range before {
		starts[i] = new(big.Int).Or(before[i], needed[i])
		apart[i] = new(big.Int).Set(starts[i])
	}
	for i := range opened {
		for k := range p.Tasks {
			if opened[i].Bit(k) == 1 {
				apart[k].SetBit(apart[k], i, 1)
			}
		}
	}
	return starts, apart
}

func addTasks(set *big.Int, group Group, needed []*big.Int) {
	if !group.Reached {
		return
	}
	for _, task := range group.Tasks {
		set.Or(set, needed[task.Number-1])
		set.SetBit(set, task.Number-1, 1)
	}
}

// block is a part of the plan. Its tasks can run at the same time, except the ones that wait for another.
type block struct {
	tasks []*Task
	// after has the numbers of the tasks of the block that each task waits for.
	after [][]diagnostic.Text
}

// isTogether tells whether more than one task of the block runs.
func (b block) isTogether() bool {
	running := 0
	for _, task := range b.tasks {
		if !task.unreached {
			running++
		}
	}
	return running > 1
}

func (p *Plan) blocks() []block {
	waits, apart := p.tasksBefore()
	// A block starts at a task if no task above it runs at the same time as a line of this one or of one below it. A task
	// that the call leaves out does not count. Only a wait at the start gives an after.
	above := make([]*big.Int, len(p.Tasks))
	running := new(big.Int)
	for i, task := range p.Tasks {
		above[i] = new(big.Int).Set(running)
		if !task.unreached {
			running.SetBit(running, i, 1)
		}
	}
	starts := make([]bool, len(p.Tasks))
	common := new(big.Int).Set(apart[len(apart)-1])
	for i, task := range slices.Backward(p.Tasks) {
		if !task.unreached {
			common.And(common, apart[i])
		}
		starts[i] = new(big.Int).AndNot(above[i], common).Sign() == 0
	}

	var blocks []block
	first := 0
	for i, task := range p.Tasks {
		if starts[i] {
			blocks, first = append(blocks, block{}), i
		}
		last := &blocks[len(blocks)-1]
		last.tasks = append(last.tasks, task)
		last.after = append(last.after, nearest(waits, first, i))
	}
	return blocks
}

// nearest leaves out the tasks that another task of the list already waits for.
func nearest(before []*big.Int, first, task int) []diagnostic.Text {
	left := new(big.Int).Set(before[task])
	var numbers []diagnostic.Text
	for i := task - 1; i >= first; i-- {
		if left.Bit(i) == 1 {
			numbers = append([]diagnostic.Text{diagnostic.Count(i + 1)}, numbers...)
			left.AndNot(left, before[i])
		}
	}
	return numbers
}

// Together writes "a uses it" or "a, b and c use it".
func Together(names []diagnostic.Text, one, many diagnostic.Text) diagnostic.Text {
	if len(names) == 1 {
		many = one
	}
	return diagnostic.Say("<names> <verb>", listed(names), many)
}

func listed(items []diagnostic.Text) diagnostic.Text {
	last := len(items) - 1
	if last < 1 {
		return diagnostic.Concat(items...)
	}
	return diagnostic.Say("<items> and <last>", diagnostic.Join(items[:last], ", "), items[last])
}
