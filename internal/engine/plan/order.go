package plan

import (
	"math/big"

	"github.com/is-equal/dale/internal/diagnostic"
)

// tasksBefore gives, for each task of the plan, the ones that always end before it starts. A set has one bit
// for each task, in the order of the plan. Two tasks can run at the same time if neither is before the other.
func (p *Plan) tasksBefore() []*big.Int {
	needed := make([]*big.Int, len(p.Tasks))
	for i, task := range p.Tasks {
		needed[i] = new(big.Int)
		for _, group := range task.Needs {
			addTasks(needed[i], group, needed)
		}
	}

	// The plan has each task after its needs, so a walk from the end sees every request of a task before it. The
	// first request that comes starts the task, so only what ended before all of them is certain.
	before := make([]*big.Int, len(p.Tasks))
	before[len(p.Tasks)-1] = new(big.Int)
	for i := len(p.Tasks) - 1; i >= 0; i-- {
		ended := new(big.Int).Set(before[i])
		for _, group := range p.Tasks[i].Needs {
			for _, task := range group.Tasks {
				at := task.Number - 1
				if before[at] == nil {
					before[at] = new(big.Int).Set(ended)
				}
				before[at].And(before[at], ended)
			}
			addTasks(ended, group, needed)
		}
	}
	for i := range before {
		before[i].Or(before[i], needed[i])
	}
	return before
}

func addTasks(set *big.Int, group Group, needed []*big.Int) {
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

func (p *Plan) blocks() []block {
	before := p.tasksBefore()
	// A block starts at a task if this one and all the ones below it wait for every task above it.
	starts := make([]bool, len(p.Tasks))
	common := new(big.Int).Set(before[len(before)-1])
	for i := len(before) - 1; i >= 0; i-- {
		common.And(common, before[i])
		starts[i] = int(new(big.Int).Not(common).TrailingZeroBits()) >= i
	}

	var blocks []block
	first := 0
	for i, task := range p.Tasks {
		if starts[i] {
			blocks, first = append(blocks, block{}), i
		}
		last := &blocks[len(blocks)-1]
		last.tasks = append(last.tasks, task)
		last.after = append(last.after, nearest(before, first, i))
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
