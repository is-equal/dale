package terminal

import (
	"io"
	"os"
	"runtime"
	"strings"
	"sync"

	"github.com/charmbracelet/x/term"
)

// device is the terminal, or what takes its place.
type device struct {
	in          io.Reader
	out, err    io.Writer
	hurry       func() // from now on, a write that does not end is given up
	size        func() (cols, rows int)
	hideKeys    func() (restore func()) // no echo, because an Enter would move the live line
	keepKeys    func() (restore func())
	readerGone  func() bool
	dropKeys    func() // forgets what the person typed and no program read
	asks        bool   // a person sees the question and can type
	outTerminal bool
	errTerminal bool
	// padsRow is --plain on a terminal. Other plain outputs are often recorded, where padding stays
	// as text.
	padsRow bool
	ascii   bool
	color   bool
	gitHub  bool // the output goes to the log of GitHub Actions
}

func (d device) stream(s Stream) io.Writer {
	if s == Stdout {
		return d.out
	}
	return d.err
}

func (d device) isTerminal(s Stream) bool {
	return s == Stdout && d.outTerminal || s == Stderr && d.errTerminal
}

type kind int

const (
	liveKind kind = iota
	plainKind
)

func detect(o Options) (device, kind) {
	env := environment(o.Env)
	errTerminal := term.IsTerminal(o.Err.Fd())
	keyboard, asks := o.In, false
	if errTerminal {
		keyboard, asks = keyboardOf(o.In)
	}
	chosen := kindOf(env, o.Plain, errTerminal, runtime.GOOS)
	if chosen == liveKind && !enableCodes(o.Err) {
		chosen = plainKind
	}
	hurry := make(chan struct{})
	return device{
		in: keyboard, out: newOutlet(o.Out, hurry), err: newOutlet(o.Err, hurry),
		hurry:       sync.OnceFunc(func() { close(hurry) }),
		size:        func() (int, int) { return sizeOf(o.Err) },
		hideKeys:    func() func() { return hideKeys(o.In) },
		keepKeys:    func() func() { return keepKeys(o.In) },
		dropKeys:    func() { dropKeys(keyboard) },
		readerGone:  func() bool { return hasNoReader(o.Out) },
		asks:        asks,
		errTerminal: errTerminal,
		gitHub:      env["GITHUB_ACTIONS"] == "true",
		padsRow:     o.Plain && errTerminal,
		outTerminal: term.IsTerminal(o.Out.Fd()),
		ascii:       !isUTF8(env, runtime.GOOS),
		color:       chosen == liveKind && env["NO_COLOR"] == "",
	}, chosen
}

func kindOf(env map[string]string, plain, terminal bool, system string) kind {
	// Windows has no TERM.
	dumb := env["TERM"] == "dumb" || env["TERM"] == "" && system != "windows"
	if plain || !terminal || dumb || env["CI"] != "" {
		return plainKind
	}
	return liveKind
}

func isUTF8(env map[string]string, system string) bool {
	if system == "windows" {
		return true
	}
	for _, name := range []string{"LC_ALL", "LC_CTYPE", "LANG"} {
		if v := strings.ToLower(env[name]); v != "" {
			return strings.Contains(v, "utf-8") || strings.Contains(v, "utf8")
		}
	}
	return false
}

func environment(list []string) map[string]string {
	env := map[string]string{}
	for _, line := range list {
		if name, value, ok := strings.Cut(line, "="); ok {
			env[name] = value
		}
	}
	return env
}

func sizeOf(f *os.File) (cols, rows int) {
	cols, rows, err := term.GetSize(f.Fd())
	if err != nil || cols <= 0 || rows <= 0 {
		return 80, 24
	}
	return cols, rows
}

// keepKeys remembers the mode of the keyboard, because a program can end before it puts it back.
func keepKeys(in *os.File) (restore func()) {
	state, err := term.GetState(in.Fd())
	if err != nil {
		return func() {}
	}
	return func() {
		if inForeground(in) {
			_ = term.Restore(in.Fd(), state)
		}
	}
}
