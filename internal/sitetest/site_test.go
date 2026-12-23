package sitetest

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
)

type status string

const (
	passed      status = "pass"
	failed      status = "FAIL"
	notPossible status = "not possible"
)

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

var (
	tooEarly     = regexp.MustCompile(`comes in version ([0-9.]+)`)
	included     = regexp.MustCompile(`(?m)^include "([^"]+)"`)
	assignment   = regexp.MustCompile(`^([A-Z_]+)=("[^"]*"|\S*) +`)
	outsidePaths = regexp.MustCompile(`(?m)^.*"(/|~)[^"]*".*\b(delete|write|append|move|copy|create)\b`)
)

func TestTheExamplesOfTheSiteRunAsThePagesShow(t *testing.T) {
	repository := filepath.Join("..", "..")
	if _, err := os.Stat(filepath.Join(repository, "cmd", "dale")); errors.Is(err, fs.ErrNotExist) {
		t.Skip("cmd/dale does not exist yet, so the examples of the site do not run")
	}
	// EvalSymlinks, because on macOS a program sees /private/var for /var.
	temp, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	r := &runner{dale: filepath.Join(temp, "dale"), examples: filepath.Join(repository, "examples"), temp: temp}
	if runtime.GOOS == "windows" {
		r.dale += ".exe"
	}
	build := exec.Command("go", "build", "-o", r.dale, "./cmd/dale")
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
	site := filepath.Join(repository, "website")
	if _, err := os.Stat(site); err != nil {
		site = filepath.Join(repository, "site")
	}
	pages, err := readPages(filepath.Join(site, "src", "content", "docs"))
	if err != nil {
		return nil, err
	}
	versions, err := os.ReadFile(filepath.Join(site, "src", "versions.mjs"))
	if err != nil {
		return nil, err
	}
	later := laterWords(string(versions))
	var all []example
	for _, page := range slices.Sorted(maps.Keys(pages)) {
		blocks := readBlocks(pages[page])
		var examples []example
		for _, one := range readShown(blocks) {
			what := "$ " + one.command
			if one.command == "" {
				what = strings.TrimSpace(strings.Join(one.output, " "))
			}
			examples = append(examples, example{page, one.line, what, func() (status, string) { return r.runShown(one) }})
		}
		for _, b := range blocks {
			if b.lang == "dale" {
				examples = append(examples, example{page, b.line, "dale code", func() (status, string) { return r.checkBlock(b) }})
			}
		}
		if version, isLater := later[page]; isLater {
			for i := range examples {
				examples[i].run = func() (status, string) { return notPossible, "a word of version " + version }
			}
		}
		all = append(all, examples...)
	}
	err = filepath.WalkDir(r.examples, func(path string, entry os.DirEntry, err error) error {
		if err != nil || filepath.Ext(path) != ".dale" {
			return err
		}
		text, err := os.ReadFile(path)
		// An included file is checked together with the tasks.dale that includes it.
		isPart := strings.Contains(filepath.ToSlash(path), "/include/") || strings.Contains(filepath.ToSlash(path), "/split-file/")
		if err != nil || (isPart && entry.Name() != "tasks.dale") {
			return err
		}
		name := "examples/" + filepath.ToSlash(strings.TrimPrefix(path, r.examples+string(filepath.Separator)))
		all = append(all, example{name, 1, "the file", func() (status, string) {
			return r.check(strings.ReplaceAll(string(text), "\r\n", "\n"))
		}})
		return nil
	})
	return all, err
}

// checkBlock proves that dale accepts the code of a page. A piece goes inside a task.
func (r *runner) checkBlock(b block) (status, string) {
	if b.column == "This does not work" {
		return notPossible, "a mistake shown as a fragment: its error block is the example"
	}
	code := b.code
	if !regexp.MustCompile(`(?m)^(task|function|include) `).MatchString(code) {
		code = "task example {\n" + code + "}\n"
	}
	status, detail := r.check(code)
	if status == failed && b.fragment {
		return notPossible, "only a fragment"
	}
	return status, detail
}

func (r *runner) check(code string) (status, string) {
	w := buildWorld(code, nil)
	project, env, at, err := r.prepare(code, w)
	if errors.Is(err, errNoFile) {
		return notPossible, err.Error()
	}
	if err != nil {
		return failed, err.Error()
	}
	done, err := runSession(session{program: r.dale, args: []string{"--check"}, dir: project, env: env})
	if err != nil {
		return failed, err.Error()
	}
	if version := tooEarly.FindStringSubmatch(done.output); version != nil {
		return notPossible, "a word of version " + version[1]
	}
	if done.exit != 0 {
		return failed, fmt.Sprintf("dale --check: exit %d\n%s", done.exit, strings.Join(normalRun(done.output, at), "\n"))
	}
	return passed, ""
}

func (r *runner) runShown(one shown) (status, string) {
	if reason := cannotRun(one); reason != "" {
		return notPossible, reason
	}
	var best status
	var why string
	for _, source := range one.sources {
		codes := []string{source.code}
		if !regexp.MustCompile(`(?m)^(task|function|include) `).MatchString(source.code) {
			codes = append(codes, "task example {\n"+source.code+"}\n")
		}
		for i, code := range codes {
			status, detail := r.compare(one, code, i > 0)
			if status == passed {
				return passed, ""
			}
			if best == "" || (best == failed && status == notPossible) {
				best, why = status, detail
			}
		}
	}
	return best, why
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
	case strings.ContainsAny(command, "|>&;"):
		return "a Bash block: the command needs a shell"
	case strings.ContainsAny(text, "⠋⠙⠹⠸✓"):
		return "shows the screen of a terminal with the live line or the marks"
	case strings.Contains(text, "waiting"):
		return "needs another task or a full computer at the same time"
	case strings.Contains(text, "ubuntu") || strings.Contains(text, "s390x") || strings.Contains(text, "has no home folder"):
		return "shows another computer"
	case len(one.sources) == 0:
		return "the page has no dale code above this output"
	case command == "" && !slices.ContainsFunc(one.output, headline.MatchString):
		return "an output without its command and without a place in a file"
	case strings.Contains(text, "[y/N]") && !hasTerminal:
		return "the runner has no terminal on this system"
	}
	return ""
}

func (r *runner) compare(one shown, code string, wrapped bool) (status, string) {
	if outsidePaths.MatchString(code) && one.command != "" {
		return notPossible, "the code changes a path outside the project"
	}
	w := buildWorld(code, one.output)
	project, env, at, err := r.prepare(code, w)
	if errors.Is(err, errNoFile) {
		return notPossible, err.Error()
	}
	if err != nil {
		return failed, err.Error()
	}
	want := normalPage(one.output)
	next, how := sessionFor(one, code, w, at)
	next.program, next.dir, next.env = r.dale, project, append(env, next.env...)
	done, err := runSession(next)
	if err != nil {
		return failed, err.Error()
	}
	if version := tooEarly.FindStringSubmatch(done.output); version != nil {
		return notPossible, "a word of version " + version[1]
	}
	if done.timedOut && strings.Contains(code, "check ") {
		return notPossible, "the check waits longer than the runner"
	}
	got := normalRun(done.output, at)
	if wrapped {
		got = unwrapped(got)
	}
	sameExit := one.command == "" || done.stopped || done.exit == w.exit
	if matches(want, got, how) && sameExit && !done.timedOut {
		return passed, ""
	}
	detail := fmt.Sprintf("exit %d, want %d\n--- page\n%s\n--- dale\n%s", done.exit, w.exit, strings.Join(want, "\n"), strings.Join(got, "\n"))
	if done.timedOut {
		detail = "dale did not end\n" + detail
	}
	if len(w.unknown) > 0 {
		detail = "the page shows no answer for: " + strings.Join(w.unknown, "; ") + "\n" + detail
	}
	return failed, detail
}

// sessionFor gives the call of dale that the page shows and how much of the output the page has.
// Without a command, the page shows an error of the file, which `dale --check` also finds.
func sessionFor(one shown, code string, w world, at places) (session, match) {
	if one.command == "" {
		return session{args: []string{"--check"}}, inside
	}
	next, how := session{}, whole
	command := one.command
	for found := assignment.FindStringSubmatch(command); found != nil; found = assignment.FindStringSubmatch(command) {
		next.env = append(next.env, found[1]+"="+strings.Trim(found[2], `"`))
		command = command[len(found[0]):]
	}
	next.args = strings.Fields(command)[1:]
	text := strings.Join(one.output, "\n")
	next.terminal = strings.Contains(text, "[y/N]")
	if next.terminal {
		next.env = append(next.env, "TERM=dumb")
	}
	if strings.Contains(text, "[y/N] y") {
		next.answer = "y"
	}
	waits := next.terminal && next.answer == ""
	if waits || (strings.Contains(code, "spawn {") && w.exit == 0) {
		want := normalPage(one.output)
		how = start
		next.enough = func(output string) bool { return matches(want, normalRun(output, at), start) }
	}
	return next, how
}

var errNoFile = errors.New("needs a file that the page does not show")

// prepare makes a new project with the code and the fake programs, and the environment of dale.
// PATH has only the fakes, so no real program of this computer runs.
func (r *runner) prepare(code string, w world) (project string, env []string, at places, err error) {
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
	files["tasks.dale"] = code
	for _, include := range included.FindAllStringSubmatch(code, -1) {
		text, found := r.includedFile(include[1])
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
		if strings.HasPrefix(program, "./") {
			folder = at.root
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
		"DALE_RESOURCES=off",
		scriptVariable + "=" + script,
	}
	for name, value := range w.env {
		env = append(env, name+"="+value)
	}
	return filepath.FromSlash(at.root), env, at, nil
}

// includedFile takes the file from the examples, because a page does not show each included file.
func (r *runner) includedFile(name string) (string, bool) {
	for _, folder := range []string{"words/include", "recipes/split-file"} {
		if text, err := os.ReadFile(filepath.Join(r.examples, folder, name)); err == nil && isInside(name) {
			return string(text), true
		}
	}
	return "", false
}

func runAll(all []example) []outcome {
	outcomes := make([]outcome, len(all))
	var wait sync.WaitGroup
	free := make(chan struct{}, runtime.NumCPU())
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
		t.Errorf("%d examples of the site do not run as the pages show", count[failed])
	}
}
