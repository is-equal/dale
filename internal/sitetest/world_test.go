package sitetest

import (
	"maps"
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
	name    string // the value that keeps the output, or ""
	program string
	args    []string
	quiet   bool
}

var (
	callLine   = regexp.MustCompile(`^\s*(?:(?:env )?([\w-]+)\s*(?::[^=]*)?=\s*)?(?:in "[^"]*" )?(quiet )?(?:run|check) +(.+?)(?: *\{)?\s*$`)
	word       = regexp.MustCompile(`"(?:[^"\\]|\\.)*"|\S+`)
	headline   = regexp.MustCompile(`^(\S+\.dale):(\d+):\d+  (error|warning): (.*)$`)
	failedWith = regexp.MustCompile(`([\w./-]+)(?: [\w-]+)? (?:failed|stopped) with exit code (\d+)$`)
	missing    = regexp.MustCompile(`([\w./-]+) is not installed`)
	fileRead   = regexp.MustCompile(`(?:([\w-]+) = )?(?:text )?file "([^"$]+)" (?:read|copy|move|sha256|size|append)`)
	inFolder   = regexp.MustCompile(`\bin "([^"]+)"`)
	envInput   = regexp.MustCompile(`(?m)^\s*env ([A-Z_a-z]\w*): *([^=\n]+?)\s*$`)
	printed    = regexp.MustCompile(`(?m)^\s*(?:print|confirm|fail) "((?:[^"\\]|\\.)*)"`)
	printName  = regexp.MustCompile(`(?m)^\s*print ([\w-]+)\s*$`)
	hole       = regexp.MustCompile(`\\\$\\\{([\w-]+)\\\}`)
	causeValue = regexp.MustCompile(`^\s*(?:Cause: )?([\w-]+) is "([^"]*)"$`)
	programAsk = regexp.MustCompile(`\bprogram ([\w.-]+) (?:exists|path)`)
	itemLine   = regexp.MustCompile(`^▸ (\S+) `)
	daleLine   = regexp.MustCompile(`^$|^▸ |^[\w-]+( [\w-]+=\S+)*\s+(done|failed|skipped)(\s{3}.*)?$|^(Plan|Tasks|Nothing was run\.|confirmed by --confirm:.*|On exit: .*|Output of .*|File {2,}.*|Machine {2,}.*)$|^\s+\d+ {2}|\[y/N\]`)
)

func calls(code string) []call {
	var all []call
	for i, line := range strings.Split(code, "\n") {
		found := callLine.FindStringSubmatch(line)
		if found == nil {
			continue
		}
		words := word.FindAllString(found[3], -1)
		for j, w := range words {
			words[j] = argument(w)
		}
		all = append(all, call{line: i + 1, name: found[1], quiet: found[2] != "", program: words[0], args: words[1:]})
	}
	return all
}

func argument(w string) string {
	if strings.HasPrefix(w, "${") && strings.HasSuffix(w, "...}") {
		return "**"
	}
	if strings.Contains(w, "${") {
		return "*"
	}
	if len(w) > 1 && strings.HasPrefix(w, `"`) {
		return strings.Trim(w, `"`)
	}
	return w
}

func buildWorld(code string, output []string) world {
	w := world{env: map[string]string{}, files: map[string]string{}}
	all := calls(code)
	text := strings.Join(output, "\n")
	values, claimed := shownValues(code, output)

	w.addPrograms(code, all, text)
	failing, hasFailing := w.readErrors(code, all, output)
	if hasFailing {
		w.rules = append(w.rules, failing)
	}
	w.addValues(all, values)
	w.addProgramLines(code, all, programLines(code, output, claimed), hasFailing)
	w.addFiles(code, output, values)
	w.addEnv(code, text, values)
	return w
}

func (w *world) addPrograms(code string, all []call, output string) {
	functions := regexp.MustCompile(`(?m)^function ([\w-]+)`).FindAllStringSubmatch(code, -1)
	names := []string{}
	for _, c := range all {
		names = append(names, c.program)
	}
	for _, asked := range programAsk.FindAllStringSubmatch(code, -1) {
		names = append(names, asked[1])
	}
	for _, name := range names {
		isFunction := slices.ContainsFunc(functions, func(f []string) bool { return f[1] == name })
		isMissing := slices.ContainsFunc(missing.FindAllStringSubmatch(output, -1), func(m []string) bool { return m[1] == name })
		if name == "*" || name == "**" || isFunction || isMissing || slices.Contains(w.programs, name) {
			continue
		}
		if !strings.HasPrefix(name, "./") && strings.ContainsAny(name, `/\`) {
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

// shownValues finds what each ${name} holds, from the texts that the output shows with it.
// claimed has the lines that dale prints.
func shownValues(code string, output []string) (values map[string]string, claimed map[int]bool) {
	values, claimed = map[string]string{}, map[int]bool{}
	for i, line := range output {
		if found := causeValue.FindStringSubmatch(line); found != nil {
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
func programLines(code string, output []string, claimed map[int]bool) []string {
	var lines []string
	for i, line := range output {
		if headline.MatchString(line) || strings.HasPrefix(line, "error: ") || strings.HasPrefix(line, "warning: ") {
			break
		}
		question := i+1 < len(output) && strings.HasPrefix(output[i+1], "Continue?")
		if claimed[i] || question || daleLine.MatchString(line) || (printName.MatchString(code) && !prefixed.MatchString(line)) {
			continue
		}
		lines = append(lines, line)
	}
	return lines
}

func (w *world) addValues(all []call, values map[string]string) {
	for _, c := range all {
		if c.name == "" {
			continue
		}
		value, known := values[c.name]
		if !known {
			w.unknown = append(w.unknown, strings.Join(append([]string{c.program}, c.args...), " "))
			continue
		}
		w.rules = append(w.rules, rule{Program: path.Base(c.program), Args: c.args, Stdout: value + "\n"})
	}
}

// addProgramLines gives the shown lines to the call that fails or, without one, to the first call
// that writes to the screen. A line "name | text" goes to the program of that name, which stays up.
func (w *world) addProgramLines(code string, all []call, lines []string, hasFailing bool) {
	stays := strings.Contains(code, "spawn {")
	byName := map[string]string{}
	var plain []string
	for _, line := range lines {
		if at := prefixed.FindString(line); at != "" {
			name := strings.TrimRight(at, " |")
			byName[name] += line[len(at):] + "\n"
			continue
		}
		plain = append(plain, line)
	}
	text := ""
	if len(plain) > 0 {
		text = strings.Join(plain, "\n") + "\n"
	}
	if hasFailing {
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

func (w *world) addFiles(code string, output []string, values map[string]string) {
	text := strings.Join(output, "\n")
	for _, found := range fileRead.FindAllStringSubmatch(code, -1) {
		name, file := found[1], found[2]
		if strings.Contains(text, file+" does not exist") || !isInside(file) {
			continue
		}
		w.files[file] = "my-app\n"
		if value, known := values[name]; known {
			w.files[file] = value + "\n"
		}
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

func TestTheCallAtTheErrorLineFailsWithTheShownCodeAndText(t *testing.T) {
	w := buildWorld("task test {\n  run npm ci\n  run npm test\n}\n", []string{"npm ERR", "tasks.dale:3:3  error: npm failed with exit code 4"})

	first := w.rules[0]
	if w.exit != 4 || first.Exit != 4 || !slices.Equal(first.Args, []string{"test"}) || first.Stderr != "npm ERR\n" {
		t.Fatalf("got %d %+v", w.exit, w.rules)
	}
}

func TestAValueThatTheOutputShowsIsTheAnswerOfItsProgram(t *testing.T) {
	w := buildWorld("task v {\n  tag = run git describe\n  print \"Version ${tag}\"\n}\n", []string{"Version v1.4.0", "v   done"})

	if len(w.rules) != 1 || w.rules[0].Stdout != "v1.4.0\n" || len(w.unknown) != 0 {
		t.Fatalf("got %+v", w)
	}
}

func TestAProgramThatTheOutputCallsMissingIsNotInstalled(t *testing.T) {
	w := buildWorld("task t {\n  run npm test\n  run git status\n}\n", []string{"error: npm is not installed", "  Cause: t uses it"})

	if !slices.Equal(w.programs, []string{"git"}) || w.exit != 2 {
		t.Fatalf("got %v %d", w.programs, w.exit)
	}
}

func TestARequiredVariableIsSetUnlessTheOutputMissesIt(t *testing.T) {
	code := "task t {\n  env A: text\n  env B: secret\n}\n"
	w := buildWorld(code, []string{"error: t needs the environment variable B"})

	if !slices.Equal(slices.Collect(maps.Keys(w.env)), []string{"A"}) {
		t.Fatalf("got %v", w.env)
	}
}
