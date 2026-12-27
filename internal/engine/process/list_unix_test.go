//go:build unix

package process

import (
	"errors"
	"fmt"
	"math"
	"os"
	"testing"
	"time"

	"sync/atomic"
)

// failList makes the lists from the first to the last one fail, counted from 1.
func failList(p *Programs, first, last int32) error {
	g, err := p.guardian()
	if err != nil {
		return err
	}
	var calls atomic.Int32
	g.list = func(group int) ([]process, error) {
		if call := calls.Add(1); first <= call && call <= last {
			return nil, errors.New("the system does not answer")
		}
		return processesOf(group)
	}
	return nil
}

func init() {
	leavesOneBehind := func(folder string, first, last int32) int {
		p := New(Options{Grace: 300 * time.Millisecond})
		if failList(p, first, last) != nil {
			return 1
		}
		server := `"$0" ` + childArg + ` stubborn "$1" & sleep 1`
		return runIn(p, tool(folder, "sh", "-c", server, os.Args[0], folder))
	}
	terminalDales["list fails at the start"] = func(folder string) int { return leavesOneBehind(folder, 1, 5) }
	terminalDales["list fails at the end"] = func(folder string) int { return leavesOneBehind(folder, 2, 6) }
	// The first list is of who was in the group before the program.
	terminalDales["list fails for ever"] = func(folder string) int { return leavesOneBehind(folder, 2, math.MaxInt32) }
}

func init() {
	terminalDales["stopped with a list that fails"] = func(folder string) int {
		p := New(Options{Grace: 300 * time.Millisecond})
		if failList(p, 2, math.MaxInt32) != nil {
			return 1
		}
		server := `trap "exit 0" TERM; "$0" ` + childArg + ` stubborn "$1" & wait`
		c := tool(folder, "sh", "-c", server, os.Args[0], folder)
		c.Keyboard, c.Stdout = true, Direct(os.Stdout)
		r, err := p.Start(c, 1)
		if err != nil {
			return 1
		}
		for len(pidsIn(folder)) == 0 {
			time.Sleep(time.Millisecond)
		}
		r.Stop(300 * time.Millisecond)
		exit, _ := r.Wait()
		begin := time.Now()
		err = p.End(1, 20*time.Second) // the program already had its time to stop
		isQuick := time.Since(begin) < 10*time.Second
		fmt.Printf("code %d, cannot stop %t %t, quick %t\n", exit.Code, errors.Is(exit.Err, ErrCannotStop), errors.Is(err, ErrCannotStop), isQuick)
		_ = p.Close()
		return 0
	}
}

func TestAProgramThatCannotBeStoppedIsAnErrorAlsoWithTheCode0(t *testing.T) {
	s := inTerminal(t, "stopped with a list that fails")
	s.sees("code 0, cannot stop true true, quick true")
}

func TestAShortFailureOfTheListLeavesNoProgramAndBreaksNoRun(t *testing.T) {
	folder := t.TempDir()
	p := programs(t, Options{})
	if err := failList(p, 1, 5); err != nil {
		t.Fatal(err)
	}
	r := mustStart(t, p, child(folder, "forgotten"))
	waitChildren(t, folder, 2)
	if exit, _ := r.Wait(); exit != (Exit{}) {
		t.Errorf("the program got %+v", exit)
	}
	if err := p.End(1, time.Second); err != nil {
		t.Error(err)
	}
	checkNoneLives(t, folder)

	for _, kind := range []string{"list fails at the start", "list fails at the end"} {
		s := inTerminal(t, kind)
		s.sees("end 0 normal true")
		waitChildren(t, s.folder, 1)
		checkNoneLives(t, s.folder)
	}
}

// The group is the one of dale, so dale cannot end programs in it that it does not know.
func TestAGroupThatDaleCanNeverListIsNotTakenForEmpty(t *testing.T) {
	s := inTerminal(t, "list fails for ever")
	s.sees("cannot stop sh")
	s.sees("end 0 normal true")
	waitChildren(t, s.folder, 1)
	begin := time.Now()
	waitFor(t, "the end of the program by the guardian", func() bool { return len(livingIn(s.folder)) == 0 })
	// The program ends by itself after a minute.
	if took := time.Since(begin); took > 30*time.Second {
		t.Errorf("the guardian did not end the program in %s", took)
	}
}
