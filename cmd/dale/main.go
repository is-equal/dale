// Command dale runs the tasks of a tasks.dale file.
package main

import (
	"errors"
	"os"
	"os/signal"
	"runtime"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/charmbracelet/x/ansi"
	"github.com/charmbracelet/x/term"

	"github.com/is-equal/dale/internal/diagnostic"
	"github.com/is-equal/dale/internal/engine/process"
	"github.com/is-equal/dale/internal/engine/run"
	"github.com/is-equal/dale/internal/terminal"
)

const version = "0.1.0"

var ctrlC = run.Stop{Name: "Ctrl-C", Code: 130}

// restoreTerminal puts the terminal back as it was before dale, for endByForce.
var restoreTerminal = func() {}

func main() {
	if len(os.Args) > 1 && os.Args[1] == process.GuardianArg {
		os.Exit(process.GuardianMain())
	}
	os.Exit(dale(os.Args[1:], newMachine))
}

// dale does one call of the command line and gives its exit code.
func dale(args []string, newMachine machineMaker) int {
	restoreTerminal = process.KeepTerminal(os.Stdin)
	call, err := readCall(args)
	view := terminal.Open(terminal.Options{
		In: os.Stdin, Out: os.Stdout, Err: os.Stderr, Env: os.Environ(), Plain: call.plain, Now: time.Now,
	})
	defer view.Close()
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
	switch call.mode {
	case showHelp, listOnly:
		if len(p.problems) > 0 {
			return p.showProblems(view)
		}
		printLines(view, p.help())
		if call.mode == listOnly && !view.CanAsk() {
			return show(view, p.nothingRan(), nil)
		}
		return 0
	case checkAll:
		return p.checkAll(view)
	}
	if len(p.problems) > 0 {
		return p.showProblems(view)
	}
	if call.mode == showTaskHelp {
		return p.showTaskHelp(view, call)
	}
	return p.runTask(view, call, newMachine)
}

func (p *project) showTaskHelp(view terminal.Screen, c call) int {
	task, err := helpedTask(p.check, c)
	if err != nil {
		return show(view, err, nil)
	}
	printLines(view, taskHelp(task))
	return 0
}

// printLines writes a help. All of its words are of dale or of the file.
func printLines(view terminal.Screen, lines []string) {
	for _, line := range lines {
		view.PrintText(terminal.Stdout, "", diagnostic.FromFile(line))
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
func show(view terminal.Screen, err error, sources map[string]string) int {
	var d diagnostic.Problem
	if !errors.As(err, &d) {
		view.Error(diagnostic.Say("error: <cause>", diagnostic.Reason(err)))
		return 2
	}
	view.Error(d.Shown(sources[d.Place.File]))
	return d.Code
}

// signals is what the person asks for while dale runs.
type signals struct {
	interrupted chan struct{} // closed at the first signal
	first       os.Signal     // to read only after interrupted closes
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
	ignoreBrokenPipe()
	s.watchSettle()
	signal.Notify(s.arrived, process.StopSignals()...)
	go endByForce(programs.Forced())
	go func() {
		interrupt := sync.OnceFunc(func() { close(s.interrupted) })
		for one := range s.arrived {
			if !isSettle(one) && s.first == nil {
				s.first = one
			}
			if isSettle(one) {
				select {
				case s.settled <- struct{}{}:
				default:
				}
				continue
			}
			interrupt()
			view.Hurry()
			programs.Interrupt(one)
			select {
			case s.again <- struct{}{}:
			default:
			}
		}
	}()
	s.stop = process.OnPause(view.Suspend, view.Resume)
	return s
}

const (
	// forcedWait is for the normal end after three quick Ctrl-C. The programs get 2 s of it to go away.
	forcedWait = 3 * time.Second
	forcedText = "error: dale did not end after three Ctrl-C, so it stopped its own work\n"
)

// endByForce ends dale if its own work does not end, for example in a call of the system that hangs. It does not use
// the screen, because that work can hold its lock. The end of dale lets the guardian kill what is left in its list.
func endByForce(forced <-chan struct{}) {
	<-forced
	time.Sleep(forcedWait)
	text := forcedText
	if term.IsTerminal(os.Stderr.Fd()) {
		text = ansi.ResetStyle + ansi.ShowCursor + text
	}
	written := make(chan struct{})
	go func() {
		defer close(written)
		_, _ = os.Stderr.WriteString(text)
	}()
	select {
	case <-written:
	case <-time.After(time.Second): // nobody reads the output
	}
	restoreTerminal()
	os.Exit(ctrlC.Code)
}

func (s *signals) stoppedBy() run.Stop {
	select {
	case <-s.interrupted:
	default:
		return ctrlC // a program with the keyboard got it, and dale did not
	}
	switch {
	case s.first == os.Interrupt:
		return ctrlC
	case s.first == syscall.SIGHUP:
		return run.Stop{Name: "SIGHUP", Code: 128 + int(syscall.SIGHUP)}
	case s.first == syscall.SIGQUIT:
		return run.Stop{Name: "SIGQUIT", Code: 128 + int(syscall.SIGQUIT)}
	case runtime.GOOS == "windows":
		// Go makes a SIGTERM of a closed window, a log off and a shutdown.
		return run.Stop{Name: "Windows", Code: ctrlC.Code}
	}
	return run.Stop{Name: "SIGTERM", Code: 128 + int(syscall.SIGTERM)}
}
