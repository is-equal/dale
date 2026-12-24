package terminal

// groups keeps the output of each task until the task ends, because a group of GitHub Actions
// cannot be inside another one, and the lines of two tasks would mix.
type groups struct{ held map[string]*kept }

func (g *groups) hold(task string, lines []chunk) {
	for _, line := range lines {
		if g.held[task] == nil {
			g.held[task] = &kept{}
		}
		g.held[task].add(line)
	}
}

// take gives nil if the task wrote nothing. The caller closes the output.
func (g *groups) take(task string) *kept {
	output := g.held[task]
	delete(g.held, task)
	return output
}

// addFolded makes a closed group. The reason of a failure is never only in one, because nobody sees it there.
func (p *plain) addFolded(t Task, output *kept) {
	p.add(p.notes("::group::Output of " + t.Name)...)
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
