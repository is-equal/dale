// Command dale runs the tasks of a tasks.dale file.
package main

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/signal"
	"runtime"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/is-equal/dale/internal/diagnostic"
	"github.com/is-equal/dale/internal/engine/process"
	"github.com/is-equal/dale/internal/engine/run"
	"github.com/is-equal/dale/internal/terminal"
)

const version = "0.1.2"

var ctrlC = run.Stop{Name: "Ctrl-C", Code: 130}

// restoreTerminal puts the terminal back as it was before dale, for endByForce.
var restoreTerminal = func() {}

func main() {
	if len(os.Args) > 1 && os.Args[1] == process.GuardianArg {
		os.Exit(process.GuardianMain())
	}
	end(dale(os.Args[1:], newMachine))
}

func end(code int, byCtrlC bool) {
	if byCtrlC {
		endByCtrlC()
	}
	os.Exit(code)
}

// dale does one call of the command line and gives its exit code. byCtrlC tells whether a Ctrl-C stopped it.
func dale(args []string, newMachine machineMaker) (code int, byCtrlC bool) {
	ignoreBrokenPipe()
	restoreTerminal = process.KeepTerminal(os.Stdin)
	call, err := readCall(args)
	view := terminal.Open(terminal.Options{
		In: os.Stdin, Out: os.Stdout, Err: os.Stderr, Env: os.Environ(), Plain: call.plain, Now: time.Now,
	})
	call.byCtrlC = &byCtrlC
	code = answer(view, call, err, newMachine)
	view.Close()
	return withOutput(code, view.OutputError()), byCtrlC
}

// withOutput gives the code of a call whose output could not be written, or could. The end of its reader, as in
// dale --help | head, does not change it: a task that it stopped already has the code of stopOfOutput. It does not use the screen, which is closed.
func withOutput(code int, err error) int {
	if err == nil || errors.Is(err, terminal.ErrReaderGone) {
		return code
	}
	d := diagnostic.Make(diagnostic.SystemRefused, diagnostic.Place{}, outputOf(err), diagnostic.Say("written"), diagnostic.Reason(reasonOf(err)))
	fmt.Fprintln(os.Stderr, d.Shown())
	return max(code, 1)
}

// outputOf gives the output of a write that failed, from the name that Go gives to it.
func outputOf(err error) diagnostic.Text {
	if file, ok := errors.AsType[*fs.PathError](err); ok && file.Path == os.Stderr.Name() {
		return diagnostic.Say("the error output")
	}
	return diagnostic.Say("the standard output")
}

// reasonOf leaves out the name that Go gives to the standard output.
func reasonOf(err error) error {
	if file, ok := errors.AsType[*fs.PathError](err); ok {
		return file.Err
	}
	return err
}

func answer(view terminal.Screen, call call, err error, newMachine machineMaker) int {
	if err != nil {
		return show(view, err, nil)
	}
	if call.mode == showVersion {
		view.Version("dale " + version)
		return 0
	}
	p, err := load()
	if d, ok := errors.AsType[diagnostic.Problem](err); ok && d.ID == diagnostic.NoFile {
		return withoutFile(view, call.mode, d)
	}
	if err != nil {
		return show(view, err, nil)
	}
	if call.mode == checkAll {
		return p.checkAll(view)
	}
	if problems := p.problemsOf(call.task); len(problems) > 0 {
		return p.showProblems(view, problems)
	}
	switch call.mode {
	case showHelp, listOnly:
		printLines(view, p.help())
		if call.mode == listOnly && !view.CanAsk() {
			return show(view, p.nothingRan(), nil)
		}
		return 0
	}
	if task := p.check.Task(call.task); task != nil {
		call = call.withEquals(task)
	}
	if call.mode == showTaskHelp {
		return p.showTaskHelp(view, call)
	}
	return p.runTask(view, call, newMachine)
}

func (p *project) showTaskHelp(view terminal.Screen, c call) int {
	task, err := helpedTask(p.check, c, view.HasSecret)
	if err != nil {
		return show(view, err, nil)
	}
	printLines(view, taskHelp(task))
	return 0
}

// printLines writes a help. All of its words are of dale or of the file.
func printLines(view terminal.Screen, lines []string) {
	for _, line := range lines {
		view.Help(diagnostic.FromFile(line))
	}
}

func withoutFile(view terminal.Screen, chosen mode, d diagnostic.Problem) int {
	if chosen != showHelp && chosen != listOnly {
		return show(view, d.WithNext(diagnostic.Say(`to see how to start, run "dale --help"`)), nil)
	}
	printLines(view, strings.Split(firstHelp, "\n"))
	if chosen == showHelp {
		return 0
	}
	return show(view, d, nil)
}

// show writes an error and gives its exit code.
func show(view terminal.Screen, err error, sources map[string]diagnostic.Source) int {
	var d diagnostic.Problem
	if !errors.As(err, &d) {
		view.Error(diagnostic.Say("error: <cause>", diagnostic.Reason(err)))
		return 2
	}
	view.Error(sources[d.Place.File].Show(d))
	return d.Code
}

// signals is what the person asks for while dale runs.
type signals struct {
	interrupted chan struct{} // closed at the first signal, or when the output is lost
	once        sync.Once
	first       run.Stop      // what closed interrupted, to read only after it
	again       chan struct{} // gets a value at each Ctrl-C, if run is ready for it
	settled     chan struct{}
	arrived     chan os.Signal
	stop        func()
}

// watchSignals gives Ctrl-C to the programs until dale is gone, because the screen can still work after the last task.
func watchSignals(programs *process.Programs, view terminal.Screen) *signals {
	s := &signals{
		interrupted: make(chan struct{}), again: make(chan struct{}, 1), settled: make(chan struct{}, 1),
		arrived: make(chan os.Signal, 8),
	}
	s.watchSettle()
	signal.Notify(s.arrived, process.StopSignals()...)
	go endByForce(programs.Forced(), view)
	go func() {
		<-view.OutputLost() // it waits until the end of dale if no write fails
		s.interrupt(stopOfOutput(view.OutputError()))
		programs.Interrupt(syscall.SIGTERM)
	}()
	go func() {
		for one := range s.arrived {
			if isSettle(one) {
				select {
				case s.settled <- struct{}{}:
				default:
				}
				continue
			}
			s.interrupt(stopOf(one))
			view.Hurry()
			programs.Interrupt(one)
			select {
			case s.again <- struct{}{}:
			default:
			}
		}
	}()
	s.stop = programs.OnPause(view.Suspend, view.Resume)
	return s
}

const (
	// forcedWait is for the normal end after three quick Ctrl-C. The programs get 2 s of it to go away.
	forcedWait = 3 * time.Second
	forcedText = "error: dale did not end after three Ctrl-C, so it stopped its own work\n"
)

// endByForce ends dale if its own work does not end, for example in a call of the system that hangs. It does not write
// with the screen, because that work can hold its lock. The end of dale lets the guardian kill what is left in its list.
func endByForce(forced <-chan struct{}, view terminal.Screen) {
	<-forced
	time.Sleep(forcedWait)
	written := make(chan struct{})
	go func() {
		defer close(written)
		_, _ = os.Stderr.WriteString(view.Repair() + forcedText)
	}()
	select {
	case <-written:
	case <-time.After(time.Second): // nobody reads the output
	}
	restoreTerminal()
	end(ctrlC.Code, true)
}

func (s *signals) stoppedBy() run.Stop {
	select {
	case <-s.interrupted:
	default:
		return ctrlC // a program with the keyboard got it, and dale did not
	}
	return s.first
}

func (s *signals) gotCtrlC() bool {
	select {
	case <-s.interrupted:
		return s.first == ctrlC
	default:
		return false
	}
}

func (s *signals) interrupt(why run.Stop) {
	s.once.Do(func() {
		s.first = why
		close(s.interrupted)
	})
}

// stopOfOutput has for the end of the reader the code that a shell gives to a program that SIGPIPE ended. A 0 would tell
// a script that all the steps ran. Windows has no signals, and the code is the same there.
func stopOfOutput(err error) run.Stop {
	if errors.Is(err, terminal.ErrReaderGone) {
		return run.Stop{Name: "a closed output", Code: 128 + int(syscall.SIGPIPE), Mild: true}
	}
	return run.Stop{Name: "a failed write", Code: 1}
}

func stopOf(signal os.Signal) run.Stop {
	switch {
	case signal == os.Interrupt:
		return ctrlC
	case signal == syscall.SIGHUP:
		return run.Stop{Name: "SIGHUP", Code: 128 + int(syscall.SIGHUP)}
	case signal == syscall.SIGQUIT:
		return run.Stop{Name: "SIGQUIT", Code: 128 + int(syscall.SIGQUIT)}
	case runtime.GOOS == "windows":
		// Go makes a SIGTERM of a closed window, a log off and a shutdown.
		return run.Stop{Name: "Windows", Code: ctrlC.Code}
	}
	return run.Stop{Name: "SIGTERM", Code: 128 + int(syscall.SIGTERM)}
}
