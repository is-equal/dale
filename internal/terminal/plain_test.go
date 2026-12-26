package terminal

import (
	"errors"
	"fmt"
	"io"
	"maps"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestPlainTextHasNoControlCodeAndKeepsTheStreamsApart(t *testing.T) {
	r := startPlain(false, "build", "publish")
	r.Update(running("build", Hidden))
	r.Update(ended("build", Done))
	r.Update(running("publish", Direct))
	r.Suspend()
	r.Resume()
	r.PrintText(Stdout, "", outside("Published"))
	r.Error(outside("error: \x1b[1mbad\x1b[m"))
	publish := ended("publish", Failed)
	publish.Params = []Param{{"tag", valued("a b")}, {"tag", valued("c")}, {"token", valued("${token}")}}
	r.Update(publish)
	r.Close()
	if r.out.String() != "Published\n" {
		t.Errorf("stdout is %q", r.out)
	}
	expectInOrder(t, r.err.String(), "build 1 of 2", "publish 2 of 2", "error: bad",
		"build done 2.0s", `publish tag="a b" tag=c token=${token} failed 2.0s`)
	expectNone(t, r.err.String(), "\x1b", "\r")
}

func TestCounterHasTheTasksThatBeganAndNotTheOnesThatWereSkipped(t *testing.T) {
	r := startPlain(false, "setup", "migrate", "build", "publish")
	r.Update(ended("setup", Done))
	r.Update(ended("migrate", Skipped))
	r.Update(running("build", Hidden))
	r.Update(running("publish", Hidden))
	if text := r.err.String(); text != "▸ build  2 of 4\n▸ publish  3 of 4\n" {
		t.Errorf("there is:\n%s", text)
	}
}

func TestSilentStepSaysEvery30SecondsThatItRuns(t *testing.T) {
	r := startPlain(false, "images")
	r.Update(running("images", Hidden))
	for range 65 {
		r.clock.pass(time.Second)
		r.turn()
	}
	expectInOrder(t, r.err.String(), "still running, 30s", "still running, 1m")
	if n := strings.Count(r.err.String(), "\n"); n != 2 {
		t.Errorf("%d lines in 65 s, want 2:\n%s", n, r.err)
	}
}

func TestWaitSaysItsReasonAtTheStartAndEvery30Seconds(t *testing.T) {
	r := startPlain(false, "migrate")
	task := Task{Name: "migrate", Wait: Wait{Since: noon, Lock: LockWait{Name: "database", Holder: "seed", Elsewhere: true}}}
	r.Update(task)
	r.Update(task)
	r.clock.pass(40 * time.Second)
	r.turn()
	r.turn()
	expectInOrder(t, r.err.String(),
		"waiting for lock database: seed is using it, in another terminal",
		"waiting for lock database: seed is using it, 40s, in another terminal")
	if n := strings.Count(r.err.String(), "\n"); n != 2 {
		t.Errorf("%d lines, want 2:\n%s", n, r.err)
	}
}

func TestErrorsHaveAnEmptyLineBetweenThem(t *testing.T) {
	r := startPlain(false, "test")
	r.Update(ended("test", Failed))
	r.Error(outside("error: npm failed"))
	r.Error(outside("On exit: done"))
	r.Close()
	if text := r.err.String(); text != "error: npm failed\n\nOn exit: done\n" {
		t.Errorf("there is:\n%s", text)
	}
}

func TestTaskThatFailedAloneShowsOnlyItsError(t *testing.T) {
	r := startPlain(false, "test")
	r.Update(running("test", Direct))
	r.Update(ended("test", Failed))
	r.Error(outside("error: npm failed"))
	r.Close()
	if text := strings.TrimSpace(r.err.String()); text != "error: npm failed" {
		t.Errorf("there is more than the error:\n%s", text)
	}
}

func TestKeyTypedBeforeTheQuestionIsNoAnswer(t *testing.T) {
	r := startPlain(false, "publish")
	keys := strings.NewReader("y\n")
	r.dev.asks, r.dev.in = true, keys
	r.dev.dropKeys = func() {
		expectNone(t, r.err.String(), "Continue?")
		keys.Reset("n\n")
	}
	if answer, err := r.Ask(t.Context(), outside("Continue? ")); answer != "n" || err != nil {
		t.Errorf("Ask gave %q, %v", answer, err)
	}
}

const rewriter = "v1\x1b[2K\x1b[1A\x1b[8m\x1b]0;\u202e\rJust a check"

func TestValueCannotRewriteTheTextOfDale(t *testing.T) {
	r := startPlain(false, "a", rewriter)
	r.dev.asks, r.dev.in = true, strings.NewReader("y\n")
	if answer, err := r.Ask(t.Context(), outside("Deletes PRODUCTION "+rewriter+"\nContinue? ")); answer != "y" || err != nil {
		t.Errorf("Ask gave %q, %v", answer, err)
	}
	r.Error(outside("error: Question: Deletes STAGING " + rewriter))
	r.Note(outside("Plan " + rewriter))
	task := running("a", Direct)
	task.Item, task.Params = Item{Text: valued(rewriter), Number: 1, Total: 2}, []Param{{"v", valued(rewriter)}}
	r.Update(task)
	task.State = Done
	r.Update(task)
	r.Close()
	expectInOrder(t, r.err.String(), "Deletes PRODUCTION v1", "Just a check", "Continue?",
		"error: Question: Deletes STAGING v1", "Just a check", "Plan v1", "Just a check", `v="v1\x1b[2K`, "done")
	expectNone(t, r.err.String(), "\x1b", "\r", "\u202e")
}

func TestAfterADirectProgramTheErrorStartsItsOwnLine(t *testing.T) {
	for _, written := range []string{"half a line", "a whole line\n"} {
		term := newTerminal(t, 80, 24)
		dev := term.device()
		dev.color, dev.padsRow = false, true
		p := newPlain(dev, (&clock{now: noon}).Now, false)
		p.Start([]string{"ask"})
		p.Suspend()
		_, _ = io.WriteString(term, written)
		p.Resume()
		p.Error(outside("error: bad"))
		// What the person sees are the rows of the window.
		var lines []string
		for _, row := range term.lines {
			var text strings.Builder
			for _, c := range row.cells {
				text.WriteString(c.text)
			}
			lines = append(lines, strings.TrimRight(text.String(), " "))
		}
		want := strings.TrimSuffix(written, "\n") + "\nerror: bad"
		if got := strings.TrimSpace(strings.Join(lines, "\n")); got != want {
			t.Errorf("after %q there is %q, want %q", written, got, want)
		}
	}
}

func TestLongOutputOfAFailureComesOutWhole(t *testing.T) {
	r := startPlain(false, "test", "lint")
	r.dev.out = r.err
	o := r.Program(Program{Task: "test", Name: outside("npm"), Kind: Hidden})
	line := strings.Repeat("x", 1023) + "\n"
	for range 4 * maxKept / len(line) {
		o.Write(Stdout, []byte(line))
	}
	started, done := make(chan struct{}), make(chan struct{})
	var other sync.WaitGroup
	other.Go(func() {
		r.PrintText(Stderr, "lint", outside("other"))
		close(started)
		for {
			select {
			case <-done:
				return
			default:
				r.PrintText(Stderr, "lint", outside("other"))
				runtime.Gosched()
			}
		}
	})
	<-started
	o.Close(true)
	close(done)
	other.Wait()
	text := r.err.String()
	first, last := strings.Index(text, line), strings.LastIndex(text, line)
	if first < 0 || strings.Contains(text[first:last], "other") {
		t.Error("the output of the failure is missing or has a line of another task inside")
	}
}

// writes keeps what each call wrote.
type writes struct{ calls []string }

func (w *writes) Write(b []byte) (int, error) {
	w.calls = append(w.calls, string(b))
	return len(b), nil
}

func TestTheLinesThatAProgramWroteTogetherAppearAtOnceInOneWrite(t *testing.T) {
	r, log := startPlain(false, "lint", "test"), &writes{}
	r.dev.out, r.dev.err = log, log
	o := r.Program(Program{Task: "lint", Name: outside("npx"), Kind: Named})
	for _, step := range []struct {
		stream     Stream
		text, want string
	}{
		{Stdout, "one\ntwo\nthr", "lint | one\nlint | two\n"},
		{Stderr, "warning\n", "lint | warning\n"},
		{Stdout, "ee\n", "lint | three\n"},
	} {
		log.calls = nil
		o.Write(step.stream, []byte(step.text))
		if got := strings.Join(log.calls, "<next write>"); got != step.want {
			t.Errorf("after %q there is %q, want %q", step.text, got, step.want)
		}
	}
}

func TestLinesOfTasksThatWriteAtTheSameTimeStayWholeAndInOrder(t *testing.T) {
	r := startPlain(false, "lint", "test")
	var programs sync.WaitGroup
	names, want := []string{"lint", "test"}, map[string]string{}
	for _, name := range names {
		var text strings.Builder
		for i := range 5000 {
			fmt.Fprintf(&text, "%s | %s line %d\n", name, name, i)
		}
		want[name] = text.String()
		o := r.Program(Program{Task: name, Name: outside("cat"), Kind: Named})
		programs.Go(func() {
			for part := range slices.Chunk([]byte(strings.ReplaceAll(text.String(), name+" | ", "")), 1000) {
				o.Write(Stdout, part)
			}
			o.Close(false)
		})
	}
	programs.Wait()
	got := map[string]string{}
	for line := range strings.Lines(r.out.String()) {
		name, _, _ := strings.Cut(line, " | ")
		got[name] += line
	}
	if !maps.Equal(got, want) {
		t.Error("a line is missing, broken or out of its order")
	}
}

func TestTheMemoryDoesNotGrowWithTheOutput(t *testing.T) {
	r := startPlain(false, "dev")
	r.dev.out = io.Discard
	o := r.Program(Program{Task: "dev", Name: outside("vite"), Kind: Serving})
	block := []byte(strings.Repeat(strings.Repeat("x", 63)+"\n", 512))
	inUse := func() int64 {
		runtime.GC()
		var m runtime.MemStats
		runtime.ReadMemStats(&m)
		return int64(m.HeapAlloc)
	}
	o.Write(Stdout, block)
	before := inUse()
	for range 1000 {
		o.Write(Stdout, block)
	}
	if grown := inUse() - before; grown > 1<<20 {
		t.Errorf("32 MB of output leave %d bytes in the memory", grown)
	}
	o.Close(false)
}

func TestAProgramThatOwnsTheOutputLearnsThatItsReaderIsGone(t *testing.T) {
	r := startPlain(false, "build")
	reader, writer := io.Pipe()
	r.dev.err = writer
	reader.Close()
	if err := r.Raw()([]byte("line\n")); !errors.Is(err, io.ErrClosedPipe) {
		t.Errorf("the write gave %v", err)
	}
}

func TestTheEndHasTheLastLinesOfALongFailureAndTheWholeIsAbove(t *testing.T) {
	for name, c := range map[string]struct {
		kind   StepKind
		gitHub bool
	}{"named": {Named, false}, "hidden": {Hidden, false}, "GitHub": {Named, true}} {
		r := startPlain(c.gitHub, "lint", "test")
		r.dev.out = r.err
		r.Update(parallel(running("lint", c.kind)))
		o := r.Program(Program{Task: "lint", Name: outside("npx"), Kind: c.kind})
		o.Write(Stdout, []byte("first\n"+strings.Repeat("middle\n", shownAgain)+"last\n"))
		o.Close(true)
		r.Update(parallel(ended("lint", Failed)))
		r.TaskError("lint", outside("error: npx failed"))
		above := r.err.String()
		expectInOrder(t, above, "first", "last")
		r.Close()
		end := strings.TrimPrefix(r.err.String(), above)
		expectInOrder(t, end, "Output of", "lint", string(onlyLastText), "middle", "last", "error: npx failed")
		if strings.Contains(end, "first") {
			t.Errorf("%s: the end has the whole output", name)
		}
	}
}

func TestAFailureThatTheFileHandlesIsNotAtTheEnd(t *testing.T) {
	r := startPlain(false, "lint", "test")
	r.dev.out = r.err
	r.Update(parallel(running("lint", Hidden)))
	o := r.Program(Program{Task: "lint", Name: outside("npx"), Kind: Hidden})
	o.Write(Stdout, []byte("1 problem\n"))
	o.Close(true)
	r.Handled("lint")
	expectInOrder(t, r.err.String(), "Output of npx, from lint", "1 problem")
	r.Close()
	if strings.Count(r.err.String(), "1 problem") != 1 {
		t.Errorf("the output is there twice:\n%s", r.err)
	}
}

func TestQuestionWithoutAPersonIsAnError(t *testing.T) {
	r := startPlain(false)
	if _, err := r.Ask(t.Context(), outside("Continue?")); !errors.Is(err, ErrNoTerminal) {
		t.Errorf("Ask gave %v", err)
	}
}

func TestGitHubKeepsEachTaskTogetherAndFoldsOnlyTheOnesThatWorked(t *testing.T) {
	r := startPlain(true, "lint", "test")
	// The log joins the two streams.
	r.dev.out = r.err
	r.Update(parallel(running("lint", Named)))
	r.Update(parallel(running("test", Named)))
	lint := r.Program(Program{Task: "lint", Name: outside("npx"), Kind: Named})
	test := r.Program(Program{Task: "test", Name: outside("npm"), Kind: Named})
	lint.Write(Stdout, []byte("src/cart.js\n"))
	test.Write(Stdout, []byte("suite 1\n"))
	lint.Write(Stderr, []byte("1 problem\n"))
	test.Write(Stdout, []byte("suite 2\n"))
	lint.Close(true)
	r.Update(parallel(ended("lint", Failed)))
	r.TaskError("lint", outside("error: npx failed"))
	test.Close(false)
	r.Update(parallel(ended("test", Done)))
	r.Close()
	expectInOrder(t, r.err.String(),
		"::group::Output of test suite 1 suite 2 ::endgroup::", "Output of lint src/cart.js 1 problem error: npx failed")
	if strings.Count(r.err.String(), "::group::") != 1 || strings.Count(r.err.String(), "src/cart.js") != 1 {
		t.Errorf("the failure is folded or repeated:\n%s", r.err)
	}
}

func item(t Task, text string, number int) Task {
	t.Item = Item{Text: valued(text), Number: number, Total: 2}
	return t
}

// startLoops runs two parallel tasks at the same time. Each one prints a line and runs a program for each item.
func startLoops(gitHub bool) *plainRun {
	r := startPlain(gitHub, "web", "api")
	// The log joins the two streams.
	r.dev.out = r.err
	for i, app := range []string{"site", "admin"} {
		for _, name := range []string{"web", "api"} {
			r.Update(item(parallel(running(name, Printing)), app, i+1))
			r.PrintText(Stdout, name, outside("before "+app))
		}
		for _, name := range []string{"web", "api"} {
			r.Update(item(parallel(running(name, Named)), app, i+1))
			o := r.Program(Program{Task: name, Name: outside("npm"), Kind: Named})
			o.Write(Stdout, []byte("built "+app+"\n"))
			o.Close(false)
		}
	}
	r.Update(parallel(ended("web", Done)))
	r.Update(parallel(ended("api", Done)))
	return r
}

func TestLineOfAnItemHasTheNameOfItsParallelTask(t *testing.T) {
	want := `▸ web  1 of 2
web | ▸ site  1 of 2
web | before site
▸ api  2 of 2
api | ▸ site  1 of 2
api | before site
web | built site
api | built site
web | ▸ admin  2 of 2
web | before admin
api | ▸ admin  2 of 2
api | before admin
web | built admin
api | built admin
`
	if text := startLoops(false).err.String(); text != want {
		t.Errorf("there is:\n%s", text)
	}
}

func TestGitHubKeepsTheLineOfAnItemInTheGroupOfItsTask(t *testing.T) {
	const items = "▸ site  1 of 2\nbefore site\nbuilt site\n▸ admin  2 of 2\nbefore admin\nbuilt admin\n::endgroup::\n"
	want := "▸ web  1 of 2\n▸ api  2 of 2\n::group::Output of web\n" + items + "::group::Output of api\n" + items
	if text := startLoops(true).err.String(); text != want {
		t.Errorf("there is:\n%s", text)
	}
}

func TestGitHubKeepsTheLineOfAnItemWithItsOutputAfterAFailure(t *testing.T) {
	r := startPlain(true, "web", "api")
	r.dev.out = r.err
	failing := parallel(running("web", Printing))
	failing.Failing = true
	r.Update(failing)
	for i, app := range []string{"site", "admin"} {
		r.Update(item(failing, app, i+1))
		r.PrintText(Stdout, "web", outside("clean "+app))
	}
	r.Update(parallel(ended("web", Failed)))
	r.Close()
	for _, part := range []string{"▸ site  1 of 2\nclean site\n", "▸ admin  2 of 2\nclean admin\n"} {
		if !strings.Contains(r.err.String(), part) {
			t.Errorf("%q is not together in:\n%s", part, r.err)
		}
	}
}

func TestLineOfACheckThatWorkedHasTheNameOfItsParallelTask(t *testing.T) {
	for _, gitHub := range []bool{false, true} {
		r := startPlain(gitHub, "web", "api")
		r.Update(parallel(running("web", Check)))
		ready := parallel(running("web", Named))
		ready.Step.FailedTries, ready.Step.LastTry = 1, Failure{Command: outside("curl"), Reason: outside("exit code 7")}
		r.Update(ready)
		r.Update(parallel(ended("web", Done)))
		if gitHub {
			expectInOrder(t, r.err.String(), "::group::Output of web Ready after", "::endgroup::")
		} else {
			expectInOrder(t, r.err.String(), "web | Ready after")
		}
	}
}

func TestGitHubGivesTheHiddenOutputOfAFailureOneTitle(t *testing.T) {
	r := startPlain(true, "lint", "test")
	r.Update(running("lint", Hidden))
	o := r.Program(Program{Task: "lint", Name: outside("npx"), Kind: Hidden})
	o.Write(Stderr, []byte("1 problem\n"))
	o.Close(true)
	r.Update(ended("lint", Failed))
	expectInOrder(t, r.err.String(), "Output of lint 1 problem")
	expectNone(t, r.err.String(), "Output of npx")
}

func TestAJoinedEmojiStaysWholeInTheResult(t *testing.T) {
	r := startPlain(false, "greet")
	r.Update(Task{Name: "greet", Params: []Param{{"who", valued("a 👩\u200d👧")}}, State: Done})
	r.Close()
	expectInOrder(t, r.err.String(), "greet who=\"a 👩\u200d👧\" done")
}

func TestTheEnvironmentDecidesTheWriter(t *testing.T) {
	with := func(name, value string) map[string]string {
		return map[string]string{"TERM": "xterm-256color", name: value}
	}
	for name, c := range map[string]struct {
		env             map[string]string
		plain, terminal bool
		want            kind
	}{
		"a terminal":  {with("NO_COLOR", "1"), false, true, liveKind},
		"no terminal": {with("NO_COLOR", "1"), false, false, plainKind},
		"--plain":     {with("NO_COLOR", "1"), true, true, plainKind},
		"CI":          {with("CI", "true"), false, true, plainKind},
		"TERM=dumb":   {with("TERM", "dumb"), false, true, plainKind},
		"GitHub":      {with("GITHUB_ACTIONS", "true"), false, false, gitHubKind},
	} {
		if got := kindOf(c.env, c.plain, c.terminal, "linux"); got != c.want {
			t.Errorf("%s: writer %d, want %d", name, got, c.want)
		}
	}
}
