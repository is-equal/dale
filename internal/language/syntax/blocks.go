package syntax

// Blocks gives the blocks of a step, in the order of the text. Most steps have none and ask for no memory, because the
// check and the plan call it many times for each step.
func Blocks(step Step) (blocks []*Block) {
	add := func(block *Block) {
		if block != nil {
			blocks = append(blocks, block)
		}
	}
	//exhaustive:enforce
	switch s := step.(type) {
	case *Run:
		add(s.OnError)
		add(s.Then)
	case *In:
		add(&s.Body)
	case *Check:
		add(s.OnError)
	case *If:
		for i := range s.Branches {
			add(&s.Branches[i].Body)
		}
		add(s.Else)
	case *For:
		add(&s.Body)
	case *OnExit:
		add(&s.Body)
	case *Assign, *EnvDecl, *EnvSet, *EnvPath, *Spawn, *Wait, *Print, *Confirm, *Fail, *Skip, *Return, *Action, *TemporaryFolder:
	}
	return blocks
}
