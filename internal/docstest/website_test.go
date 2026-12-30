//go:build darwin || linux

package docstest

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/is-equal/dale/internal/language/syntax"
)

type status string

const (
	passed      status = "pass"
	failed      status = "FAIL"
	notPossible status = "not possible"
)

// minimumPassed is the number of examples that pass. Without it, a runner that runs nothing also says ok.
const minimumPassed = 828

type outcome struct {
	page   string
	line   int
	what   string
	status status
	detail string
}

type example struct {
	page string
	line int
	what string
	run  func() (status, string)
}

type runner struct {
	dale     string
	examples string
	temp     string
	mu       sync.Mutex
	count    int
}

const (
	checkTooLong = "the check waits longer than the runner"
	laterWord    = "a word of version "
)

var (
	longLimit    = regexp.MustCompile(`ran out of time after \d+[mh]`)
	tooEarly     = regexp.MustCompile(`comes in version ([0-9.]+)`)
	included     = regexp.MustCompile(`(?m)^include "([^"]+)"`)
	assignment   = regexp.MustCompile(`^([A-Z_]+)=("[^"]*"|\S*) +`)
	outsidePaths = regexp.MustCompile(`(?m)^.*"(/|~)[^"]*".*\b(delete|write|append|move|copy|create)\b`)
	fileOK       = regexp.MustCompile(`(?m)^File +ok`)
	crash        = regexp.MustCompile(`(?m)^(panic: |goroutine \d+ \[)`)
)

// The folders of examples whose files are not complete examples. examples/README.md says what each one has.
const (
	piecesFolder = "pieces"
	wrongFolder  = "wrong"
	callsFolder  = "calls"
)

// pageFolder gives the folder of the complete examples of the page of a file of examples. A piece, a mistake and a
// call include from there, because the included files of a page are beside its complete examples.
func pageFolder(file string) string {
	kind, rest, _ := strings.Cut(file, "/")
	if kind == piecesFolder || kind == wrongFolder || kind == callsFolder {
		return path.Dir(rest)
	}
	return path.Dir(file)
}

func TestTheExamplesOfTheWebsiteRunAsThePagesShow(t *testing.T) {
	repository := filepath.Join("..", "..")
	// EvalSymlinks, because on macOS a program sees /private/var for /var.
	temp, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	r := &runner{dale: filepath.Join(temp, "dale"), examples: filepath.Join(repository, "examples"), temp: temp}
	build := exec.Command("go", "build", "-tags", "docstest", "-o", r.dale, "./cmd/dale")
	build.Dir = repository
	if output, err := build.CombinedOutput(); err != nil {
		t.Fatalf("go build ./cmd/dale: %v\n%s", err, output)
	}
	all, err := r.collect(repository)
	if err != nil {
		t.Fatal(err)
	}
	report(t, runAll(all))
}

func (r *runner) collect(repository string) ([]example, error) {
	pages, err := readPages(filepath.Join(repository, "website", "src", "content", "docs"), r.examples)
	if err != nil {
		return nil, err
	}
	var all []example
	for _, page := range slices.Sorted(maps.Keys(pages)) {
		blocks := pages[page]
		pool := append(daleBlocks(blocks), earlierPages(page, pages)...)
		var examples []example
		for _, one := range readShown(blocks) {
			what := "$ " + one.command
			if one.command == "" {
				what = strings.TrimSpace(strings.Join(one.output, " "))
			}
			examples = append(examples, example{page, one.line, what, func() (status, string) { return r.runShown(one, pool) }})
		}
		for _, b := range blocks {
			if b.lang == "dale" && !b.hidden {
				examples = append(examples, example{page, b.line, "dale code", func() (status, string) {
					status, detail := r.checkBlock(b, pool)
					if problem := noticeProblem(b, status, detail); problem != "" && strings.HasPrefix(page, "reference/") {
						return failed, problem
					}
					return status, detail
				}})
			}
		}
		if version := versionOfPage(page); version > syntax.CurrentVersion {
			for i := range examples {
				examples[i].run = func() (status, string) { return notPossible, laterWord + version.String() }
			}
		}
		all = append(all, examples...)
	}
	files, err := r.exampleFiles()
	if err != nil {
		return nil, err
	}
	return append(all, r.fileExamples(files)...), nil
}

// exampleFiles reads the files of examples, by their path inside that folder.
func (r *runner) exampleFiles() (map[string]string, error) {
	files := map[string]string{}
	err := filepath.WalkDir(r.examples, func(file string, entry os.DirEntry, err error) error {
		if err != nil || filepath.Ext(file) != ".dale" {
			return err
		}
		text, err := os.ReadFile(file)
		if err != nil {
			return err
		}
		name, err := filepath.Rel(r.examples, file)
		files[filepath.ToSlash(name)] = strings.ReplaceAll(string(text), "\r\n", "\n")
		return err
	})
	return files, err
}

// fileExamples checks each file of examples by the folder that holds it. A complete example passes alone, and dale
// refuses each one of wrong/. A file of pieces/ needs a task or the other code of its page, and a file of calls/ is a
// command line whose error the page shows, so the test of its page checks it. An included file is checked together
// with the file that includes it.
func (r *runner) fileExamples(files map[string]string) []example {
	isIncluded := map[string]bool{}
	for name, text := range files {
		for _, include := range included.FindAllStringSubmatch(text, -1) {
			isIncluded[path.Join(pageFolder(name), include[1])] = true
		}
	}
	var all []example
	for _, name := range slices.Sorted(maps.Keys(files)) {
		kind, _, _ := strings.Cut(name, "/")
		switch {
		case isIncluded[name] || kind == piecesFolder || kind == callsFolder:
		case kind == wrongFolder:
			all = append(all, example{"examples/" + name, 1, "dale refuses the file", func() (status, string) { return r.refuses(files[name], name) }})
		default:
			all = append(all, example{"examples/" + name, 1, "the file", func() (status, string) { return r.check(files[name], name) }})
		}
	}
	return all
}

// refuses proves that dale refuses a mistake of a page. A piece goes inside a task, so that only the mistake is wrong.
func (r *runner) refuses(code, file string) (status, string) {
	if strings.HasPrefix(code, "$ ") {
		return failed, "a call of dale is no dale code, and dale refuses it whatever the mistake is. Move it to examples/calls/"
	}
	if !topLevel.MatchString(code) {
		code = "task example {\n" + code + "}\n"
	}
	done, _, judged, detail := r.runCheck(code, file)
	if judged != "" {
		return judged, detail
	}
	return refusal(done)
}

// refusal tells whether dale --check refused a file for an error in it. A hang or a crash of dale is no refusal.
func refusal(done result) (status, string) {
	switch {
	case done.timedOut:
		return failed, "dale --check did not end\n" + done.output
	case crash.MatchString(done.output):
		return failed, "dale --check crashed\n" + done.output
	case done.exit == 0 || fileOK.MatchString(done.output):
		return failed, "dale accepts this mistake. If it shows only when the task runs, move the file to examples/pieces/\n" + done.output
	case !strings.Contains(done.output, "error:"):
		return failed, fmt.Sprintf("dale --check ended with exit %d and no error\n%s", done.exit, done.output)
	}
	return passed, ""
}

// noticeProblem compares the notice before an example with what the real dale does with it.
func noticeProblem(b block, result status, detail string) string {
	isLater := strings.HasPrefix(detail, laterWord)
	hasNotice := strings.Contains(b.above, "<LaterWords ")
	if isLater && !hasNotice && !strings.Contains(b.above, "<FeatureVersion ") {
		return "the example uses " + detail + ", and no <LaterWords> or <FeatureVersion> before it says so"
	}
	if hasNotice && result == passed {
		return "dale accepts the example, and the <LaterWords> before it says that it does not work"
	}
	return ""
}

// checkBlock proves that dale accepts the code of a page. A piece goes inside a task.
func (r *runner) checkBlock(b block, pool []block) (status, string) {
	if b.column == "This does not work" {
		return notPossible, "a mistake shown as a fragment: its error block is the example"
	}
	var first status
	var why string
	sources := sourcesOf(b, "", pool)
	if sources[len(sources)-1].wrapped {
		sources = sources[1:]
	}
	for _, from := range sources {
		status, detail := r.check(from.code, b.file)
		if status == passed {
			return passed, ""
		}
		if first == "" {
			first, why = status, detail
		}
	}
	if first == failed && b.fragment {
		return notPossible, "only a fragment"
	}
	return first, why
}

// check runs dale --check on the code. from is the file of examples with the code, for its includes.
func (r *runner) check(code, from string) (status, string) {
	done, at, judged, detail := r.runCheck(code, from)
	if judged != "" {
		return judged, detail
	}
	if done.exit != 0 {
		return failed, fmt.Sprintf("dale --check: exit %d\n%s", done.exit, strings.Join(normalRun(done.output, at), "\n"))
	}
	return passed, ""
}

// runCheck runs dale --check on the code. It gives a status only when the code cannot get a check here.
func (r *runner) runCheck(code, from string) (result, places, status, string) {
	w := buildWorld(code, nil, nil, "")
	project, env, at, err := r.prepare(code, w, from)
	if errors.Is(err, errNoFile) || errors.Is(err, errTwoKinds) {
		return result{}, at, notPossible, err.Error()
	}
	if err != nil {
		return result{}, at, failed, err.Error()
	}
	done, err := runSession(session{program: r.dale, args: []string{"--check"}, dir: project, env: env})
	if err != nil {
		return done, at, failed, err.Error()
	}
	if version := tooEarly.FindStringSubmatch(done.output); version != nil {
		return done, at, notPossible, laterWord + version[1]
	}
	return done, at, "", ""
}

func (r *runner) runShown(one shown, pool []block) (status, string) {
	if reason := cannotRun(one); reason != "" {
		return notPossible, reason
	}
	var impossible, closest string
	most := -1
	for _, b := range one.sources {
		for _, from := range shownFiles(one, b, pool) {
			for _, guess := range guesses(from.code, one.output) {
				status, detail, same := r.compare(one, from, guess, b.file)
				if status == passed {
					return passed, ""
				}
				// Each other try would also wait until the limit of the runner.
				if detail == checkTooLong {
					return notPossible, detail
				}
				if status == notPossible && !from.added {
					impossible = detail
				}
				if status == failed && same > most {
					closest, most = detail, same
				}
			}
		}
	}
	if impossible == "" {
		impossible = incomplete(one, pool)
	}
	if impossible != "" {
		return notPossible, impossible
	}
	return failed, closest
}

func cannotRun(one shown) string {
	text := strings.Join(one.output, "\n")
	command := one.command
	for assignment.MatchString(command) {
		command = assignment.ReplaceAllString(command, "")
	}
	switch {
	case command != "" && command != "dale" && !strings.HasPrefix(command, "dale "):
		return "a Bash block: the command is not dale"
	case strings.ContainsAny(command, "|<>&;"):
		return "a Bash block: the command needs a shell"
	case strings.ContainsAny(text, "⠋⠙⠹⠸✓"):
		return "shows the screen of a terminal with the live line or the marks"
	case longLimit.MatchString(text):
		return "shows a time limit of minutes"
	case strings.Contains(text, "waiting"):
		return "needs another task or a full computer at the same time"
	case strings.Contains(text, "ubuntu") || strings.Contains(text, "s390x") || strings.Contains(text, "has no home folder"):
		return "shows another computer"
	case len(one.sources) == 0:
		return "the page has no dale code above this output"
	case command == "" && !slices.ContainsFunc(one.output, headline.MatchString):
		return "an output without its command and without a place in a file"
	}
	return ""
}

// compare also gives how many lines of the page dale wrote, to show the closest try of a failure.
func (r *runner) compare(one shown, from source, guess, file string) (result status, detail string, same int) {
	code := from.code
	if outsidePaths.MatchString(code) && one.command != "" {
		return notPossible, "the code changes a path outside the project", 0
	}
	w := buildWorld(code, one.output, one.answers, guess)
	project, env, at, err := r.prepare(code, w, file)
	if errors.Is(err, errNoFile) || errors.Is(err, errTwoKinds) {
		return notPossible, err.Error(), 0
	}
	if err != nil {
		return failed, err.Error(), 0
	}
	want := normalPage(onThisComputer(code, one.output))
	next, how := sessionFor(one, code, w, at)
	next.program, next.dir, next.env = r.dale, project, append(env, next.env...)
	done, err := runSession(next)
	if err != nil {
		return failed, err.Error(), 0
	}
	if version := tooEarly.FindStringSubmatch(done.output); version != nil {
		return notPossible, laterWord + version[1], 0
	}
	if done.timedOut && strings.Contains(code, "check ") {
		return notPossible, checkTooLong, 0
	}
	got := withoutCounters(normalRun(done.output, at), code)
	if from.wrapped {
		got = unwrapped(got)
	}
	sameExit := one.command == "" || done.stopped || done.exit == w.exit
	if matches(want, got, how) && sameExit && !done.timedOut {
		return passed, "", 0
	}
	for _, line := range want {
		if line != "" && slices.Contains(got, line) {
			same++
		}
	}
	detail = difference(want, got) + fmt.Sprintf("exit %d, want %d\n--- page\n%s\n--- dale\n%s", done.exit, w.exit, strings.Join(want, "\n"), strings.Join(got, "\n"))
	if done.timedOut {
		detail = "dale did not end\n" + detail
	}
	if len(w.unknown) > 0 {
		detail = "the page shows no answer for: " + strings.Join(w.unknown, "; ") + "\n" + detail
	}
	return failed, detail, same
}

// sessionFor gives the call of dale that the page shows and how much of the output the page has.
// Without a command, the page shows an error of the file, which `dale --check` also finds, or a
// program that failed in the first task.
func sessionFor(one shown, code string, w world, at places) (session, match) {
	firstTask := regexp.MustCompile(`(?m)^task ([\w-]+)`).FindStringSubmatch(code)
	onlyInRun := slices.ContainsFunc(one.output, failedWith.MatchString) || slices.ContainsFunc(one.output, noFolder.MatchString)
	if one.command == "" && firstTask != nil && onlyInRun {
		return session{args: firstTask[1:]}, inside
	}
	if one.command == "" {
		return session{args: []string{"--check"}}, inside
	}
	next, how := session{piped: one.piped}, whole
	command := one.command
	for found := assignment.FindStringSubmatch(command); found != nil; found = assignment.FindStringSubmatch(command) {
		next.env = append(next.env, found[1]+"="+strings.Trim(found[2], `"`))
		command = command[len(found[0]):]
	}
	next.args = shellWords(command)[1:]
	text := strings.Join(one.output, "\n")
	next.terminal = strings.Contains(text, "[y/N]")
	if next.terminal {
		next.env = append(next.env, "TERM=dumb")
	}
	if strings.Contains(text, "[y/N] y") {
		next.answer = "y"
	}
	if strings.TrimSpace(text) == "" {
		how = start // the page shows only the command
	}
	waits := next.terminal && next.answer == ""
	if waits || (strings.Contains(code, "spawn {") && w.exit == 0) {
		want := normalPage(one.output)
		how = start
		next.enough = func(output string) bool { return matches(want, withoutCounters(normalRun(output, at), code), start) }
	}
	return next, how
}

var (
	errNoFile   = errors.New("needs a file that the page does not show")
	errTwoKinds = errors.New("uses one path as a program and as a folder")
)

// prepare makes a new project with the code and the fake programs, and the environment of dale. Without
// code, the project has no tasks.dale. from is the file of examples with the code, for its includes.
// PATH has only the fakes, so no real program of this computer runs.
func (r *runner) prepare(code string, w world, from string) (project string, env []string, at places, err error) {
	r.mu.Lock()
	r.count++
	base := filepath.Join(r.temp, strconv.Itoa(r.count))
	r.mu.Unlock()
	at = places{
		root: filepath.ToSlash(filepath.Join(base, "my-app")),
		home: filepath.ToSlash(filepath.Join(base, "home")),
		temp: filepath.ToSlash(filepath.Join(base, "tmp")),
		bin:  filepath.ToSlash(filepath.Join(base, "bin")),
	}
	files := maps.Clone(w.files)
	if code != "" {
		files["tasks.dale"] = code
	}
	for _, include := range included.FindAllStringSubmatch(code, -1) {
		text, found := r.includedFile(from, include[1])
		if !found {
			return "", nil, at, errNoFile
		}
		files[include[1]] = text
	}
	for _, folder := range append(w.folders, at.home, at.temp, at.bin, at.root) {
		if !filepath.IsAbs(folder) {
			folder = filepath.Join(at.root, folder)
		}
		if err := os.MkdirAll(folder, 0o700); err != nil {
			return "", nil, at, err
		}
	}
	for name, text := range files {
		file := filepath.Join(at.root, name)
		if err := os.MkdirAll(filepath.Dir(file), 0o700); err != nil {
			return "", nil, at, err
		}
		if err := os.WriteFile(file, []byte(text), 0o600); err != nil {
			return "", nil, at, err
		}
	}
	for _, program := range w.programs {
		folder := at.bin
		if strings.Contains(program, "/") {
			folder = at.root
		}
		if info, err := os.Stat(filepath.Join(folder, program)); err == nil && info.IsDir() {
			return "", nil, at, errTwoKinds
		}
		if err := installProgram(filepath.Join(folder, program)); err != nil {
			return "", nil, at, err
		}
	}
	script := filepath.Join(base, "script.json")
	rules, err := json.Marshal(w.rules)
	if err != nil {
		return "", nil, at, err
	}
	if err := os.WriteFile(script, rules, 0o600); err != nil {
		return "", nil, at, err
	}
	env = []string{
		"PATH=" + filepath.FromSlash(at.bin),
		"HOME=" + at.home,
		"USERPROFILE=" + at.home,
		"LOCALAPPDATA=" + at.home,
		"XDG_CACHE_HOME=" + filepath.Join(base, "cache"),
		"TMPDIR=" + at.temp,
		"TMP=" + at.temp,
		"TEMP=" + at.temp,
		"SystemRoot=" + os.Getenv("SystemRoot"),
		"NO_COLOR=1",
		"LANG=C.UTF-8",
		"DALE_RESOURCES=off",
		scriptVariable + "=" + script,
	}
	for name, value := range w.env {
		env = append(env, name+"="+value)
	}
	return filepath.FromSlash(at.root), env, at, nil
}

// includedFile takes the file from the examples, because a page does not show each included file.
func (r *runner) includedFile(from, name string) (string, bool) {
	if from == "" || !isInside(name) {
		return "", false
	}
	text, err := os.ReadFile(filepath.Join(r.examples, filepath.FromSlash(pageFolder(from)), name))
	return string(text), err == nil
}

func runAll(all []example) []outcome {
	outcomes := make([]outcome, len(all))
	var wait sync.WaitGroup
	free := make(chan struct{}, runtime.GOMAXPROCS(0))
	for i, one := range all {
		free <- struct{}{}
		wait.Go(func() {
			status, detail := one.run()
			outcomes[i] = outcome{one.page, one.line, one.what, status, detail}
			<-free
		})
	}
	wait.Wait()
	return outcomes
}

// report logs the list by page. Run with -v to see it when all pass.
func report(t *testing.T, outcomes []outcome) {
	slices.SortStableFunc(outcomes, func(a, b outcome) int {
		if a.page != b.page {
			return strings.Compare(a.page, b.page)
		}
		return a.line - b.line
	})
	var list strings.Builder
	count := map[status]int{}
	page := ""
	for _, o := range outcomes {
		count[o.status]++
		if o.page != page {
			page = o.page
			fmt.Fprintf(&list, "\n%s\n", page)
		}
		fmt.Fprintf(&list, "  %-12s line %-4d %.70s\n", o.status, o.line, o.what)
		if o.detail != "" {
			fmt.Fprintf(&list, "               %s\n", strings.ReplaceAll(o.detail, "\n", "\n               "))
		}
	}
	t.Logf("%s\n%d pass, %d fail, %d not possible", list.String(), count[passed], count[failed], count[notPossible])
	if count[failed] > 0 {
		t.Errorf("%d examples of the website do not run as the pages show", count[failed])
	}
	if count[passed] < minimumPassed {
		t.Errorf("only %d examples of the website passed, and the minimum is %d. If examples left the pages on purpose, "+
			"set minimumPassed in website_test.go to %d", count[passed], minimumPassed, count[passed])
	}
}
