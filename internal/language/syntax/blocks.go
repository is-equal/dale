package syntax

// Blocks gives the blocks of a step, in the order of the text. Most steps have none and ask for no memory, because the
// check and the plan call it many times for each step.
func Blocks(step Step) (blocks []*Block) {
	add := func(block *Block) {
		if block != nil {
			blocks = append(blocks, block)
		}
	}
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
	case *Assign:
		add(onErrorOf(s.Value))
	case *EnvSet:
		add(onErrorOf(s.Value))
	case *EnvDecl, *EnvPath, *Spawn, *Wait, *Print, *Confirm, *Needs, *Fail, *Skip, *Return, *Action, *TemporaryFolder:
	}
	return blocks
}

func onErrorOf(value Expr) *Block {
	if capture, ok := value.(*Capture); ok {
		return capture.OnError
	}
	return nil
}
