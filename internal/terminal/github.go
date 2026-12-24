package terminal

// groups keeps the output of each task until the task ends, because a group of GitHub Actions
// cannot be inside another one, and the lines of two tasks would mix.
type groups struct{ held map[string][]chunk }

func (g *groups) hold(task string, lines []chunk) {
	for _, line := range lines {
		line.label = ""
		g.held[task] = append(g.held[task], line)
	}
}

func (g *groups) take(task string) []chunk {
	lines := g.held[task]
	delete(g.held, task)
	return lines
}

// folded makes a closed group. The reason of a failure is never only in one, because nobody sees it there.
func folded(notes func(string) []chunk, t Task, lines []chunk) []chunk {
	group := append(notes("::group::Output of "+t.Name), lines...)
	return append(group, notes("::endgroup::")...)
}
