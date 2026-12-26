package terminal

// groups keeps the output of each task until the task ends, because a group of GitHub Actions
// cannot be inside another one, and the lines of two tasks would mix.
type groups struct{ held map[string]*kept }

// hold gives back the outputs that it cannot keep any more. The caller shows and closes them.
func (g *groups) hold(task string, lines []chunk) (stuck []*kept) {
	for _, line := range lines {
		if g.held[task] == nil {
			g.held[task] = &kept{whole: true}
		}
		g.held[task].add(line)
		if g.held[task].stuck {
			stuck = append(stuck, g.take(task))
		}
	}
	return stuck
}

// take gives nil if the task wrote nothing. The caller closes the output.
func (g *groups) take(task string) *kept {
	output := g.held[task]
	delete(g.held, task)
	return output
}

// addFolded makes a closed group. The reason of a failure is never only in one, because nobody sees it there.
func (p *plain) addFolded(task string, output *kept) {
	p.add(p.notes("::group::Output of " + p.name(task))...)
	p.addWhole(output)
	p.add(p.notes("::endgroup::")...)
}

// addWhole writes each part before it reads the next one, because the output can be bigger than the memory.
func (p *plain) addWhole(output *kept) {
	output.each(func(lines []chunk) {
		p.waitAnswer()
		p.add(lines...)
		p.flush()
	})
}
