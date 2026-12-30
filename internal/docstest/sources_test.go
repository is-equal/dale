//go:build darwin || linux

package docstest

import (
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// source is a tasks.dale that can be behind an example.
type source struct {
	code    string
	wrapped bool // a task was put around the piece, so its lines moved down by one
	added   bool // tasks that the block does not show were added at the end
}

var (
	definition = regexp.MustCompile(`(?ms)^(?:task|function) ([\w-]+).*?^\}\n`)
	topLevel   = regexp.MustCompile(`(?m)^(task|function|include) `)
	taskCall   = regexp.MustCompile(`(?m)^\s*(needs )?([a-zA-Z][\w-]*)((?: +[\w-]+=\S+)*)\s*$`)
	saidLine   = regexp.MustCompile("line (\\d+) is `([^`]+)`")
	taskCount  = regexp.MustCompile(`^File +ok, (\d+) tasks?`)
	listedTask = regexp.MustCompile(`^(?:  \d+  ([\w-]+)|([\w-]+)(?: \S+=\S+)* {3,}(?:done|failed|skipped)\b.*)$`)
	noSuchTask = regexp.MustCompile(`the task \S+ does not exist[^$]*?\n  did you mean: ([\w-]+)`)
	anyCall    = regexp.MustCompile(`(?m)\b(?:run|check) +([\w-]+)`)
)

// sourcesOf gives the files that a block can stand for: the block alone, and the block with the
// other tasks of the page. pool has the blocks that can define these tasks, the nearest first.
func sourcesOf(b block, task string, pool []block) []source {
	if task == "" {
		task = "example"
	}
	if !topLevel.MatchString(b.code) {
		wrapped := "task " + task + " {\n" + b.code + "}\n"
		return []source{{code: b.code}, {code: wrapped, wrapped: true}, {code: withMissing(wrapped, pool), wrapped: true, added: true}}
	}
	all := []source{{code: b.code}}
	for _, code := range []string{withMissing(b.code, pool), withAll(b.code, pool)} {
		if code != all[len(all)-1].code {
			all = append(all, source{code: code, added: true})
		}
	}
	return all
}

// shownFiles gives the files of a block, and the block with the wrong line that the error shows.
func shownFiles(one shown, b block, pool []block) []source {
	if slices.ContainsFunc(one.output, func(line string) bool { return strings.HasPrefix(line, "There is no tasks.dale") }) {
		return []source{{}}
	}
	task := taskOf(one.command)
	all := sourcesOf(b, task, pool)
	if wrong, changed := withWrongLine(b.code, one); changed {
		b.code = wrong
		all = append(sourcesOf(b, task, pool), all...)
	}
	if right := noSuchTask.FindStringSubmatch(strings.Join(one.output, "\n")); right != nil {
		stub := "\ntask " + right[1] + " {\n  run " + right[1] + "-program\n}\n"
		for _, from := range all {
			all = append(all, source{code: from.code + stub, wrapped: from.wrapped, added: true})
		}
	}
	if number, excerpt := excerptOf(one.output); number == 1 {
		all = append(all, sourcesOf(block{code: excerpt + "\n"}, task, pool)...)
	}
	return all
}

// withWrongLine puts the mistake in the code when the page has it only in the error, in a
// "did you mean", or in a sentence such as: line 3 is `if run a`.
func withWrongLine(code string, one shown) (string, bool) {
	at := slices.IndexFunc(one.output, headline.MatchString)
	if at < 0 {
		return code, false
	}
	place := headline.FindStringSubmatch(one.output[at])
	number, _ := strconv.Atoi(place[2])
	lines := strings.Split(code, "\n")
	if number > len(lines) {
		return code, false
	}
	line := lines[number-1]
	indent := line[:len(line)-len(strings.TrimLeft(line, " "))]
	_, excerpt := excerptOf(one.output)
	wrong, _, isUnknown := strings.Cut(place[4], " does not exist")
	said := saidLine.FindStringSubmatch(one.note)
	switch {
	case excerpt != "":
		line = indent + excerpt
	case said != nil && said[1] == place[2]:
		line = indent + said[2]
	case isUnknown && at+1 < len(one.output):
		right := strings.TrimPrefix(strings.TrimSpace(one.output[at+1]), "did you mean: ")
		line = strings.Replace(line, right, wrong, 1)
	}
	if line == lines[number-1] {
		return code, false
	}
	lines[number-1] = line
	return strings.Join(lines, "\n"), true
}

// incomplete tells what the page does not show of the file behind an example, or gives "". A hidden
// file is always complete.
func incomplete(one shown, pool []block) string {
	if slices.ContainsFunc(one.sources, func(b block) bool { return b.hidden && strings.Contains(b.code, "task "+taskOf(one.command)) }) {
		return ""
	}
	isDefined := func(name string) bool {
		return slices.ContainsFunc(pool, func(b block) bool { return definitions(b.code)[name] != "" })
	}
	tasks := map[string]bool{}
	for _, b := range pool {
		for name, text := range definitions(b.code) {
			tasks[name] = tasks[name] || strings.HasPrefix(text, "task")
		}
	}
	if task := taskOf(one.command); task != "" && !isDefined(task) {
		return "the page does not show the task " + task
	}
	for _, line := range one.output {
		if count := taskCount.FindStringSubmatch(line); count != nil && count[1] != strconv.Itoa(len(tasks)) {
			return "the page does not show all the tasks of the file"
		}
		if listed := listedTask.FindStringSubmatch(line); listed != nil && !tasks[listed[1]+listed[2]] {
			return "the page does not show the task " + listed[1] + listed[2]
		}
	}
	return ""
}

func definitions(code string) map[string]string {
	found := map[string]string{}
	for _, d := range definition.FindAllStringSubmatch(code, -1) {
		found[d[1]] = d[0]
	}
	return found
}

// withMissing adds each task and function that the code calls and does not define. A task that no
// block defines becomes one that only calls a program.
func withMissing(code string, pool []block) string {
	for {
		added := missingIn(code, pool)
		if added == "" {
			return code
		}
		code += "\n" + added
	}
}

func missingIn(code string, pool []block) string {
	defined := definitions(code)
	for _, called := range anyCall.FindAllStringSubmatch(code, -1) {
		if text, found := inPool(called[1], pool); found && defined[called[1]] == "" && strings.HasPrefix(text, "function") {
			return text
		}
	}
	inParallel := false
	for line := range strings.Lines(code) {
		line = strings.TrimSpace(line)
		if line == "needs parallel {" || line == "}" {
			inParallel = line != "}"
			continue
		}
		called := taskCall.FindStringSubmatch(line)
		if called == nil || defined[called[2]] != "" || (called[1] == "" && !inParallel) {
			continue
		}
		if text, found := inPool(called[2], pool); found {
			return text
		}
		stub := "task " + called[2] + " {\n"
		for argument := range strings.FieldsSeq(called[3]) {
			name, _, _ := strings.Cut(argument, "=")
			stub += "  param " + name + ": text\n  print \"${" + name + "}\"\n"
		}
		return stub + "  run " + called[2] + "-program\n}\n"
	}
	return ""
}

func withAll(code string, pool []block) string {
	for _, b := range pool {
		for _, d := range definition.FindAllStringSubmatch(b.code, -1) {
			if definitions(code)[d[1]] == "" && b.column != "This does not work" {
				code += "\n" + d[0]
			}
		}
	}
	return withMissing(code, pool)
}

func inPool(name string, pool []block) (string, bool) {
	for _, b := range pool {
		if text := definitions(b.code)[name]; text != "" && b.column != "This does not work" {
			return text, true
		}
	}
	return "", false
}

// byExcerpt puts the blocks first that have the line of code that the error shows, at its place. If one of them is a hidden
// file, the page wrote it for this error, and no other block can say that the example is not possible.
func byExcerpt(blocks []block, output []string) []block {
	number, excerpt := excerptOf(output)
	if excerpt == "" {
		return blocks
	}
	has := func(b block) bool {
		lines := strings.Split(b.code, "\n")
		return number <= len(lines) && strings.TrimSpace(lines[number-1]) == excerpt
	}
	matching := slices.DeleteFunc(slices.Clone(blocks), func(b block) bool { return !has(b) })
	if slices.ContainsFunc(matching, func(b block) bool { return b.hidden }) {
		return matching
	}
	others := slices.DeleteFunc(slices.Clone(blocks), has)
	return append(matching, others...)
}

func excerptOf(output []string) (line int, text string) {
	for i, shownLine := range output {
		place := headline.FindStringSubmatch(shownLine)
		if place == nil {
			continue
		}
		for j := i + 1; j+1 < len(output); j++ {
			if strings.HasPrefix(strings.TrimSpace(output[j+1]), "^") {
				line, _ = strconv.Atoi(place[2])
				return line, strings.TrimSpace(output[j])
			}
		}
	}
	return 0, ""
}

// earlierPages gives the blocks of the lessons before this one, the nearest first, because each
// lesson goes on with the file of the last.
func earlierPages(page string, pages map[string][]block) []block {
	number, err := strconv.Atoi(path.Base(page))
	if err != nil || path.Dir(page) != "learn" {
		return nil
	}
	var blocks []block
	for n := number - 1; n > 0; n-- {
		blocks = append(blocks, daleBlocks(pages["learn/"+strconv.Itoa(n)])...)
	}
	return blocks
}

// daleBlocks gives the dale code of a page, the last first.
func daleBlocks(blocks []block) []block {
	dale := slices.DeleteFunc(slices.Clone(blocks), func(b block) bool { return b.lang != "dale" || b.hidden })
	slices.Reverse(dale)
	return dale
}
