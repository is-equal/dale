package syntax

import "slices"

// NeedsOf gives the lines needs of a task, in the order of the text.
func NeedsOf(steps []Step) []*Needs {
	var lines []*Needs
	for _, step := range steps {
		if line, ok := step.(*Needs); ok {
			lines = append(lines, line)
		}
	}
	return lines
}

// Prepares tells whether a line can come before needs: it keeps a value, checks, prints or asks, and changes nothing.
func Prepares(step Step) bool {
	// A forgotten step refuses the needs, which is the safe side.
	//exhaustive:ignore
	switch s := step.(type) {
	case *Needs, *Print, *Confirm, *Fail, *Return, *EnvDecl:
		return true
	case *Assign:
		_, creates := s.Value.(*TemporaryFolder)
		return !creates && blocksPrepare(s)
	case *If:
		return blocksPrepare(s)
	}
	return false
}

func blocksPrepare(step Step) bool {
	return !slices.ContainsFunc(Blocks(step), func(block *Block) bool { return preparing(block.Steps) < len(block.Steps) })
}

func preparing(steps []Step) int {
	for i, step := range steps {
		if !Prepares(step) {
			return i
		}
	}
	return len(steps)
}

// Opening counts the lines up to the last needs or confirm that has only lines that prepare before it. They run before
// the task waits for room, so that nobody waits, or holds memory, for a task that these lines can end.
func Opening(steps []Step) int {
	for count := preparing(steps); count > 0; count-- {
		if opens(steps[count-1]) {
			return count
		}
	}
	return 0
}

func opens(step Step) bool {
	// The other steps matter only for what is inside them.
	//exhaustive:ignore
	switch step.(type) {
	case *Needs, *Confirm:
		return true
	}
	for _, block := range Blocks(step) {
		for _, inside := range block.Steps {
			if opens(inside) {
				return true
			}
		}
	}
	return false
}
