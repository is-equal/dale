package terminal

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/x/ansi"

	"github.com/is-equal/dale/internal/engine/schedule"
)

func lineText(cols int, tasks ...Task) string {
	p := plan{start: noon, tasks: tasks}
	return ansi.Strip(string(joined(newLook(&secrets{}, false, true, cols).rows(p, noon.Add(7*time.Second)), "\n")))
}

func TestNarrowLineDropsTheBarThenTheCounterThenTheNames(t *testing.T) {
	for _, c := range []struct {
		cols    int
		has     []string
		missing []string
	}{
		{80, []string{"lint, test-api, test-web", "0 of 4", "─", "7s"}, nil},
		{50, []string{"lint, test-api, test-web", "0 of 4", "7s"}, []string{"─"}},
		{40, []string{"lint, test-api, test-web", "7s"}, []string{"─", "0 of 4"}},
		{24, []string{"lint, test-api +1", "7s"}, []string{"─", "0 of 4"}},
	} {
		text := lineText(c.cols, running("lint", Named), running("test-api", Named), running("test-web", Named), Task{Name: "check"})
		expectInOrder(t, text, c.has...)
		expectNone(t, text, c.missing...)
	}
}

func TestBarNeedsAKnownTotal(t *testing.T) {
	item := running("install", Hidden)
	item.Item = Item{Text: valued("docs"), Number: 3, Total: 5}
	ready := running("start", Check)
	ready.Step.Limit = time.Minute
	expectInOrder(t, lineText(80, item), "install docs", "3 of 5", "━", "7s")
	expectInOrder(t, lineText(80, ready), "start", "━", "7s of 1m")
	expectNone(t, lineText(80, running("build", Hidden)), "━", "─")
}

func TestBarFillsWithTheDonePartOfTheTotal(t *testing.T) {
	for done, want := range map[float64]shown{0: "[------------]", 1: "[####--------]", 3: "[############]", 4: "[############]"} {
		if bar := newLook(&secrets{}, true, false, 60).bar(done, 3); bar != want {
			t.Errorf("%v of 3: %s, want %s", done, bar, want)
		}
	}
}

func TestFailedTaskStaysInTheLineDuringItsOnExit(t *testing.T) {
	failing := running("test-api", Hidden)
	failing.Failing = true
	expectInOrder(t, lineText(80, failing, running("test-web", Named)), "✗ test-api failed", "test-web")
}

func TestTaskThatWaitsSaysWhatItWaitsFor(t *testing.T) {
	const gb = 1 << 30
	memory := schedule.Reason{Kind: schedule.WaitMemory, Needed: gb * 15 / 10, Free: gb * 39 / 10, Missing: gb, Kept: gb * 16 / 10,
		Holder: schedule.Holder{Task: "build", Memory: gb * 42 / 10}}
	elsewhere := memory
	elsewhere.Missing, elsewhere.Free, elsewhere.Holder.Elsewhere = 0, gb*19/10, true
	// To the nearest digit, 1.4 and 1.6 fit in 3.1.
	close := schedule.Reason{Kind: schedule.WaitMemory, Needed: gb * 144 / 100, Free: gb * 306 / 100, Kept: gb * 164 / 100}
	cpu := schedule.Reason{Kind: schedule.WaitCPU, CPU: 1.02, Busy: 7.04, Cores: 8, Holder: schedule.Holder{Task: "test-web", CPU: 2.5}}
	for want, wait := range map[string]Wait{
		"test-api waiting for memory: needs 1.5 GB, 3.9 GB free (1.6 GB for the system, 1 GB for running tasks)":                     {Reason: memory},
		"test-api waiting for memory: needs 1.5 GB, 1.9 GB free (1.6 GB for the system), build is using 4.2 GB, in another terminal": {Reason: elsewhere},
		"test-api waiting for memory: needs 1.5 GB, 3 GB free (1.7 GB for the system)":                                               {Reason: close},
		"test-api waiting for cpu: needs 1.1 of 8 cores, 7.1 are taken":                                                              {Reason: cpu},
		"test-api waiting for cpu: dale runs one task for each core":                                                                 {Reason: schedule.Reason{Kind: schedule.WaitCPU}},
		"waiting: first run of test-api, starting a few at a time":                                                                   {Reason: schedule.Reason{Kind: schedule.WaitFirstRun}},
	} {
		wait.Since = noon
		expectInOrder(t, lineText(140, running("lint", Named), Task{Name: "test-api", Wait: wait}), "lint", want)
	}
}

func TestNoRowIsWiderThanTheTerminalOrHigherThanTheScreen(t *testing.T) {
	wide := running(strings.Repeat("漢字", 30), Hidden)
	wide.Item = Item{Text: valued("東京 大阪"), Number: 1, Total: 1}
	tasks := []Task{wide, running("🥕", Check), running("dev", Serving)}
	for i := range 9 {
		tasks = append(tasks, Task{Name: fmt.Sprint("task-", i), Wait: Wait{Since: noon}})
	}
	for _, some := range [][]Task{tasks, tasks[:1], tasks[1:2], tasks[2:3], tasks[3:]} {
		for _, cols := range []int{2, 10, 40, 80, 120} {
			l := newLook(&secrets{}, false, true, cols)
			rows := l.fewer(l.rows(plan{start: noon, tasks: some}, noon.Add(75*time.Minute)), 3)
			if len(rows) > 3 {
				t.Errorf("%d rows, want 3 at most", len(rows))
			}
			for _, row := range rows {
				if w := widthOf(row); w >= cols {
					t.Errorf("a row of %d in %d columns: %q", w, cols, ansi.Strip(string(row)))
				}
			}
		}
	}
}

func TestTerminalWithoutUTF8GetsOnlyASCII(t *testing.T) {
	p := plan{start: noon, end: noon.Add(time.Second), tasks: []Task{
		running("lint", Hidden), ended("test", Failed), ended("build", Done), {Name: "check", State: Skipped},
	}}
	l := newLook(&secrets{}, true, true, 80)
	text := string(joined(append(l.rows(p, p.end), l.summary(p)...), "\n") + l.header("lint", ""))
	if strings.ContainsFunc(text, func(r rune) bool { return r > 0x7e }) {
		t.Errorf("not ASCII:\n%s", ansi.Strip(text))
	}
}
