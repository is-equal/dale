//go:build unix

package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"
)

// startInto runs dale with a file as its standard output, and closes the file here.
func (s *stage) startInto(out *os.File, args ...string) *startedDale {
	s.t.Helper()
	defer out.Close()
	c := &startedDale{cmd: exec.CommandContext(s.t.Context(), s.program, args...), ended: make(chan struct{})}
	c.cmd.Dir, c.cmd.Env, c.cmd.Stdout, c.cmd.Stderr = s.folder, s.env, out, &c.errs
	if s.joined {
		c.cmd.Stderr = out
	}
	if err := c.cmd.Start(); err != nil {
		s.t.Fatal(err)
	}
	go func() {
		c.result = c.cmd.Wait()
		close(c.ended)
	}()
	return c
}

// withoutReader gives a pipe whose reader ended, as in dale t | head -1.
func withoutReader(t *testing.T) *os.File {
	t.Helper()
	reader, writer, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	reader.Close()
	return writer
}

const cleans = "  on exit {\n    run act cleans\n    run act cleans more\n  }\n"

// 141 tells a script that some steps did not run. It is not shown as an error, because the reader chose to stop.
func TestACallThatItsReaderCutsGives141WithoutAnError(t *testing.T) {
	answers := map[string]func(*running){
		"writes": gives(0, "text\n"), "writes waits": gives(0, "text\n"), "cleans": gives(0, "text\n"), "cleans more": gives(0, ""),
	}
	for name, file := range map[string]string{
		"the program writes itself": "task t {\n" + cleans + "  run act writes\n  run act never\n}\n",
		"dale writes":               "task t {\n" + cleans + "  print \"text\"\n  run act endless\n}\n",
		"dale writes for a program": "task t {\n  needs parallel {\n    a\n    b\n  }\n}\ntask a {\n" + cleans + "  run act writes waits\n}\ntask b {\n  run act endless\n}\n",
	} {
		t.Run(name+", both outputs", func(t *testing.T) {
			s := newStage(t, file)
			s.joined = true
			c := s.startInto(withoutReader(t), "t")
			order := s.answer(c, answers)
			s.expect(c, 141)
			if !slices.Contains(order, "cleans more") || slices.Contains(order, "never") {
				t.Errorf("the programs ran as %q", order)
			}
		})
		t.Run(name, func(t *testing.T) {
			s := newStage(t, file)
			c := s.startInto(withoutReader(t), "t")
			order := s.answer(c, answers)
			output := s.expect(c, 141)
			expectText(t, output, ", by a closed output")
			if strings.Contains(output, "error") {
				t.Errorf("the call shows an error:\n%s", output)
			}
			if !slices.Contains(order, "cleans more") || slices.Contains(order, "never") {
				t.Errorf("the programs ran as %q:\n%s", order, output)
			}
		})
	}
}

func TestACallThatRunsNoTaskKeepsItsCodeWhenItsReaderWentAway(t *testing.T) {
	s := newStage(t, "task t {\n  print \"text\"\n}\n")
	s.joined = true
	for words, code := range map[string]int{"--help": 0, "--version": 0, "--check": 0, "t --dry-run": 0, "t --help": 0, "wrong": 2} {
		t.Run(words, func(t *testing.T) {
			s.expect(s.startInto(withoutReader(t), strings.Fields(words)...), code)
		})
	}
}

func TestAnOnExitRunsToItsEndWhenNobodyReadsBothOutputs(t *testing.T) {
	s := newStage(t, "task t {\n  on exit {\n    run act cleans waits\n    run act cleans more\n  }\n  run act writes\n}\n")
	s.joined = true
	c := s.startInto(withoutReader(t), "t")
	order := s.answer(c, map[string]func(*running){
		"writes": gives(0, "text\n"), "cleans more": gives(0, "text\n"),
		"cleans waits": func(r *running) {
			r.end(0, "text\n")
			time.Sleep(200 * time.Millisecond) // a program that dale stops does not live so long
			r.conn.Close()
		},
	})
	s.expect(c, 141)
	expectOrder(t, order, "writes", "cleans waits", "cleans more")
}

func TestAStepThatDidNotRunBecauseTheReaderWentAwayGives141EachTime(t *testing.T) {
	s := newStage(t, "task t {\n  print \"report\"\n  run act never\n}\n\ntask first {\n  needs says\n  run act never\n}\n\ntask says {\n  print \"report\"\n}\n")
	for _, task := range []string{"t", "first"} {
		for range 40 {
			c := s.startInto(withoutReader(t), task)
			order := s.answer(c, nil)
			s.expect(c, 141)
			expectOrder(t, order)
		}
	}
}

func TestATaskThatDidAllItsStepsGives0AlsoWithoutAReader(t *testing.T) {
	for name, steps := range map[string]string{
		"nothing is written":      "  run act work\n",
		"only the on exit writes": "  on exit {\n    print \"text\"\n    run act cleans\n  }\n  run act work\n",
	} {
		t.Run(name, func(t *testing.T) {
			s := newStage(t, "task t {\n"+steps+"}\n")
			c := s.startInto(withoutReader(t), "t")
			s.answer(c, map[string]func(*running){"work": gives(0, ""), "cleans": gives(0, "")})
			expectText(t, s.expect(c, 0), "t   done")
		})
	}
}

// All the steps ended before the reader was missed, so only the cleanup that did not end tells that the call was cut.
func TestAnOnExitThatThreeCtrlCCutIsNoSuccessWithoutAReader(t *testing.T) {
	s := newStage(t, "task t {\n  on exit {\n    print \"text\"\n    run act stubborn\n    run act never\n  }\n  run act work\n}\n")
	c := s.startInto(withoutReader(t), "t")
	s.next().end(0, "")
	cleanup := s.next()
	for range 3 {
		if err := c.cmd.Process.Signal(os.Interrupt); err != nil {
			t.Fatal(err)
		}
		// Two equal signals that wait at the same time become one.
		time.Sleep(100 * time.Millisecond)
	}
	expectText(t, s.expect(c, 141), "On exit: stopped")
	expectOrder(t, []string{cleanup.words}, "stubborn")
	if len(s.began) > 0 {
		t.Errorf("%s began after the three Ctrl-C", s.next().words)
	}
}

func TestARealFailureKeepsItsCodeWhenTheReaderWentAway(t *testing.T) {
	for name, one := range map[string]struct {
		file    string
		answers map[string]func(*running)
		want    int
	}{
		"the program": {"task t {\n  run act\n}\n", map[string]func(*running){"": gives(3, "")}, 3},
		"on exit": {
			"task t {\n  on exit {\n    run act cleans\n  }\n  run act writes\n}\n",
			map[string]func(*running){"writes": gives(0, "text\n"), "cleans": gives(4, "")}, 4,
		},
		"a task before": {
			"task t {\n  needs parallel {\n    a\n    b\n  }\n}\ntask a {\n  on exit {\n    print \"text\"\n  }\n  fail \"no\"\n}\ntask b {\n  run act endless\n}\n",
			nil, 1,
		},
	} {
		t.Run(name, func(t *testing.T) {
			s := newStage(t, one.file)
			c := s.startInto(withoutReader(t), "t")
			s.answer(c, one.answers)
			expectText(t, s.expect(c, one.want), "error")
		})
	}
}

// The live lines of a terminal wait for the next frame, and the next program does not wait for it.
func TestAProgramInATerminalStartsOnlyAfterTheTextBeforeItIsWritten(t *testing.T) {
	for _, step := range []string{"run act never", "quiet run act never", "x = run act never\n  print x", "# the last step"} {
		s := newStage(t, "task t {\n  print \"text\"\n  "+step+"\n}\n")
		var err error
		if s.redirected, err = os.Open(filepath.Join(s.folder, "tasks.dale")); err != nil {
			t.Fatal(err)
		}
		c, _ := s.startInTerminal("t")
		order := s.answer(c, map[string]func(*running){"never": gives(0, "")})
		expectText(t, s.expect(c, 1), ", by a failed write")
		s.redirected.Close()
		expectOrder(t, order)
	}
}

// A file that is open only to read refuses each write, as a full disk does.
func TestAnOutputThatCannotBeWrittenIsAnErrorAndStopsTheCall(t *testing.T) {
	s := newStage(t, "task t {\n  print \"1.2.3\"\n  run act endless\n}\n\ntask short {\n  print \"1.2.3\"\n}\n")
	for _, word := range []string{"t", "short", "--help", "--version"} {
		out, err := os.Open(filepath.Join(s.folder, "tasks.dale"))
		if err != nil {
			t.Fatal(err)
		}
		c := s.startInto(out, word)
		s.answer(c, nil)
		output := s.expect(c, 1)
		if strings.Count(output, "error: the standard output cannot be written\n  Cause: bad file descriptor\n") != 1 {
			t.Errorf("dale %s does not say it once:\n%s", word, output)
		}
	}
}

// script writes a file that /bin/sh runs, because an act does not choose what it does with a signal.
func (s *stage) script(name, text string) {
	s.t.Helper()
	if err := os.WriteFile(filepath.Join(s.folder, name), []byte(text), 0o600); err != nil {
		s.t.Fatal(err)
	}
}

func (s *stage) has(file string) bool {
	_, err := os.Stat(filepath.Join(s.folder, file))
	return err == nil
}

// cleansSlowly gives a program that writes until SIGTERM and then needs time to clean. A signal to the group also ends
// the /bin/sleep of the loop, and not the one of the cleaning.
func cleansSlowly(write string) string {
	return "trap 'asked=yes' TERM\n" + write + "\nwhile [ -z \"$asked\" ]; do echo line; /bin/sleep 0.05; done\n/bin/sleep 0.5\necho cleaned > cleaned\n"
}

const neverStops = "trap '' TERM\n/usr/bin/head -c 17000000 /dev/zero\nwhile :; do echo line; done\n"

func TestAProgramWhoseOutputNobodyTakesCanCleanAndNeverHoldsDale(t *testing.T) {
	fill := "/usr/bin/head -c 17000000 /dev/zero"
	for name, one := range map[string]struct {
		steps, script string
		cleans        bool
		code          int
		want          string
	}{
		"the reader ends":                            {"run /bin/sh a.sh", cleansSlowly(""), true, 141, ""},
		"the reader ends, and it never stops":        {"run /bin/sh a.sh", neverStops, false, 141, ""},
		"too big for a name":                         {"x = run /bin/sh a.sh\n  print x", cleansSlowly(fill), true, 2, "the output of sh is too big"},
		"too big for a name, and it never stops":     {"x = run /bin/sh a.sh\n  print x", neverStops, false, 2, "the output of sh is too big"},
		"too big, and the timeout ends in its grace": {"x = run /bin/sh a.sh {\n    timeout 4s\n  }\n  print x", neverStops, false, 2, "the output of sh is too big"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s := newStage(t, "task t {\n  "+one.steps+"\n  run act never\n}\n")
			s.script("a.sh", one.script)
			var c *startedDale
			if one.code == 141 {
				s.joined = true
				reader, writer, err := os.Pipe()
				if err != nil {
					t.Fatal(err)
				}
				c = s.startInto(writer, "t")
				if _, err := reader.Read(make([]byte, 1)); err != nil {
					t.Fatal(err)
				}
				reader.Close()
			} else {
				c = s.start("t")
			}
			order := s.answer(c, nil)
			expectText(t, s.expect(c, one.code), one.want)
			expectOrder(t, order)
			if s.has("cleaned") != one.cleans {
				t.Errorf("the program ended its cleaning: %t, want %t", s.has("cleaned"), one.cleans)
			}
		})
	}
}

// The two outputs of dale go to different places here, as in dale t | head -1 in a terminal.
func TestAnOnExitRunsToItsEndWhateverTheReaderOfTheStandardOutputDoes(t *testing.T) {
	const file = "task t {\n  on exit {\n    run /bin/sh clean.sh\n    run /bin/sh more.sh\n  }\n  run act work\n}\n"
	begin := func(t *testing.T, clean string) (*stage, *startedDale, *os.File) {
		s := newStage(t, file)
		s.script("clean.sh", clean)
		s.script("more.sh", "echo more && echo cleaned > cleaned\n")
		reader, writer, err := os.Pipe()
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { reader.Close() })
		c := s.startInto(writer, "t")
		s.next().end(0, "")
		return s, c, reader
	}
	t.Run("it ends", func(t *testing.T) {
		s, c, reader := begin(t, "echo one\nwhile [ ! -e gone ]; do /bin/sleep 0.01; done\necho two\n/bin/echo three\necho first > first\n")
		if _, err := reader.Read(make([]byte, 10)); err != nil {
			t.Fatal(err)
		}
		reader.Close()
		s.script("gone", "")
		s.expect(c, 0)
		if !s.has("first") || !s.has("cleaned") {
			t.Errorf("the on exit was cut: the first program %t, the second %t", s.has("first"), s.has("cleaned"))
		}
	})
	for sent, code := range map[syscall.Signal]int{syscall.SIGINT: 130, syscall.SIGTERM: 143} {
		t.Run("it stopped to read, "+sent.String(), func(t *testing.T) {
			s, c, _ := begin(t, "echo began > began\n/usr/bin/head -c 1000000 /dev/zero\necho first > first\n")
			for !s.has("began") {
				time.Sleep(time.Millisecond)
			}
			// The pipe is full only a moment later. A signal before it gives the same result.
			time.Sleep(200 * time.Millisecond)
			if err := c.cmd.Process.Signal(sent); err != nil {
				t.Fatal(err)
			}
			s.expect(c, code)
			if !s.has("first") || !s.has("cleaned") {
				t.Errorf("the on exit was cut: the first program %t, the second %t", s.has("first"), s.has("cleaned"))
			}
		})
	}
}

func TestTheOutputOfAnOnExitGoesToTheStandardOutputInOrder(t *testing.T) {
	s := newStage(t, "task t {\n  on exit {\n    print \"one\"\n    run /bin/sh clean.sh\n    print \"four\"\n  }\n  run act work\n}\n")
	s.script("clean.sh", "echo two\necho warning >&2\n/bin/sleep 0.2\nprintf three\n")
	c := s.start("t")
	s.next().end(0, "")
	s.expect(c, 0)
	if got := c.out.String(); got != "one\ntwo\nthreefour\n" {
		t.Errorf("the standard output is %q", got)
	}
	expectText(t, c.errs.String(), "warning\nt   done")
}

// A file has no reader that ends or stops, so the program gets the file itself. What it leaves behind can then write
// after the end of dale.
func TestAnAgentThatAnOnExitLeavesBehindKeepsTheFileOfTheOutput(t *testing.T) {
	s := newStage(t, "task t {\n  on exit {\n    run /bin/sh begin.sh\n  }\n  run act work\n}\n")
	// The agent has a group of its own, so dale does not end it. macOS has no setsid, and the sh of Linux has no set -m
	// without a terminal.
	s.script("begin.sh", "if [ -x /usr/bin/setsid ]; then /usr/bin/setsid /bin/sh agent.sh & else set -m; /bin/sh agent.sh & fi\n")
	s.script("agent.sh", "i=0; while [ ! -e ended ] && [ $i -lt 3000 ]; do /bin/sleep 0.01; i=$((i+1)); done\necho late\necho alive > alive\n")
	log := filepath.Join(s.folder, "log")
	out, err := os.Create(log)
	if err != nil {
		t.Fatal(err)
	}
	c := s.startInto(out, "t")
	s.next().end(0, "")
	s.expect(c, 0)
	s.script("ended", "")
	for began := time.Now(); !s.has("alive"); time.Sleep(10 * time.Millisecond) {
		if time.Since(began) > 20*time.Second {
			t.Fatal("the write of the agent ended it")
		}
	}
	if text, err := os.ReadFile(log); err != nil || string(text) != "late\n" {
		t.Errorf("the file has %q, %v", text, err)
	}
}

// The program does not see the failure, because dale writes for it.
func TestAnOutputOfAnOnExitThatCannotBeWrittenIsAnError(t *testing.T) {
	s := newStage(t, "task t {\n  on exit {\n    run act cleans\n    run act cleans more\n  }\n  run act work\n}\n")
	out, writer, err := os.Pipe() // the side to read refuses each write
	if err != nil {
		t.Fatal(err)
	}
	defer writer.Close()
	c := s.startInto(out, "t")
	order := s.answer(c, map[string]func(*running){"work": gives(0, ""), "cleans": gives(0, "text\n"), "cleans more": gives(0, "")})
	expectText(t, s.expect(c, 1), "error: the standard output cannot be written\n")
	expectOrder(t, order, "work", "cleans", "cleans more")
}

// Only the error output is lost here, as in dale t 2> log on a full disk. The program did nothing wrong, so its on error
// does not run.
func TestALostErrorOutputStopsTheCallAndIsNoFailureOfTheProgram(t *testing.T) {
	const file = "task t {\n" + cleans + "  run /bin/sh a.sh {\n    on error {\n      run act never\n    }\n  }\n  run act never\n}\n"
	const onExit = "task t {\n  on exit {\n    run /bin/sh a.sh\n    run act cleans\n    run act cleans more\n  }\n  print \"text\"\n}\n"
	noWrite := func(s *stage) *os.File {
		file, err := os.Open(filepath.Join(s.folder, "tasks.dale"))
		if err != nil {
			s.t.Fatal(err)
		}
		return file
	}
	noReader := func(s *stage) *os.File { return withoutReader(s.t) }
	for name, one := range map[string]struct {
		file, script string
		errs         func(*stage) *os.File
		code         int
	}{
		"no write works":            {file, "exec /bin/sleep 20\n", noWrite, 1},
		"the reader ended":          {file, "exec /bin/sleep 20\n", noReader, 141},
		"no write works, on exit":   {onExit, "", noWrite, 0},
		"the reader ended, on exit": {onExit, "", noReader, 0},
	} {
		t.Run(name, func(t *testing.T) {
			s := newStage(t, one.file)
			s.script("a.sh", "echo warning >&2\n"+one.script)
			c := &startedDale{cmd: exec.CommandContext(t.Context(), s.program, "t"), ended: make(chan struct{})}
			errs := one.errs(s)
			defer errs.Close()
			c.cmd.Dir, c.cmd.Env, c.cmd.Stdout, c.cmd.Stderr = s.folder, s.env, &c.out, errs
			if err := c.cmd.Start(); err != nil {
				t.Fatal(err)
			}
			go func() {
				c.result = c.cmd.Wait()
				close(c.ended)
			}()
			order := s.answer(c, map[string]func(*running){"never": gives(0, ""), "cleans": gives(0, ""), "cleans more": gives(0, "")})
			s.expect(c, one.code)
			expectOrder(t, order, "cleans", "cleans more")
		})
	}
}
