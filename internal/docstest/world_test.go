//go:build darwin || linux

package docstest

import (
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// world is the computer that an example needs: it is read from the code and from the shown output.
type world struct {
	programs []string // names, or paths that start with "./"
	rules    []rule
	env      map[string]string
	files    map[string]string
	folders  []string
	exit     int
	unknown  []string // commands whose value the page does not show
}

// call is one `run` or `check` line of the code.
type call struct {
	line    int
	task    string // or the function around it
	name    string // the value that keeps the output, or ""
	folder  string // of the `in` around it
	program string
	args    []string
	quiet   bool
	// usesOutput is true for a command whose block has a line with `@output`.
	usesOutput bool
}

var (
	callLine     = regexp.MustCompile(`^\s*(?:(?:env )?([\w-]+)\s*(?::[^=]*)?=\s*)?(?:in "[^"]*" )?(quiet )?(?:run|check) +(.+?)(?: *\{)?\s*$`)
	word         = regexp.MustCompile(`(?:"(?:[^"\\]|\\.)*"|[^\s"])+`)
	headline     = regexp.MustCompile(`^(\S+\.dale):(\d+):\d+  (error|warning): (.*)$`)
	failedWith   = regexp.MustCompile(`([\w./-]+)(?: [\w-]+)? (?:failed|stopped) with exit code (\d+)$`)
	ignored      = regexp.MustCompile(`(?: (?:handled|ignored):|\),) ([^()]+) \(exit code (\d+)\)`)
	missing      = regexp.MustCompile(`([\w./-]+) is not installed`)
	fileRead     = regexp.MustCompile(`(?:([\w-]+) = )?(?:text )?file "([^"$]+)" (?:read|copy|move|sha256|size|append)`)
	inFolder     = regexp.MustCompile(`\bin "([^"]+)"`)
	envInput     = regexp.MustCompile(`(?m)^\s*env ([A-Z_a-z]\w*): *([^=\n]+?)\s*$`)
	printed      = regexp.MustCompile(`(?m)^\s*(?:print|confirm|fail) "((?:[^"\\]|\\.)*)"`)
	printName    = regexp.MustCompile(`(?m)^\s*print (@?[\w-]+)\s*$`)
	hole         = regexp.MustCompile(`\\\$\\\{(@?[\w-]+)\\\}`)
	causeValue   = regexp.MustCompile(`^\s*(?:Cause: )?(@?[\w-]+) is "([^"]*)"$`)
	skippedValue = regexp.MustCompile(`steps? skipped(?:, first)?: (@?[\w-]+) is "([^"]*)", not "`)
	causeList    = regexp.MustCompile(`^\s*(?:Cause: )?@?[\w-]+ is \[(".*")\]$`)
	options      = regexp.MustCompile(`(?m)^\s*param ([\w-]+): *([\w-]+(?: or [\w-]+)+)`)
	openFolder   = regexp.MustCompile(`^\s*in "([^"]*)" (?:.*\brun|.*\bcheck|\{)`)
	insertion    = regexp.MustCompile(`\$\{[^}]*\}`)
	textValue    = regexp.MustCompile(`(?m)^\s*([\w-]+) = "([\w.-]+)"`)
	outputName   = regexp.MustCompile(`@output\b`)
	existsAsk    = regexp.MustCompile(`\b(file|folder) "([^"$]+)" exists`)
	folderList   = regexp.MustCompile(`\bfolder "([^"$]+)" (?:list|glob)`)
	searchedText = regexp.MustCompile(`\b(?:contains|find) "([^"$]+)"`)
	extracted    = regexp.MustCompile(`([\w-]+) = text @?[\w-]+ extract /([^(/]*)\([^)/]*\)([^/]*)/`)
	programAsk   = regexp.MustCompile(`\bprogram ([\w.-]+) (?:exists|path)`)
	noFolder     = regexp.MustCompile(`the folder \S+ does not exist$`)
	rightFolder  = regexp.MustCompile(`the folder \S+ does not exist\n(?:.*\n)*?  did you mean: (\S+)`)
	openTask     = regexp.MustCompile(`^(?:task|function) ([\w-]+)`)
	itemLine     = regexp.MustCompile(`^▸ (\S+) `)
	daleLine     = regexp.MustCompile(`^$|^▸ |^[\w-]+( [\w-]+=\S+)*\s+(done|failed|skipped)(, \d+ (?:failures? (?:handled|ignored)|steps? skipped).*|, the other tasks continue|\s{3}.*)?$|^(Plan|Tasks|Nothing was run\.|confirmed by --confirm:.*|On exit: .*|Output of .*|From [\w-]+|File {2,}.*|Machine {2,}.*)$|^\s+\d+ {2}|\[y/N\]`)
)

func calls(code string) []call {
	var all []call
	lines := strings.Split(code, "\n")
	var folders []string // of the open blocks
	task := ""
	for i := 0; i < len(lines); i++ {
		first, line := i+1, lines[i]
		for strings.HasSuffix(line, `\`) && i+1 < len(lines) {
			i++
			line = strings.TrimSuffix(line, `\`) + lines[i]
		}
		if opened := openTask.FindStringSubmatch(line); opened != nil {
			task = opened[1]
		}
		if strings.HasPrefix(strings.TrimSpace(line), "}") && len(folders) > 0 {
			folders = folders[:len(folders)-1]
		}
		folder := ""
		if len(folders) > 0 {
			folder = folders[len(folders)-1]
		}
		if in := openFolder.FindStringSubmatch(line); in != nil {
			folder = in[1]
		}
		if strings.HasSuffix(line, "{") {
			folders = append(folders, folder)
		}
		found := callLine.FindStringSubmatch(line)
		if found == nil {
			continue
		}
		var words []string
		for _, w := range word.FindAllString(found[3], -1) {
			if strings.HasPrefix(w, "#") {
				break
			}
			words = append(words, argument(w))
		}
		// bin/my-app${ending} is bin/my-app, except on Windows.
		if name := unquote.Replace(insertion.ReplaceAllString(word.FindString(found[3]), "")); name != "" {
			words[0] = name
		}
		usesOutput := strings.HasSuffix(line, "{") && outputName.MatchString(blockAfter(lines, i))
		all = append(all, call{usesOutput: usesOutput, line: first, task: task, folder: folder, name: found[1], quiet: found[2] != "", program: words[0], args: words[1:]})
	}
	return all
}

// blockAfter gives the lines from a line that opens a block to the "}" of the same indent.
func blockAfter(lines []string, open int) string {
	indent := lines[open][:len(lines[open])-len(strings.TrimLeft(lines[open], " "))]
	end := slices.Index(lines[open:], indent+"}")
	if end < 0 {
		return ""
	}
	return strings.Join(lines[open+1:open+end], "\n")
}

var unquote = strings.NewReplacer(`\"`, `"`, `\\`, `\`, `\$`, `$`, `\n`, "\n", `\t`, "\t", `"`, ``)

func argument(w string) string {
	if strings.HasPrefix(w, "${") && strings.HasSuffix(w, "...}") {
		return "**"
	}
	if strings.Contains(w, "${") {
		return "*"
	}
	return unquote.Replace(w)
}

// guesses gives texts for the programs whose answer the page does not show.
func guesses(code string, output []string) []string {
	all := []string{"", "some text"}
	for _, searched := range searchedText.FindAllStringSubmatch(code, -1) {
		all = append(all, searched[1])
	}
	values, claimed := shownValues(code, output)
	for _, taken := range extracted.FindAllStringSubmatch(code, -1) {
		if value, known := values[taken[1]]; known {
			all = append(all, taken[2]+value+taken[3])
		}
	}
	if lines := unclaimed(output, claimed); len(lines) > 0 {
		all = append(all, strings.Join(lines, "\n"))
	}
	for _, template := range printed.FindAllStringSubmatch(code, -1) {
		if list := captures(template[1], output); len(list) > 1 {
			all = append(all, strings.Join(list, "\n"))
		}
	}
	for _, line := range output {
		if list := causeList.FindStringSubmatch(line); list != nil {
			all = append(all, strings.Join(shellWords(strings.ReplaceAll(list[1], ",", " ")), "\n"))
		}
	}
	return all
}

// captures gives what the first ${name} of a printed text holds in each line of the output.
func captures(template string, output []string) []string {
	pattern := hole.ReplaceAllString(regexp.QuoteMeta(template), "(.*?)")
	if !strings.Contains(pattern, "(.*?)") {
		return nil
	}
	var found []string
	for _, line := range output {
		if match := regexp.MustCompile("^" + pattern + "$").FindStringSubmatch(line); match != nil {
			found = append(found, match[1])
		}
	}
	return found
}

func buildWorld(code string, output []string, answers []rule, guess string) world {
	w := world{env: map[string]string{}, files: map[string]string{}}
	all := calls(code)
	text := strings.Join(output, "\n")
	values, claimed := shownValues(code, output)

	w.addPrograms(code, all, text)
	failing, hasFailing := w.readErrors(code, all, output)
	if hasFailing {
		w.rules = append(w.rules, failing)
	}
	for _, found := range ignored.FindAllStringSubmatch(text, -1) {
		words := shellWords(found[1])
		exit, _ := strconv.Atoi(found[2])
		w.rules = append(w.rules, rule{Program: path.Base(words[0]), Args: words[1:], Exit: exit})
	}
	w.rules = append(w.rules, answers...)
	w.addValues(all, values, guess)
	w.addProgramLines(code, all, programLines(code, output, claimed, hasFailing), hasFailing)
	w.addOtherFailures(all, output)
	for _, c := range all {
		w.rules = append(w.rules, rule{Program: path.Base(c.program), Args: c.args})
	}
	w.addFiles(code, output, values, guess)
	w.addEnv(code, text, values)
	return w
}

func (w *world) addPrograms(code string, all []call, output string) {
	functions := regexp.MustCompile(`(?m)^function ([\w-]+)`).FindAllStringSubmatch(code, -1)
	names := []string{}
	for _, c := range all {
		if strings.Contains(c.program, "/") {
			names = append(names, "./"+path.Join(c.folder, c.program))
			continue
		}
		names = append(names, c.program)
	}
	// A program can come from a value: run ${tool}.
	for _, choice := range options.FindAllStringSubmatch(code, -1) {
		if strings.Contains(code, "run ${"+choice[1]+"}") {
			names = append(names, strings.Split(choice[2], " or ")...)
		}
	}
	for _, name := range names {
		if slices.ContainsFunc(functions, func(f []string) bool { return f[1] == name }) {
			names = slices.DeleteFunc(names, func(n string) bool { return n == name })
		}
	}
	for _, value := range textValue.FindAllStringSubmatch(code, -1) {
		if strings.Contains(code, "run ${"+value[1]+"}") {
			names = append(names, value[2])
		}
	}
	for _, asked := range programAsk.FindAllStringSubmatch(code, -1) {
		names = append(names, asked[1])
	}
	for _, name := range names {
		isMissing := strings.Contains(output, "nstall "+name) || strings.Contains(output, name+" is a task, not a program") || slices.ContainsFunc(missing.FindAllStringSubmatch(output, -1), func(m []string) bool { return m[1] == strings.TrimPrefix(name, "./") || m[1] == name })
		if name == "*" || name == "**" || isMissing || slices.Contains(w.programs, name) {
			continue
		}
		if !isInside(name) || strings.Contains(name, `\`) {
			continue
		}
		w.programs = append(w.programs, name)
	}
}

// readErrors gives the exit code that the output implies and the program call that must fail.
func (w *world) readErrors(code string, all []call, output []string) (rule, bool) {
	errorLine, line, program, exit := "", 0, "", 0
	for _, shownLine := range output {
		if place := headline.FindStringSubmatch(shownLine); place != nil && place[3] == "error" && errorLine == "" {
			errorLine = place[4]
			line, _ = strconv.Atoi(place[2])
		}
		if strings.HasPrefix(shownLine, "error: ") || strings.HasPrefix(shownLine, "  error: ") {
			w.exit = 2
		}
		if found := failedWith.FindStringSubmatch(shownLine); found != nil && program == "" {
			program = found[1]
			exit, _ = strconv.Atoi(found[2])
		}
	}
	if errorLine != "" {
		w.exit = 2
		isFail := strings.Contains(code, `fail "`) && (program != "" || strings.Contains(code, `fail "`+errorLine))
		if isFail || strings.Contains(errorLine, "ran out of time") {
			w.exit = 1
		}
		if failedWith.MatchString(errorLine) {
			w.exit = exit
		}
	}
	if program == "" {
		return rule{}, false
	}
	// The line of the error, or the nearest call of that program above it.
	for _, c := range slices.Backward(all) {
		if c.program == program && (line == 0 || c.line <= line) {
			return rule{Program: path.Base(program), Args: c.args, Exit: exit}, true
		}
	}
	return rule{Program: path.Base(program), Args: []string{"**"}, Exit: exit}, true
}

// addOtherFailures makes the programs of the errors after the first one fail, with the lines of their task.
func (w *world) addOtherFailures(all []call, output []string) {
	isFirst := true
	for _, shownLine := range output {
		place := headline.FindStringSubmatch(shownLine)
		if place == nil || place[3] != "error" {
			continue
		}
		found := failedWith.FindStringSubmatch(place[4])
		if isFirst || found == nil {
			isFirst = false
			continue
		}
		line, _ := strconv.Atoi(place[2])
		exit, _ := strconv.Atoi(found[2])
		for _, c := range all {
			if c.line == line {
				text := byTask(output)[c.task]
				w.rules = slices.Insert(w.rules, 0, rule{Program: path.Base(c.program), Args: c.args, Stderr: text, Exit: exit})
			}
		}
	}
}

// byTask gives the text of the lines "name | text" of each name.
func byTask(lines []string) map[string]string {
	texts := map[string]string{}
	for _, line := range lines {
		if at := prefixed.FindString(line); at != "" {
			texts[strings.TrimRight(at, " |")] += line[len(at):] + "\n"
		}
	}
	return texts
}

// shownValues finds what each ${name} holds, from the texts that the output shows with it.
// claimed has the lines that dale prints.
func shownValues(code string, output []string) (values map[string]string, claimed map[int]bool) {
	values, claimed = map[string]string{}, map[int]bool{}
	for i, line := range output {
		if found := causeValue.FindStringSubmatch(line); found != nil {
			values[found[1]] = found[2]
		}
		if found := skippedValue.FindStringSubmatch(line); found != nil {
			values[found[1]] = found[2]
		}
		for _, template := range printed.FindAllStringSubmatch(code, -1) {
			quoted := regexp.QuoteMeta(template[1])
			names := hole.FindAllStringSubmatch(quoted, -1)
			found := regexp.MustCompile("^" + hole.ReplaceAllString(quoted, "(.*?)") + "$").FindStringSubmatch(line)
			if found == nil {
				continue
			}
			claimed[i] = true
			for j, name := range names {
				values[name[1]] = found[j+1]
			}
		}
	}
	return values, claimed
}

// programLines gives the lines of the output that no part of dale writes, up to the first error.
func programLines(code string, output []string, claimed map[int]bool, hasFailing bool) []string {
	lines := unclaimed(output, claimed)
	if !hasFailing && printName.MatchString(code) {
		lines = slices.DeleteFunc(lines, func(l string) bool { return !prefixed.MatchString(l) })
	}
	return lines
}

func unclaimed(output []string, claimed map[int]bool) []string {
	var lines []string
	for i, line := range output {
		if headline.MatchString(line) || strings.HasPrefix(line, "error: ") || strings.HasPrefix(line, "warning: ") {
			break
		}
		question := i+1 < len(output) && strings.HasPrefix(output[i+1], "Continue?")
		if claimed[i] || question || daleLine.MatchString(line) {
			continue
		}
		lines = append(lines, line)
	}
	return lines
}

func (w *world) addValues(all []call, values map[string]string, guess string) {
	for _, c := range all {
		name := c.name
		if name == "" && c.usesOutput {
			name = "@output"
		}
		if name == "" {
			continue
		}
		value, known := values[name]
		if !known {
			w.unknown = append(w.unknown, strings.Join(append([]string{c.program}, c.args...), " "))
			if guess != "" {
				w.rules = append(w.rules, rule{Program: path.Base(c.program), Args: c.args, Stdout: guess + "\n"})
			}
			continue
		}
		w.rules = append(w.rules, rule{Program: path.Base(c.program), Args: c.args, Stdout: value + "\n"})
	}
}

// addProgramLines gives the shown lines to the call that fails or, without one, to the first call
// that writes to the screen. A line "name | text" goes to the program of that name, which stays up.
func (w *world) addProgramLines(code string, all []call, lines []string, hasFailing bool) {
	stays := strings.Contains(code, "spawn {")
	byName := byTask(lines)
	plain := slices.DeleteFunc(slices.Clone(lines), prefixed.MatchString)
	text := ""
	if len(plain) > 0 {
		text = strings.Join(plain, "\n") + "\n"
	}
	if hasFailing {
		// In parallel, the page shows the lines twice: with the name of the task, and near the error.
		for _, c := range all {
			isFailing := w.rules[0].Program == path.Base(c.program) && slices.Equal(w.rules[0].Args, c.args)
			if isFailing && byName[c.task] != "" && !stays {
				text = byName[c.task]
			}
		}
		w.rules[0].Stderr = text
		text = ""
	}
	for _, c := range all {
		if stays {
			failed := hasFailing && w.rules[0].Program == path.Base(c.program)
			if !failed {
				w.rules = append(w.rules, rule{Program: path.Base(c.program), Args: c.args, Stdout: byName[c.program], Stay: true})
			}
			continue
		}
		if text != "" && c.name == "" && !c.quiet {
			w.rules = append(w.rules, rule{Program: path.Base(c.program), Args: c.args, Stdout: text, Once: true})
			text = ""
		}
	}
}

func (w *world) addFiles(code string, output []string, values map[string]string, guess string) {
	text := strings.Join(output, "\n")
	if guess != "" {
		for _, asked := range existsAsk.FindAllStringSubmatch(code, -1) {
			if asked[1] == "file" && isInside(asked[2]) {
				w.files[asked[2]] = guess + "\n"
			}
		}
	}
	for _, listed := range folderList.FindAllStringSubmatch(code, -1) {
		if strings.Contains(text, listed[1]+" does not exist") || !isInside(listed[1]) {
			continue
		}
		w.folders = append(w.folders, listed[1])
		for _, line := range output {
			if strings.HasPrefix(line, listed[1]+"/") {
				w.files[line] = ""
			}
		}
	}
	for _, found := range fileRead.FindAllStringSubmatch(code, -1) {
		name, file := found[1], found[2]
		if strings.Contains(text, file+" does not exist") || !isInside(file) {
			continue
		}
		w.files[file] = "my-app\n"
		if guess != "" {
			w.files[file] = guess + "\n"
		}
		if value, known := values[name]; known {
			w.files[file] = value + "\n"
		}
	}
	if right := rightFolder.FindStringSubmatch(text); right != nil {
		w.folders = append(w.folders, right[1])
	}
	if strings.Contains(code, `"package.json"`) {
		version := `"version": "1.4.0", `
		if strings.Contains(text, `package.json has no "version"`) {
			version = ""
		}
		w.files["package.json"] = `{"name": "my-app", ` + version + `"private": true, "scripts": {}}` + "\n"
	}
	var items []string
	for _, line := range output {
		if item := itemLine.FindStringSubmatch(line); item != nil {
			items = append(items, item[1])
		}
	}
	for _, found := range inFolder.FindAllStringSubmatch(code, -1) {
		folder := found[1]
		if strings.Contains(text, "folder "+folder+" does not exist") || !isInside(folder) {
			continue
		}
		before, _, isTemplate := strings.Cut(folder, "${")
		if !isTemplate {
			w.folders = append(w.folders, folder)
			continue
		}
		for _, item := range items {
			w.folders = append(w.folders, path.Join(before, item))
		}
	}
}

func isInside(file string) bool {
	return !path.IsAbs(file) && !slices.Contains(strings.Split(file, "/"), "..") && !strings.HasPrefix(file, "~")
}

func (w *world) addEnv(code, output string, values map[string]string) {
	for _, found := range envInput.FindAllStringSubmatch(code, -1) {
		name, kind := found[1], found[2]
		if strings.Contains(output, "environment variable "+name) {
			continue
		}
		choice, _, isChoice := strings.Cut(kind, " or ")
		switch {
		case kind == "yes or no":
			w.env[name] = "no"
		case kind == "number":
			w.env[name] = "1"
		case isChoice:
			w.env[name] = choice
		default:
			w.env[name] = "value-of-" + strings.ToLower(name)
		}
	}
	for name, value := range values {
		if _, declared := w.env[name]; declared {
			w.env[name] = value
		}
	}
}

func TestACallIsReadAsTheWordsThatTheProgramGets(t *testing.T) {
	code := "  run docker build --name=\"Ana Lima\" \\\n    --tag ${tag} \"a \\\"b\\\"\" # note\n"
	all := calls(code)

	if want := []string{"build", "--name=Ana Lima", "--tag", "*", `a "b"`}; len(all) != 1 || !slices.Equal(all[0].args, want) {
		t.Fatalf("got %+v", all)
	}
}
