//go:build unix

package process

import (
	"bufio"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"golang.org/x/sys/unix"
)

// terminalDales are the dales that run inside a real terminal.
var terminalDales = map[string]func(folder string) int{}

func init() {
	for name, dale := range map[string]func(folder string) int{
		"ask":     func(folder string) int { return runWithKeyboard(child(folder, "ask")) },
		"repl":    func(folder string) int { return runWithKeyboard(child(folder, "repl")) },
		"break":   func(folder string) int { return runWithKeyboard(child(folder, "break")) },
		"simple":  func(folder string) int { return runWithKeyboard(child(folder, "simple")) },
		"cleanup": func(folder string) int { c := child(folder, "ask"); c.Cleanup = true; return runWithKeyboard(c) },
		"shell":   func(folder string) int { return shellMain(folder, "ask") },
		"until":   func(folder string) int { return runWithKeyboard(child(folder, "until")) },
		"bg":      backgroundMain,
		"editor":  func(folder string) int { return editorMain(folder, false) },
		// The person pressed Ctrl-Z in a program before this one, and continued dale with fg.
		"editor after a pause": func(folder string) int { return editorMain(folder, true) },
		"late editor": func(folder string) int {
			c := child(folder, "late interactive")
			c.Timeout = 3 * time.Second
			return runWithKeyboard(c)
		},
		"shell of a late editor": func(folder string) int { return shellMain(folder, "late editor") },
		"break in a child": func(folder string) int {
			return runWithKeyboard(tool(folder, "sh", "-c", `"$0" `+childArg+` break "$1"; exit 0`, os.Args[0], folder))
		},
		"with a neighbor": func(folder string) int {
			neighbor := exec.Command(os.Args[0], childArg, "sleep", folder)
			if err := neighbor.Start(); err != nil {
				return 1
			}
			code := runWithKeyboard(script("sh", folder, "%[1]s &\nsleep 1\n"))
			if len(alive([]int{neighbor.Process.Pid})) == 1 {
				fmt.Println("neighbor alive")
			}
			_ = neighbor.Process.Kill()
			return code
		},
	} {
		terminalDales[name] = dale
	}
	for _, kind := range []string{"simple", "stubborn"} {
		terminalDales["slow "+kind] = func(folder string) int { return slowToEnd(folder, kind) }
		terminalDales["pipeline "+kind] = func(folder string) int { return pipelineMain(folder, "slow "+kind) }
	}
	children["ask"] = func(string, []string) int {
		fmt.Print("Name? ")
		answer, _ := bufio.NewReader(os.Stdin).ReadString('\n')
		fmt.Printf("Hello %s", answer)
		return 0
	}
	children["until"] = func(folder string, _ []string) int {
		fmt.Println("ready")
		for {
			if _, err := os.Stat(filepath.Join(folder, "go")); err == nil {
				return 0
			}
			time.Sleep(time.Millisecond)
		}
	}
	children["editor"] = func(folder string, _ []string) int {
		signal.Ignore(unix.SIGTTOU, unix.SIGTERM, unix.SIGHUP)
		time.Sleep(time.Minute)
		return 0
	}
	children["interactive"] = func(folder string, _ []string) int {
		editor := exec.Command(os.Args[0], childArg, "editor", folder)
		editor.Stdin, editor.Stdout, editor.Stderr = os.Stdin, os.Stdout, os.Stderr
		editor.SysProcAttr = &syscall.SysProcAttr{Setpgid: true, Foreground: true}
		if err := editor.Run(); err != nil {
			return 1
		}
		return 0
	}
	children["late interactive"] = func(folder string, args []string) int {
		children["until"](folder, args)
		return children["interactive"](folder, args)
	}
	children["simple"] = func(string, []string) int { fmt.Println("ready"); time.Sleep(time.Minute); return 0 }
	children["neighbor"] = children["sleep"]
	children["repl"] = func(string, []string) int {
		stop := make(chan os.Signal, 1)
		signal.Notify(stop, os.Interrupt)
		fmt.Println("ready")
		for range stop {
			fmt.Println("cleared")
		}
		return 0
	}
	children["break"] = func(string, []string) int {
		modes, _ := unix.IoctlGetTermios(0, readTerminal)
		modes.Lflag &^= unix.ECHO | unix.ICANON | unix.ISIG
		_ = unix.IoctlSetTermios(0, writeTerminal, modes)
		signal.Ignore(unix.SIGTTOU)
		_ = unix.Setpgid(0, 0)
		_ = unix.IoctlSetPointerInt(0, unix.TIOCSPGRP, os.Getpid())
		_ = unix.Kill(os.Getpid(), unix.SIGKILL)
		time.Sleep(time.Minute) // another thread can get the signal, a moment later
		return 0
	}
}

func runWithKeyboard(c Command) int { return runIn(New(Options{Grace: 300 * time.Millisecond}), c) }

func runIn(p *Programs, c Command) int {
	signals := make(chan os.Signal, 8)
	signal.Notify(signals, StopSignals()...)
	go func() {
		for s := range signals {
			p.Interrupt(s)
		}
	}()
	defer p.OnPause(func() { fmt.Println("pausing") }, func() {
		fmt.Println("back")
		go func() { // OnPause sees the fg only after this function ends. After a bg, the pause lasts until the end of dale
			for p.paused.Load() {
				time.Sleep(time.Millisecond)
			}
			fmt.Println("the pause ended")
		}()
	})()
	c.Keyboard, c.Stdout, c.Stderr = true, Direct(os.Stdout), Direct(os.Stderr)
	r, err := p.Start(c, 1)
	if err != nil {
		fmt.Println(err)
		return 1
	}
	exit, _ := r.Wait()
	if err := p.Close(); err != nil {
		fmt.Println(err)
	}
	modes, _ := unix.IoctlGetTermios(0, readTerminal)
	group, _ := unix.IoctlGetInt(0, unix.TIOCGPGRP)
	normal := modes.Lflag&unix.ECHO != 0 && modes.Lflag&unix.ICANON != 0 && group == unix.Getpgrp()
	fmt.Printf("end %d normal %t interrupted %t\n", exit.Code, normal, exit.Interrupted)
	return 0
}

// shellMain does what a shell does with a job: it sees that Ctrl-Z stopped it, and continues it.
func shellMain(folder, kind string) int {
	signal.Ignore(unix.SIGTTOU)
	dale := exec.Command(os.Args[0], daleArg, kind, folder)
	dale.Stdin, dale.Stdout, dale.Stderr = os.Stdin, os.Stdout, os.Stderr
	dale.SysProcAttr = &syscall.SysProcAttr{Setpgid: true, Foreground: true}
	if err := dale.Start(); err != nil {
		fmt.Println(err)
		return 1
	}
	var status unix.WaitStatus
	waitChange(dale.Process.Pid, &status, unix.WUNTRACED)
	// On macOS, Go calls a program that got SIGSTOP a continued one.
	fmt.Printf("stopped %t\n", status.Stopped() || status.Continued())
	_ = unix.IoctlSetPointerInt(0, unix.TIOCSPGRP, dale.Process.Pid)
	_ = unix.Kill(-dale.Process.Pid, unix.SIGCONT)
	waitChange(dale.Process.Pid, &status, 0)
	return status.ExitStatus()
}

// editorMain runs a shell with an editor in a group of its own, as job control does. The timeout ends only the shell.
func editorMain(folder string, afterPause bool) int {
	p := New(Options{Grace: 300 * time.Millisecond})
	if afterPause {
		p.paused.Store(true)
	}
	c := child(folder, "interactive")
	c.Timeout = 2 * time.Second
	return runIn(p, c)
}

// backgroundMain is a shell where the person presses Ctrl-Z, writes bg and goes on to work while dale ends.
func backgroundMain(folder string) int {
	signal.Ignore(unix.SIGTTOU)
	dale := exec.Command(os.Args[0], daleArg, "until", folder)
	dale.Stdin, dale.Stdout, dale.Stderr = os.Stdin, os.Stdout, os.Stderr
	dale.SysProcAttr = &syscall.SysProcAttr{Setpgid: true, Foreground: true}
	if err := dale.Start(); err != nil {
		fmt.Println(err)
		return 1
	}
	var status unix.WaitStatus
	waitChange(dale.Process.Pid, &status, unix.WUNTRACED)
	_ = unix.IoctlSetPointerInt(0, unix.TIOCSPGRP, unix.Getpgrp())
	modes, _ := unix.IoctlGetTermios(0, readTerminal)
	modes.Lflag &^= unix.ICANON // as a shell that edits its line
	_ = unix.IoctlSetTermios(0, writeTerminal, modes)
	_ = unix.Kill(-dale.Process.Pid, unix.SIGCONT)
	_ = os.WriteFile(filepath.Join(folder, "go"), nil, 0o600)
	waitChange(dale.Process.Pid, &status, 0)
	modes, _ = unix.IoctlGetTermios(0, readTerminal)
	group, _ := unix.IoctlGetInt(0, unix.TIOCGPGRP)
	fmt.Printf("dale ended %d, the shell has the terminal %t and its modes %t\n",
		status.ExitStatus(), group == unix.Getpgrp(), modes.Lflag&unix.ICANON == 0)
	return 0
}

// pipelineMain is a shell with "neighbor | dale". It lives longer than dale.
func pipelineMain(folder, kind string) int {
	neighbor := exec.Command(os.Args[0], childArg, "neighbor", folder)
	neighbor.SysProcAttr = &syscall.SysProcAttr{Setpgid: true, Foreground: true}
	if err := neighbor.Start(); err != nil {
		return 1
	}
	dale := exec.Command(os.Args[0], daleArg, kind, folder)
	dale.Stdin, dale.Stdout, dale.Stderr = os.Stdin, os.Stdout, os.Stderr
	dale.SysProcAttr = &syscall.SysProcAttr{Setpgid: true, Pgid: neighbor.Process.Pid}
	_ = dale.Run()
	time.Sleep(time.Minute)
	return 0
}

var openFiles []*os.File

func openMany() {
	for range 10000 {
		if f, err := os.Open(os.DevNull); err == nil {
			openFiles = append(openFiles, f)
		}
	}
}

// slowToEnd is a dale with many files to close when somebody kills it. The guardian then sees the end
// of its pipe some time before the system gives the program another parent. Linux closes the oldest
// file first and macOS the newest, so the pipe has files on both sides.
func slowToEnd(folder, kind string) int {
	openMany()
	go func() {
		running := func(name string) bool { return strings.HasPrefix(name, kind+" ") }
		for !slices.ContainsFunc(livingIn(folder), running) {
			time.Sleep(time.Millisecond)
		}
		openMany()
		_ = os.WriteFile(filepath.Join(folder, "dale"), []byte(strconv.Itoa(os.Getpid())), 0o600)
	}()
	return runWithKeyboard(child(folder, kind))
}

func waitChange(pid int, status *unix.WaitStatus, options int) {
	for {
		if _, err := unix.Wait4(pid, status, options, nil); err != unix.EINTR {
			return
		}
	}
}

type session struct {
	t        *testing.T
	keyboard *os.File
	screen   *text
	dale     *os.Process
	folder   string
}

// inTerminal runs a dale in a new session with a terminal of its own.
func inTerminal(t *testing.T, kind string) *session {
	t.Helper()
	ours, theirs := openTerminal(t)
	folder := t.TempDir()
	cmd := exec.Command(os.Args[0], daleArg, kind, folder)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = theirs, theirs, theirs
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true, Setctty: true}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	theirs.Close()
	s := &session{t: t, keyboard: ours, screen: &text{}, dale: cmd.Process, folder: folder}
	go func() {
		buf := make([]byte, 4096)
		for {
			n, err := ours.Read(buf)
			s.screen.sink().write(buf[:n])
			if err != nil {
				return
			}
		}
	}()
	t.Cleanup(func() {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
		ours.Close()
	})
	return s
}

func (s *session) press(keys string) {
	s.t.Helper()
	if _, err := s.keyboard.WriteString(keys); err != nil {
		s.t.Fatal(err)
	}
}

func (s *session) sees(word string) {
	s.t.Helper()
	defer func() {
		if s.t.Failed() {
			s.t.Logf("screen:\n%s", s.screen)
		}
	}()
	s.screen.waitFor(s.t, word)
}

func TestPersonAnswersTheProgram(t *testing.T) {
	s := inTerminal(t, "ask")
	s.sees("Name? ")
	s.press("Ana\n")
	s.sees("Hello Ana")
	s.sees("end 0 normal true")
}

func TestProgramWithTheKeyboardEndsByForceOnlyAfterThreeQuickPresses(t *testing.T) {
	if signal.Ignored(os.Interrupt) {
		t.Skip("the shell that started the test in the background made it ignore Ctrl-C")
	}
	s := inTerminal(t, "repl")
	s.sees("ready")
	s.press("\x03")
	s.sees("cleared")
	time.Sleep(pressWindow + 100*time.Millisecond)
	for range 3 {
		s.press("\x03")
		// Two equal signals that wait at the same time become one.
		time.Sleep(50 * time.Millisecond)
	}
	s.sees("end 137 normal true")
}

func TestCtrlCOfTheTerminalThatEndsAProgramIsSaid(t *testing.T) {
	if signal.Ignored(os.Interrupt) {
		t.Skip("the shell that started the test in the background made it ignore Ctrl-C")
	}
	s := inTerminal(t, "simple")
	s.sees("ready")
	s.press("\x03")
	s.sees("end 130 normal true interrupted true")
}

func TestTerminateSignalAfterACtrlCStopsAProgramWithTheKeyboard(t *testing.T) {
	if signal.Ignored(os.Interrupt) {
		t.Skip("the shell that started the test in the background made it ignore Ctrl-C")
	}
	s := inTerminal(t, "repl")
	s.sees("ready")
	s.press("\x03")
	s.sees("cleared")
	_ = s.dale.Signal(syscall.SIGTERM)
	s.sees("end 143")
}

func TestCleanupHasNoKeyboard(t *testing.T) {
	s := inTerminal(t, "cleanup")
	s.sees("Hello ")
	s.sees("end 0")
}

func TestTerminalWorksAfterAProgramThatBrokeIt(t *testing.T) {
	inTerminal(t, "break").sees("end 137 normal true")
	inTerminal(t, "break in a child").sees("end 0 normal true")
}

func TestDaleKilledByForceInATerminalEndsItsProgramAndNoOther(t *testing.T) {
	for kind, neighbors := range map[string]int{
		"slow simple": 0, "slow stubborn": 0, "pipeline simple": 1, "pipeline stubborn": 1,
	} {
		t.Run(kind, func(t *testing.T) {
			s := inTerminal(t, kind)
			dale := 0
			waitFor(t, "the pid of dale", func() bool {
				text, _ := os.ReadFile(filepath.Join(s.folder, "dale"))
				dale, _ = strconv.Atoi(string(text))
				return dale > 0
			})
			_ = unix.Kill(dale, unix.SIGKILL)
			waitFor(t, "the end of the program", func() bool { return len(livingIn(s.folder)) <= neighbors })
			time.Sleep(lateTime)
			living := livingIn(s.folder)
			isNeighbor := func(name string) bool { return strings.HasPrefix(name, "neighbor ") }
			if len(living) != neighbors || slices.ContainsFunc(living, func(name string) bool { return !isNeighbor(name) }) {
				t.Errorf("alive: %q, want %d neighbors", living, neighbors)
			}
		})
	}
}

func TestDaleTakesTheTerminalBackFromAnEditorWhoseShellRanOutOfTime(t *testing.T) {
	for _, kind := range []string{"editor", "editor after a pause", "shell of a late editor"} {
		t.Run(kind, func(t *testing.T) {
			s := inTerminal(t, kind)
			if kind == "shell of a late editor" {
				// The person presses Ctrl-Z, writes fg, and only then opens the editor.
				s.sees("ready")
				s.press("\x1a")
				s.sees("the pause ended")
				if err := os.WriteFile(filepath.Join(s.folder, "go"), nil, 0o600); err != nil {
					t.Fatal(err)
				}
			}
			defer func() {
				for _, pid := range alive(pidsIn(s.folder)) {
					_ = unix.Kill(pid, unix.SIGKILL)
				}
			}()
			s.sees("end 124 normal ")
			if living := livingIn(s.folder); len(living) != 1 || !strings.HasPrefix(living[0], "editor ") {
				t.Errorf("alive: %q, want the editor", living)
			}
			if !strings.Contains(s.screen.String(), "end 124 normal true") {
				t.Errorf("dale does not have the terminal:\n%s", s.screen)
			}
		})
	}
}

// needsPause skips the test where no program can pause, because the init of a container can block the signals for that,
// as with "podman run --init".
func needsPause(t *testing.T) {
	t.Helper()
	sh := exec.Command("/bin/sh", "-c", "kill -TTIN $$")
	sh.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	if err := sh.Start(); err != nil {
		t.Fatal(err)
	}
	var status unix.WaitStatus
	waitChange(sh.Process.Pid, &status, unix.WUNTRACED)
	if !status.Stopped() {
		t.Skip("the system pauses no program here")
	}
	_ = sh.Process.Kill()
	_ = sh.Wait()
}

func TestDaleInTheBackgroundLeavesTheTerminalToTheShell(t *testing.T) {
	needsPause(t)
	s := inTerminal(t, "bg")
	s.sees("ready")
	s.press("\x1a")
	s.sees("dale ended 0, the shell has the terminal true and its modes true")
}

func TestCtrlZStopsDaleAndTheProgramGoesOnLater(t *testing.T) {
	needsPause(t)
	s := inTerminal(t, "shell")
	s.sees("Name? ")
	s.press("\x1a")
	s.sees("pausing")
	s.sees("stopped true")
	s.sees("back")
	s.press("Ana\n")
	s.sees("Hello Ana")
}

// A dale that no shell can continue would stay stopped for ever, also after a Ctrl-C, so there Ctrl-Z does nothing, as
// for sleep. inTerminal starts it alone in its session.
func TestCtrlZWithoutAShellDoesNotStopDale(t *testing.T) {
	if signal.Ignored(os.Interrupt) {
		t.Skip("the shell that started the test in the background made it ignore Ctrl-C")
	}
	s := inTerminal(t, "simple")
	s.sees("ready")
	s.press("\x1a")
	s.sees("the pause ended")
	s.press("\x03")
	s.sees("end 130 normal true interrupted true")
}
