package screen

import (
	"context"
	"errors"
	"strings"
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
	r.Print(Stdout, "", "Published")
	r.Error("error: \x1b[1mbad\x1b[m")
	publish := ended("publish", Failed)
	publish.Params = []Param{{"tag", "a b"}, {"tag", "c"}, {"token", "${token}"}}
	r.Update(publish)
	r.Close()
	if r.out.String() != "Published\n" {
		t.Errorf("stdout is %q", r.out)
	}
	expectInOrder(t, r.err.String(), "build 1 of 2", "publish 2 of 2", "error: bad",
		"build done 2.0s", `publish tag="a b" tag=c token=${token} failed 2.0s`)
	expectNone(t, r.err.String(), "\x1b", "\r")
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

func TestTaskThatFailedAloneShowsOnlyItsError(t *testing.T) {
	r := startPlain(false, "test")
	r.Update(running("test", Direct))
	r.Update(ended("test", Failed))
	r.Error("error: npm failed")
	r.Close()
	if text := strings.TrimSpace(r.err.String()); text != "error: npm failed" {
		t.Errorf("there is more than the error:\n%s", text)
	}
}

func TestQuestionWithoutAPersonIsAnError(t *testing.T) {
	r := startPlain(false)
	if _, err := r.Ask(context.Background(), "Continue?"); !errors.Is(err, ErrNoTerminal) {
		t.Errorf("Ask gave %v", err)
	}
}

func TestGitHubKeepsEachTaskTogetherAndFoldsOnlyTheOnesThatWorked(t *testing.T) {
	r := startPlain(true, "lint", "test")
	// The log joins the two streams.
	r.dev.out = r.err
	r.Update(running("lint", Named))
	r.Update(running("test", Named))
	lint := r.Program(Program{Task: "lint", Name: "npx", Kind: Named})
	test := r.Program(Program{Task: "test", Name: "npm", Kind: Named})
	lint.Write(Stdout, []byte("src/cart.js\n"))
	test.Write(Stdout, []byte("suite 1\n"))
	lint.Write(Stderr, []byte("1 problem\n"))
	test.Write(Stdout, []byte("suite 2\n"))
	test.Close(false)
	r.Update(ended("test", Done))
	lint.Close(true)
	r.Update(ended("lint", Failed))
	r.Error("error: npx failed")
	r.Close()
	expectInOrder(t, r.err.String(),
		"::group::Output of test suite 1 suite 2 ::endgroup::", "Output of lint src/cart.js 1 problem error: npx failed")
	if strings.Count(r.err.String(), "::group::") != 1 || strings.Count(r.err.String(), "src/cart.js") != 1 {
		t.Errorf("the failure is folded or repeated:\n%s", r.err)
	}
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
