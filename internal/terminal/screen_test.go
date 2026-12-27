package terminal

import (
	"io"
	"reflect"
	"sync"
	"testing"

	"github.com/is-equal/dale/internal/diagnostic"
)

// answers types y and Enter for each question.
type answers struct{ typed int }

func (a *answers) Read(b []byte) (int, error) {
	b[0] = "y\n"[a.typed%2]
	a.typed++
	return 1, nil
}

// calls has one use of each method of a Screen.
func calls(t *testing.T) map[string]func(Screen) {
	return map[string]func(Screen){
		"Start":       func(s Screen) { s.Start([]string{"a", "b"}) },
		"Update":      func(s Screen) { s.Update(parallel(running("a", Named))) },
		"Print":       func(s Screen) { s.PrintText(Stdout, "a", outside("line")) },
		"PrintText":   func(s Screen) { s.PrintText(Stdout, "a", diagnostic.Outside("line")) },
		"Help":        func(s Screen) { s.Help(outside("line")) },
		"Version":     func(s Screen) { s.Version("dale") },
		"NoFiles":     func(s Screen) { s.NoFiles("a", outside("*.go")) },
		"Note":        func(s Screen) { s.Note(outside("note")) },
		"Error":       func(s Screen) { s.Error(outside("error: bad")) },
		"TaskError":   func(s Screen) { s.TaskError("a", outside("error: bad")) },
		"Handled":     func(s Screen) { s.Handled("a", 0) },
		"Handling":    func(s Screen) { s.Handling("a", 0) },
		"Waiting":     func(s Screen) { s.Waiting("a") },
		"CanAsk":      func(s Screen) { s.CanAsk() },
		"Hide":        func(s Screen) { s.Hide("s3cret") },
		"HasSecret":   func(s Screen) { s.HasSecret(outside("s3cret")) },
		"Flush":       func(s Screen) { s.Flush() },
		"OutputLost":  func(s Screen) { s.OutputLost() },
		"ReaderGone":  func(s Screen) { s.ReaderGone() },
		"OutputError": func(s Screen) { _ = s.OutputError() },
		"Repair":      func(s Screen) { s.Repair() },
		"Hurry":       func(s Screen) { s.Hurry() },
		"Suspend":     func(s Screen) { s.Suspend(); s.Resume() },
		"Resume":      func(s Screen) { s.Suspend(); s.Resume() },
		"Close":       func(s Screen) { s.Close() },
		"Program": func(s Screen) {
			o := s.Program(Program{Task: "a", Name: outside("act"), Kind: Named})
			o.Write(Stdout, []byte("one\ntwo"))
			o.Write(Stderr, []byte("s3cret\n"))
			o.Close(true)
		},
		"Raw": func(s Screen) {
			if write := s.Raw(Stderr, true); write != nil {
				_ = write([]byte("raw\n"))
			}
		},
		"Ask": func(s Screen) {
			if answer, err := s.Ask(t.Context(), outside("Continue? ")); err != nil || answer != "y" {
				t.Errorf("Ask gave %q, %v", answer, err)
			}
		},
	}
}

// The race detector finds a method that reads or changes the state without the lock.
func TestEachMethodOfTheScreenCanRunInAnyGoroutine(t *testing.T) {
	all := calls(t)
	for method := range reflect.TypeFor[Screen]().Methods() {
		if all[method.Name] == nil {
			t.Fatalf("the method %s has no call here", method.Name)
		}
	}
	for name, start := range map[string]func() (Screen, func()){
		"plain": func() (Screen, func()) {
			r := startPlain("a", "b")
			r.dev.in, r.dev.asks, r.dev.hurry = &answers{}, true, func() {}
			r.dev.out = &fails{errFull}
			return r.plain, r.turn
		},
		"live": func() (Screen, func()) {
			r := startLive(t, 80, "a", "b")
			r.dev.in, r.dev.hurry = &answers{}, func() {}
			// The program that owns the terminal and the live lines come in any order here.
			r.dev.out, r.dev.err = io.Discard, io.Discard
			return r.live, r.turn
		},
	} {
		t.Run(name, func(t *testing.T) {
			// A race shows only in some orders, so there are many screens.
			for range 20 {
				screen, turn := start()
				useAtOnce(screen, turn, all)
				screen.Close()
			}
		})
	}
}

func useAtOnce(screen Screen, turn func(), all map[string]func(Screen)) {
	var group sync.WaitGroup
	repeat := func(call func()) {
		for range 2 {
			group.Go(func() {
				for range 5 {
					call()
				}
			})
		}
	}
	repeat(turn)
	for method, call := range all {
		if method != "Close" {
			repeat(func() { call(screen) })
		}
	}
	group.Wait()
}
