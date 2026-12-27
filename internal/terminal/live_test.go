package terminal

import (
	"context"
	"errors"
	"fmt"
	"io"
	"regexp"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"
)

func TestLiveLineWaitsHalfASecond(t *testing.T) {
	r := startLive(t, 80, "build")
	r.Update(running("build", Hidden))
	expectNone(t, r.after(499*time.Millisecond), "build")
	expectInOrder(t, r.after(time.Millisecond), "build")
}

func TestLinesOfParallelTasksStayWholeAboveTheLiveLine(t *testing.T) {
	r := startLive(t, 80, "lint", "test-api", "check")
	r.Update(running("lint", Named))
	r.Update(running("test-api", Named))
	lint := r.Program(Program{Task: "lint", Name: outside("npx"), Kind: Named})
	api := r.Program(Program{Task: "test-api", Name: outside("npm"), Kind: Named})
	r.after(3 * time.Second)
	api.Write(Stdout, []byte("first\nsec"))
	lint.Write(Stderr, []byte("warning\n"))
	api.Write(Stdout, []byte("ond\n"))
	expectInOrder(t, r.after(0), "test-api | first", "lint | warning", "test-api | second", "lint, test-api", "0 of 3", "3s")
}

func TestFailureInParallelComesAtTheEndWithItsOutput(t *testing.T) {
	r := startLive(t, 80, "lint", "test", "check")
	r.Update(parallel(running("lint", Named)))
	r.Update(parallel(running("test", Named)))
	lint := r.Program(Program{Task: "lint", Name: outside("npx"), Kind: Named})
	test := r.Program(Program{Task: "test", Name: outside("npm"), Kind: Named})
	lint.Write(Stdout, []byte("src/cart.js\n"))
	lint.Write(Stdout, []byte("12:7 no line end"))
	lint.Close(true)
	r.TaskError("lint", outside("error: npx failed"))
	r.Update(parallel(ended("lint", Failed)))
	test.Write(Stdout, []byte("42 passed\n"))
	test.Close(false)
	r.Update(parallel(ended("test", Done)))
	r.Update(Task{Name: "check", State: Skipped})
	r.Close()
	expectInOrder(t, r.term.text(),
		"lint | src/cart.js", "lint | 12:7 no line end", "test | 42 passed",
		"Output of npx, from lint", "src/cart.js", "12:7 no line end", "error: npx failed",
		"✗ lint failed", "✓ test done", "check skipped", "Total")
	r.term.checkRestored()
}

func TestHiddenOutputAppearsOnlyAfterAFailure(t *testing.T) {
	for _, failed := range []bool{true, false} {
		r := startLive(t, 80, "images")
		r.Update(running("images", Hidden))
		o := r.Program(Program{Task: "images", Name: outside("docker"), Kind: Hidden})
		o.Write(Stderr, []byte("manifest unknown\n"))
		expectNone(t, r.after(time.Second), "manifest")
		o.Close(failed)
		if shows := strings.Contains(r.after(0), "manifest unknown"); shows != failed {
			t.Errorf("failed is %v, and the output shows is %v", failed, shows)
		}
	}
}

func TestTheReasonOfASkippedStepStaysInOneRow(t *testing.T) {
	for cols, want := range map[int]string{
		100: `✓ release done, 1 step skipped: GITHUB_REF is "refs/heads/main", not "main" 2.0s`,
		60:  `✓ release done, 1 step skipped: GITHUB_REF is "ref… 2.0s`,
		40:  `✓ release done, 1 step skipped 2.0s`,
	} {
		r := startLive(t, cols, "release")
		release := ended("release", Done)
		release.SkippedSteps.Add("GITHUB_REF", outside("refs/heads/main"), outside("main"))
		r.Update(release)
		r.Close()
		if got := squeeze(r.term.text()); got != want {
			t.Errorf("%d columns: there is %q, want %q", cols, got, want)
		}
	}
}

func TestANarrowWindowBreaksTheResultAtASpace(t *testing.T) {
	for cols := 12; cols < 50; cols++ {
		r := startLive(t, cols, "lint")
		r.Hide("first second")
		lint := ended("lint", Done)
		lint.Waited = 2 * time.Second
		lint.Params = []Param{{Name: "key", Value: valued("first second")}}
		r.Update(lint)
		r.Close()
		if got, want := squeeze(r.term.text()), `✓ lint key=*** done 2.0s, waited 2s`; got != want {
			t.Errorf("%d columns: there is %q, want %q", cols, got, want)
		}
		if slices.ContainsFunc(r.term.lines, func(line row) bool { return line.wrapped }) {
			t.Errorf("%d columns: the terminal broke a line", cols)
		}
	}
}

func TestTwentyThousandFastLinesStayWholeAndInOrder(t *testing.T) {
	for _, cols := range []int{40, 80, 120} {
		r := startLive(t, cols, "test")
		r.Update(running("test", Named))
		o := r.Program(Program{Task: "test", Name: outside("cat"), Kind: Named})
		r.after(time.Second)
		var want strings.Builder
		for i := range 20_000 {
			line := fmt.Sprintf("line %05d of a big log that does not fit on the screen\n", i)
			want.WriteString("test | " + line)
			o.Write(Stdout, []byte(line))
			if i%700 == 0 {
				r.clock.pass(frameTime)
				r.turn()
			}
		}
		o.Close(false)
		r.Update(ended("test", Done))
		r.Close()
		text, found := strings.CutPrefix(r.term.text(), want.String())
		if !found {
			t.Errorf("%d columns: the lines are not whole and in order", cols)
			continue
		}
		if rest := squeeze(text); rest != "✓ test done 2.0s" {
			t.Errorf("%d columns: after the lines there is %q", cols, rest)
		}
		r.term.checkRestored()
	}
}

func TestLongAndWideLinesStayWhole(t *testing.T) {
	long, wide := "start:"+strings.Repeat("0123456789", 200)+":end", strings.Repeat("漢字", 45)+"🥕"
	for _, cols := range []int{40, 80, 120} {
		r := startLive(t, cols, "漢字")
		r.Update(running("漢字", Named))
		o := r.Program(Program{Task: "漢字", Name: outside("cat"), Kind: Named})
		o.Write(Stdout, []byte(wide))
		r.after(time.Second)
		o.Write(Stdout, []byte("\n"+long+"\n"))
		r.after(time.Second)
		o.Close(false)
		r.Close()
		text := r.term.text()
		expectInOrder(t, text, wide, long)
		if strings.Count(text, "字 |") != 2 {
			t.Errorf("a part of the live area stayed:\n%s", text)
		}
	}
}

func TestNarrowerWindowLeavesNothingOfTheLiveLine(t *testing.T) {
	const line = "src/menu.test.tsx (9 tests) in a line that also wraps"
	r := startLive(t, 120, "lint", "test", "check")
	r.Update(running("lint", Named))
	r.Update(running("test", Named))
	r.PrintText(Stdout, "test", outside(line))
	r.after(time.Second)
	for _, cols := range []int{40, 20, 90, 33} {
		r.term.resize(cols)
		text := r.after(time.Second)
		expectInOrder(t, text, line)
		if n := strings.Count(text, "lint"); n != 1 {
			t.Errorf("%d live lines at %d columns:\n%s", n, cols, text)
		}
	}
}

func TestUnfinishedLineShowsOnceAndThenWhole(t *testing.T) {
	r := startLive(t, 80, "setup")
	r.Update(running("setup", Named))
	o := r.Program(Program{Task: "setup", Name: outside("npm"), Kind: Named})
	o.Write(Stdout, []byte("Package name: "))
	expectInOrder(t, r.after(time.Second), "setup | Package name:")
	o.Write(Stdout, []byte("dale\n"))
	o.Close(false)
	text := r.after(0)
	expectInOrder(t, text, "Package name: dale")
	if strings.Count(text, "Package name") != 1 {
		t.Errorf("the unfinished line stayed:\n%s", text)
	}
}

// ask starts a question and comes back when the question is on the screen, because the write to
// the keyboard ends only when Ask reads it.
func ask(ctx context.Context, r *liveRun) (person io.Writer, answer <-chan string, failure <-chan error) {
	keyboard, writer := io.Pipe()
	r.dev.in = keyboard
	answers, failures := make(chan string, 1), make(chan error, 1)
	go func() {
		text, err := r.Ask(ctx, outside("Delete /cache? [y/N] "))
		answers <- text
		failures <- err
	}()
	_, _ = writer.Write([]byte("y"))
	return writer, answers, failures
}

func TestQuestionHoldsTheOtherLinesUntilTheAnswer(t *testing.T) {
	r := startLive(t, 80, "clean", "test")
	r.Update(running("clean", Hidden))
	r.Update(running("test", Named))
	r.after(time.Second)
	person, answer, _ := ask(t.Context(), r)
	r.PrintText(Stdout, "test", outside("42 passed"))
	if text := squeeze(r.after(time.Second)); text != "Delete /cache? [y/N]" {
		t.Errorf("the question is not alone:\n%s", text)
	}
	if !r.term.hasEcho() {
		t.Error("the person does not see what they type")
	}
	_, _ = r.term.Write([]byte("yes\n"))
	_, _ = person.Write([]byte("es\n"))
	if got := <-answer; got != "yes" {
		t.Errorf("the answer is %q", got)
	}
	r.Close()
	expectInOrder(t, r.term.text(), "Delete /cache? [y/N] yes", "test | 42 passed")
	r.term.checkRestored()
}

func TestTheSecondQuestionDoesNotAppearAfterACtrlCInTheFirst(t *testing.T) {
	r := startLive(t, 80, "a", "b")
	ctx, interrupt := context.WithCancel(t.Context())
	_, _, first := ask(ctx, r)
	second := make(chan error, 1)
	go func() {
		_, err := r.Ask(ctx, outside("Apply b? [y/N] "))
		second <- err
	}()
	interrupt()
	for _, failure := range []<-chan error{first, second} {
		if err := <-failure; !errors.Is(err, context.Canceled) {
			t.Errorf("Ask gave %v after Ctrl-C", err)
		}
	}
	expectNone(t, r.term.text(), "Apply b?")
}

func TestFastProgramWaitsForTheAnswerAndLosesNoLine(t *testing.T) {
	r := startLive(t, 80)
	ctx, interrupt := context.WithCancel(t.Context())
	_, _, failure := ask(ctx, r)

	const lines = 100
	line := strings.Repeat("x", 1023)
	printed := make(chan bool, lines)
	go func() {
		defer close(printed)
		for range lines {
			r.PrintText(Stdout, "", outside(line))
			printed <- true
		}
	}()
	for range maxQueue / 1024 {
		<-printed
	}
	r.mu.Lock()
	queued := r.queued
	r.mu.Unlock()
	if queued > maxQueue+1024 {
		t.Errorf("%d bytes wait in the memory", queued)
	}
	interrupt()
	if err := <-failure; !errors.Is(err, context.Canceled) {
		t.Errorf("Ask gave %v after Ctrl-C", err)
	}
	for range printed {
		continue
	}
	r.Close()
	if n := strings.Count(r.term.text(), line); n != lines {
		t.Errorf("%d lines, want %d", n, lines)
	}
}

func TestProgramOwnsTheTerminalUntilItEnds(t *testing.T) {
	r := startLive(t, 80, "build", "publish")
	r.Update(running("build", Hidden))
	r.after(time.Second)
	r.Update(ended("build", Done))
	r.Update(running("publish", Direct))
	r.Suspend()
	if text := squeeze(r.term.text()); text != "▸ publish 2 of 2" {
		t.Errorf("before the program there is:\n%s", text)
	}
	r.term.checkRestored()

	before := r.term.bytes()
	r.after(5 * time.Second)
	if r.term.bytes() != before {
		t.Error("dale drew over the program")
	}
	_, _ = r.term.Write([]byte("\x1b[31m\x1b[?25lstopped in the middle"))
	r.term.setEcho(false)
	r.Resume()
	r.Error(outside("error: docker failed"))
	r.Close()
	if !strings.Contains(r.term.text(), "\nerror: docker failed") {
		t.Errorf("the error is on the line of the program:\n%s", r.term.text())
	}
	r.term.checkRestored()
}

func TestDaleSleepsWhileAProgramOwnsTheTerminalAndThenDrawsAgain(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		term := newTerminal(t, 80, 24)
		l := newLive(term.device(), time.Now)
		var turns atomic.Int32
		l.repeat(l.frames, func() {
			turns.Add(1)
			l.turn()
		})
		after := func(d time.Duration) string {
			time.Sleep(d)
			synctest.Wait()
			return term.text()
		}
		l.Start([]string{"build"})
		l.Update(Task{Name: "build", State: Running, Start: time.Now()})
		expectInOrder(t, after(1100*time.Millisecond), "build", "1s")

		l.Suspend()
		before := turns.Load()
		expectNone(t, after(time.Minute), "build")
		if n := turns.Load() - before; n > 0 {
			t.Errorf("dale woke up %d times with nothing to draw", n)
		}

		l.Resume()
		expectNone(t, after(showDelay-frameTime), "build")
		expectInOrder(t, after(2*frameTime), "build", "1m 1s")
		expectInOrder(t, after(time.Second), "build", "1m 2s")
		term.resize(40)
		if text := after(time.Second); strings.Count(text, "build") != 1 {
			t.Errorf("there is not one live line after a new window size:\n%s", text)
		}
		l.Close()
	})
}

func TestQuestionStartsOnACleanLineAfterAProgram(t *testing.T) {
	r := startLive(t, 80, "build")
	r.dev.in = strings.NewReader("y\n")
	r.Suspend()
	_, _ = r.term.Write([]byte("one\ntwo\nthree\x1b[31m\x1b[?25l\x1b[2A"))
	if _, err := r.Ask(t.Context(), outside("Deletes "+rewriter+"\nContinue? ")); err != nil {
		t.Error(err)
	}
	text := r.term.text()
	expectInOrder(t, text, "\nDeletes v1", "Just a check", "Continue?")
	expectNone(t, text, "two", "three")
	r.Resume()
	r.Close()
}

func TestEachItemOfADirectRunIsAnnouncedOnce(t *testing.T) {
	r := startLive(t, 80, "build-web")
	for i, item := range []string{"site", " admin"} {
		task := running("build-web", Direct)
		task.Item = Item{Text: valued(item), Number: i + 1, Total: 2}
		r.Update(task)
		r.Update(task)
	}
	r.Update(ended("build-web", Done))
	r.Close()
	text := r.term.text()
	expectInOrder(t, text, "▸ site 1 of 2", `▸ " admin" 2 of 2`)
	if strings.Count(text, "▸") != 2 {
		t.Errorf("an item is there twice:\n%s", text)
	}
}

func TestLineOfAnItemComesBeforeAPrintAndNotInAParallelTask(t *testing.T) {
	for _, isParallel := range []bool{false, true} {
		r := startLive(t, 80, "build", "publish")
		task := running("publish", Printing)
		task.Item, task.Parallel = Item{Text: valued("site"), Number: 1, Total: 2}, isParallel
		r.Update(task)
		r.PrintText(Stdout, "", outside("before site"))
		text := r.after(0)
		if isParallel {
			expectNone(t, text, "▸")
		} else {
			expectInOrder(t, text, "▸ publish 1 of 2", "▸ site 1 of 2", "before site")
		}
		r.Close()
	}
}

func TestOutputOfAProgramInAFileHasNoCodeOfDale(t *testing.T) {
	var file strings.Builder
	r := startLive(t, 80, "test")
	r.dev.out, r.dev.outTerminal = &file, false
	r.Update(running("test", Named))
	r.after(time.Second)
	r.PrintText(Stdout, "test", outside("42 passed"))
	r.PrintText(Stderr, "test", outside("a warning"))
	r.Close()
	if file.String() != "test | 42 passed\n" {
		t.Errorf("the file has %q", file.String())
	}
	expectInOrder(t, r.term.text(), "a warning")
	expectNone(t, r.term.text(), "42 passed")
}

func TestVersionHasTheLogoOnlyForAPersonWhoCanSeeIt(t *testing.T) {
	for name, c := range map[string]struct {
		cols   int
		change func(*device)
		logo   bool
	}{
		"a terminal":      {80, func(*device) {}, true},
		"a script":        {80, func(d *device) { d.outTerminal = false }, false},
		"without color":   {80, func(d *device) { d.color = false }, false},
		"without UTF-8":   {80, func(d *device) { d.ascii = true }, false},
		"a narrow window": {40, func(*device) {}, false},
	} {
		t.Run(name, func(t *testing.T) {
			var out strings.Builder
			r := startLive(t, c.cols)
			r.dev.out = &out
			c.change(&r.dev)
			r.Version("dale 0.1.0")
			r.Close()
			if c.logo && (!strings.Contains(out.String(), "█") || !strings.Contains(out.String(), "dale 0.1.0")) {
				t.Errorf("got %q, want the logo and the version", out.String())
			}
			if !c.logo && out.String() != "dale 0.1.0\n" {
				t.Errorf("got %q, want only the version", out.String())
			}
		})
	}
}

func TestNoColorRemovesOnlyTheColor(t *testing.T) {
	color := regexp.MustCompile(`\x1b\[[0-9;:]*m`)
	for _, colored := range []bool{true, false} {
		r := startLive(t, 80, "lint", "test")
		r.dev.color = colored
		r.Update(running("lint", Hidden))
		expectInOrder(t, r.after(time.Second), "lint")
		r.Error(outside("error: bad"))
		r.Close()
		if raw := r.term.bytes(); color.MatchString(raw) != colored {
			t.Errorf("color is %v, and the bytes are %q", colored, raw)
		}
	}
}

func TestTheCursorComesBackAlsoWhenAWorkThatHangsHoldsTheScreen(t *testing.T) {
	r := startLive(t, 80, "a")
	r.Update(running("a", Hidden))
	r.after(time.Second)
	if !r.term.hidden {
		t.Fatal("the live line does not hide the cursor, so this test proves nothing")
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	codes := make(chan string, 1)
	go func() { codes <- r.Repair() }()
	select {
	case text := <-codes:
		_, _ = r.term.Write([]byte(text))
		if r.term.hidden {
			t.Error("the cursor is hidden")
		}
	case <-time.After(10 * time.Second):
		t.Fatal("Repair waits for the lock of the screen")
	}
}
