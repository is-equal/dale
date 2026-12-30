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

	"github.com/is-equal/dale/internal/engine/schedule"
)

func TestPlainTextHasNoControlCodeAndKeepsTheStreamsApart(t *testing.T) {
	r := startPlain("build", "publish")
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
	r := startPlain("setup", "migrate", "build", "publish")
	r.Update(ended("setup", Done))
	r.Update(ended("migrate", Skipped))
	r.Update(running("build", Hidden))
	r.Update(running("publish", Hidden))
	if text := r.err.String(); text != "▸ build  2 of 4\n▸ publish  3 of 4\n" {
		t.Errorf("there is:\n%s", text)
	}
}

func TestSilentStepSaysEvery30SecondsThatItRuns(t *testing.T) {
	r := startPlain("images")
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

func TestNoLineOfASilentStepComesFromTheTimeOfAQuestion(t *testing.T) {
	r := startPlain("images", "publish")
	r.Update(running("images", Hidden))
	keyboard, person := io.Pipe()
	r.dev.asks, r.dev.in = true, keyboard
	answered := make(chan error, 1)
	go func() {
		_, err := r.Ask(t.Context(), outside("Continue? "))
		answered <- err
	}()
	_, _ = person.Write([]byte("y")) // it ends when Ask reads it
	for range 600 {
		r.clock.pass(time.Second)
		r.turn()
	}
	_, _ = person.Write([]byte("\n"))
	if err := <-answered; err != nil {
		t.Fatal(err)
	}
	expectNone(t, r.err.String(), "still running")
	r.turn()
	expectInOrder(t, r.err.String(), "Continue?", "still running, 10m")
}

func TestATaskThatWaitsForItsNeedsHasItsHeaderAgainAndCountsOnce(t *testing.T) {
	r := startPlain("build", "release")
	r.Update(running("release", Printing))
	r.Update(Task{Name: "release"})
	r.Update(running("build", Direct))
	r.Update(ended("build", Done))
	r.Update(running("release", Direct))
	r.Update(running("release", Direct))
	if text := r.err.String(); text != "▸ release  1 of 2\n▸ build  2 of 2\n▸ release  1 of 2\n" {
		t.Errorf("there is:\n%s", text)
	}
}

func TestEachTaskKeepsOneNumberOfTheCounterInTheOrderItBegan(t *testing.T) {
	r := startPlain("a", "b", "c", "d", "all")
	r.Update(parallel(running("c", Printing)))
	r.Update(parallel(Task{Name: "c"}))
	r.Update(running("a", Direct))
	r.Update(ended("a", Done))
	r.Update(parallel(running("d", Printing)))
	r.Update(parallel(running("b", Printing)))
	r.Update(parallel(ended("b", Done)))
	r.Update(parallel(running("c", Printing)))
	want := "▸ c  1 of 5\n▸ a  2 of 5\n▸ d  3 of 5\n▸ b  4 of 5\n▸ c  1 of 5\n"
	if text := r.err.String(); text != want {
		t.Errorf("there is:\n%s\nwant:\n%s", text, want)
	}
}

func TestATaskThatFailsBeforeItShowsAnythingHasItsHeaderOnlyIfItsOnExitShowsSomething(t *testing.T) {
	r := startPlain("a", "b", "c")
	fails := parallel(running("a", Hidden))
	fails.Failing, fails.OthersContinue = true, true
	r.Update(fails)
	if text := r.err.String(); text != "a failed, the other tasks continue\n" {
		t.Errorf("there is:\n%s", text)
	}
	fails.Step.Kind = Printing
	r.Update(fails)
	expectInOrder(t, r.err.String(), "a failed", "▸ a  1 of 3")
}

func TestAWaitWhoseReasonChangesSaysTheNewOneOnlyAfter30Seconds(t *testing.T) {
	r := startPlain("build")
	for range 20 {
		for _, kind := range []schedule.Kind{schedule.WaitTurn, schedule.WaitPressure} {
			r.Update(Task{Name: "build", Wait: Wait{Since: noon, Reason: schedule.Reason{Kind: kind, Holder: schedule.Holder{Task: "lint"}}}})
			r.clock.pass(time.Second)
			r.turn()
		}
	}
	if text := r.err.String(); strings.Count(text, "\n") != 2 || !strings.HasPrefix(text, "waiting: lint goes first") {
		t.Errorf("40 s of one wait gave other lines than one at the start and one after 30 s:\n%s", text)
	}
	r.Update(Task{Name: "build", Wait: Wait{Since: r.clock.Now(), Reason: schedule.Reason{Kind: schedule.WaitPressure}}})
	if text := r.err.String(); strings.Count(text, "\n") != 3 {
		t.Errorf("a new wait did not say its start:\n%s", text)
	}
}

func TestWaitSaysItsReasonAtTheStartAndEvery30Seconds(t *testing.T) {
	r := startPlain("migrate")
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
	r := startPlain("test")
	r.Update(ended("test", Failed))
	r.Error(outside("error: npm failed"))
	r.Error(outside("On exit: done"))
	r.Close()
	if text := r.err.String(); text != "error: npm failed\n\nOn exit: done\n" {
		t.Errorf("there is:\n%s", text)
	}
}

func TestKeyTypedBeforeTheQuestionIsNoAnswer(t *testing.T) {
	r := startPlain("publish")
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

type readFunc func([]byte) (int, error)

func (read readFunc) Read(b []byte) (int, error) { return read(b) }

func TestAQuestionInPlainTextComesBackAfterACtrlZ(t *testing.T) {
	r := startPlain("publish")
	keys, paused := strings.NewReader("y\n"), false
	r.dev.asks, r.dev.in = true, readFunc(func(b []byte) (int, error) {
		if !paused {
			paused = true
			r.Suspend()
			r.Resume()
		}
		return keys.Read(b)
	})
	if answer, err := r.Ask(t.Context(), outside("Continue? ")); answer != "y" || err != nil {
		t.Errorf("Ask gave %q, %v", answer, err)
	}
	if n := strings.Count(r.err.String(), "Continue? "); n != 2 {
		t.Errorf("the question is there %d times:\n%s", n, r.err.String())
	}
}

const rewriter = "v1\x1b[2K\x1b[1A\x1b[8m\x1b]0;\u202e\rJust a check"

func TestValueCannotRewriteTheTextOfDale(t *testing.T) {
	r := startPlain("a", rewriter)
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
		p := newPlain(dev, (&clock{now: noon}).Now)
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
	r := startPlain("test", "lint")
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
	r, log := startPlain("lint", "test"), &writes{}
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
	r := startPlain("lint", "test")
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

// startMany gives a screen where each of the parallel tasks wrote a line.
func startMany(count int) *plainRun {
	names := make([]string, count)
	for i := range names {
		names[i] = fmt.Sprintf("task-%d", i)
	}
	r := startPlain(names...)
	for _, name := range names {
		r.Update(parallel(running(name, Named)))
		r.PrintText(Stdout, name, outside("line"))
	}
	return r
}

func TestTheCostOfAWriteDoesNotFollowTheNumberOfTasks(t *testing.T) {
	cost := func(count int) float64 {
		r := startMany(count)
		r.dev.out = io.Discard
		return testing.AllocsPerRun(100, func() { r.PrintText(Stdout, "task-1", outside("line")) })
	}
	if few, many := cost(2), cost(200); many > 2*few {
		t.Errorf("a write makes %v allocations with 200 tasks, and %v with 2", many, few)
	}
}

func TestTheNamesInFrontOfTheLinesAlignAgainAfterASecretHidesAPartOfTheLongestOne(t *testing.T) {
	r := startPlain("lint", "build app=s3cret-tok3n")
	r.PrintText(Stdout, "build app=s3cret-tok3n", outside("one"))
	r.PrintText(Stdout, "lint", outside("two"))
	r.Hide("s3cret-tok3n")
	r.PrintText(Stdout, "lint", outside("three"))
	want := "build app=s3cret-tok3n | one\nlint                   | two\nlint          | three\n"
	if text := r.out.String(); text != want {
		t.Errorf("there is:\n%s\nwant:\n%s", text, want)
	}
}

func TestTheMemoryDoesNotGrowWithTheOutput(t *testing.T) {
	r := startPlain("dev")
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
	r := startPlain("build")
	reader, writer := io.Pipe()
	r.dev.err = writer
	reader.Close()
	if err := r.Raw(Stderr, false)([]byte("line\n")); !errors.Is(err, io.ErrClosedPipe) {
		t.Errorf("the write gave %v", err)
	}
}

func TestTheEndHasTheLastLinesOfALongFailureAndTheWholeIsAbove(t *testing.T) {
	for name, kind := range map[string]StepKind{"named": Named, "hidden": Hidden} {
		r := startPlain("lint", "test")
		r.dev.out = r.err
		r.Update(parallel(running("lint", kind)))
		o := r.Program(Program{Task: "lint", Name: outside("npx"), Kind: kind})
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
	r := startPlain("lint", "test")
	r.dev.out = r.err
	r.Update(parallel(running("lint", Hidden)))
	o := r.Program(Program{Task: "lint", Name: outside("npx"), Kind: Hidden})
	o.Write(Stdout, []byte("1 problem\n"))
	o.Close(true)
	r.Handling("lint", 0)
	expectInOrder(t, r.err.String(), "Output of npx, from lint", "1 problem")
	r.Handled("lint", 0, 1)
	r.Close()
	if strings.Count(r.err.String(), "1 problem") != 1 {
		t.Errorf("the output is there twice:\n%s", r.err)
	}
}

func TestQuestionWithoutAPersonIsAnError(t *testing.T) {
	r := startPlain()
	if _, err := r.Ask(t.Context(), outside("Continue?")); !errors.Is(err, ErrNoTerminal) {
		t.Errorf("Ask gave %v", err)
	}
}

func item(t Task, text string, number int) Task {
	t.Item = Item{Text: valued(text), Number: number, Total: 2}
	return t
}

// startLoops runs two parallel tasks at the same time. Each one prints a line and runs a program for each item.
func startLoops() *plainRun {
	r := startPlain("web", "api")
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
	if text := startLoops().err.String(); text != want {
		t.Errorf("there is:\n%s", text)
	}
}

func TestLineOfACheckThatWorkedHasTheNameOfItsParallelTask(t *testing.T) {
	r := startPlain("web", "api")
	r.Update(parallel(running("web", Check)))
	ready := parallel(running("web", Named))
	ready.Step.FailedTries, ready.Step.LastTry = 1, Failure{Command: outside("curl"), Reason: outside("exit code 7")}
	r.Update(ready)
	r.Update(parallel(ended("web", Done)))
	expectInOrder(t, r.err.String(), "web | Ready after")
}

func TestOnGitHubALineWithACommandOfItsLogHasNoNameInFront(t *testing.T) {
	for _, gitHub := range []bool{false, true} {
		r := startPlain("lint", "test")
		r.dev.gitHub = gitHub
		r.Update(parallel(running("lint", Named)))
		o := r.Program(Program{Task: "lint", Name: outside("npx"), Kind: Named})
		o.Write(Stdout, []byte("::add-mask::word\na::b\n"))
		o.Close(false)
		want := "lint | ::add-mask::word\nlint | a::b\n"
		if gitHub {
			want = "::add-mask::word\nlint | a::b\n"
		}
		if r.out.String() != want {
			t.Errorf("GitHub %v: there is %q", gitHub, r.out)
		}
	}
}

// readByGitHub gives the commands of a log as the runner of GitHub finds them. It reads a line up to a \r too, drops the
// blanks before ::, and looks for ##[ anywhere.
// https://github.com/actions/runner/blob/main/src/Runner.Common/ActionCommand.cs
func readByGitHub(log string) []string {
	var found []string
	for _, line := range strings.FieldsFunc(log, func(r rune) bool { return r == '\n' || r == '\r' }) {
		if line = strings.TrimSpace(line); strings.HasPrefix(line, "::") {
			found = append(found, line)
		} else if i := strings.Index(line, "##["); i >= 0 {
			found = append(found, line[i:])
		}
	}
	return found
}

// Two equal annotations of one error look like two errors. A mask twice hides the same word, and its line shows the word
// if GitHub reads the copy as a text before the mask.
func TestOnGitHubTheCopyOfAnOutputRepeatsNoCommandButAMask(t *testing.T) {
	for said, times := range map[string]int{
		"::error file=a.js::bad":  1,
		"\u00a0::error::bad":      1,
		"10%\r::error::bad":       1,
		"bad ##[error]bad":        1,
		"::stop-commands::a1b2c3": 1,
		"::add-mask::word":        2,
		"::Add-Mask::word":        2,
		"see ##[add-mask]word":    2,
	} {
		r := startPlain("lint", "test")
		r.dev.gitHub, r.dev.out = true, r.err
		r.Update(parallel(running("lint", Hidden)))
		write(r, "lint", Hidden, said+"\nend of it\n").Close(true)
		r.Handling("lint", 0)
		r.TaskError("lint", outside("error: npx failed"))
		r.Close()
		if got := readByGitHub(r.err.String()); len(got) != times {
			t.Errorf("%q: GitHub reads %q, want %d", said, got, times)
		}
		if strings.Count(r.err.String(), "end of it") != 2 {
			t.Errorf("%q: there is no copy:\n%s", said, r.err)
		}
	}
}

func TestAJoinedEmojiStaysWholeInTheResult(t *testing.T) {
	r := startPlain("greet")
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
	} {
		if got := kindOf(c.env, c.plain, c.terminal, "linux"); got != c.want {
			t.Errorf("%s: writer %d, want %d", name, got, c.want)
		}
	}
}
