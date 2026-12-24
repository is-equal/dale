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

// take folds only the output of a task that worked, because a folded group hides the reason of a
// failure.
func (g *groups) take(notes func(string) []chunk, t Task) []chunk {
	held := g.held[t.Name]
	if len(held) == 0 {
		return nil
	}
	delete(g.held, t.Name)
	title := "Output of " + t.Name
	if t.failed() {
		return append(append([]chunk{gapLine}, notes(title)...), held...)
	}
	lines := append(notes("::group::"+title), held...)
	return append(lines, notes("::endgroup::")...)
}
