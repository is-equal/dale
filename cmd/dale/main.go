// Command dale runs the tasks of a tasks.dale file.
package main

import (
	"errors"
	"os"
	"os/signal"
	"sync"
	"time"

	"github.com/is-equal/dale/internal/diag"
	"github.com/is-equal/dale/internal/proc"
	"github.com/is-equal/dale/internal/screen"
)

const version = "0.1.0"

func main() {
	if len(os.Args) == 2 && os.Args[1] == proc.GuardianArg {
		os.Exit(proc.GuardianMain())
	}
	os.Exit(dale(os.Args[1:]))
}

// dale does one call of the command line and gives its exit code.
func dale(args []string) int {
	call, err := readCall(args)
	view := screen.Open(screen.Options{
		In: os.Stdin, Out: os.Stdout, Err: os.Stderr, Env: os.Environ(), Plain: call.plain, Now: time.Now,
	})
	defer view.Close()
	if err != nil {
		return show(view, err, nil)
	}
	if call.mode == showVersion {
		view.Print(screen.Stdout, "", "dale "+version)
		return 0
	}
	p, err := load()
	if err != nil {
		return show(view, err, nil)
	}
	switch call.mode {
	case showHelp:
		if len(p.problems) > 0 {
			return p.showProblems(view)
		}
		for _, line := range p.help() {
			view.Print(screen.Stdout, "", line)
		}
		return 0
	case checkAll:
		return p.checkAll(view)
	}
	if len(p.problems) > 0 {
		return p.showProblems(view)
	}
	return p.runTask(view, call)
}

// show writes an error and gives its exit code.
func show(view screen.Screen, err error, sources map[string]string) int {
	var d diag.Diagnostic
	if !errors.As(err, &d) {
		view.Error("error: " + err.Error())
		return 2
	}
	view.Error(d.Text(sources[d.Place.File]))
	return d.Code
}

// watchSignals gives Ctrl-C to the programs. The channel closes at the first one.
func watchSignals(programs *proc.Programs, view screen.Screen) (interrupted <-chan struct{}, stop func()) {
	presses := make(chan os.Signal, 8)
	ignoreBrokenPipe()
	signal.Notify(presses, proc.StopSignals()...)
	done := make(chan struct{})
	var once sync.Once
	go func() {
		for press := range presses {
			once.Do(func() { close(done) })
			programs.Interrupt(press)
		}
	}()
	resume := proc.OnPause(view.Suspend, view.Resume)
	return done, func() {
		resume()
		signal.Stop(presses)
	}
}
