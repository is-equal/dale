package main

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/x/ansi"

	"github.com/is-equal/dale/internal/engine/process"
	"github.com/is-equal/dale/internal/engine/schedule"
)

// The test binary is also dale and act, the only program of these tests. Its file name tells which.
const stageVariable = "DALE_TEST_STAGE"

// stageCores is what dale sees, so that tasks run in parallel also on a small computer.
const stageCores = 8

// stageLimit is the longest life of a dale of these tests, in whatever way a test starts it. A dale that hangs then
// fails its own test, and not the whole package. No test waits for it when the rule holds.
const (
	stageLimit     = time.Minute
	stageLimitCode = 97
)

func TestMain(m *testing.M) {
	name := strings.TrimSuffix(filepath.Base(os.Args[0]), ".exe")
	if len(os.Args) > 1 && os.Args[1] == process.GuardianArg {
		main()
	}
	if name == "dale" {
		time.AfterFunc(stageLimit, func() {
			fmt.Fprintln(os.Stderr, "the test stopped a dale that did not end in", stageLimit)
		})
		// Not in the same function, because the write can wait for a reader for ever.
		time.AfterFunc(stageLimit+time.Second, func() { os.Exit(stageLimitCode) })
		end(dale(os.Args[1:], func(func() time.Time) schedule.Machine {
			return stageMachine{schedule.Fixed{Cores: stageCores, Total: 16 << 30, Free: 8 << 30}}
		}))
	}
	if name == "act" {
		os.Exit(act(os.Args[1:]))
	}
	os.Exit(runTests(m))
}

// stageProgram is the dale of each stage. All the stages share it and its act, because macOS checks a program at each
// new path, and under load the check can fail and kill the program at its start ("Malware rejection" of syspolicyd).
var stageProgram string

func runTests(m *testing.M) int {
	bin, err := os.MkdirTemp("", "dale-test-bin")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	defer os.RemoveAll(bin)
	if stageProgram, err = placeSelf(bin, "dale"); err == nil {
		_, err = placeSelf(bin, "act")
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	return m.Run()
}

// hangFile in the folder of the project hangs the own work of dale: it reads the machine at the start and the end of
// each task, and it holds a lock there.
const hangFile = "hang"

type stageMachine struct{ schedule.Fixed }

func (m stageMachine) Read() (schedule.Snapshot, error) {
	if _, err := os.Stat(hangFile); err == nil {
		select {}
	}
	return m.Fixed.Read()
}

// act tells the test that it began, with its words and its input, and does what the test answers.
func act(words []string) int {
	interrupted := make(chan os.Signal, 1)
	signal.Notify(interrupted, os.Interrupt)
	if slices.Contains(words, "stubborn") {
		signal.Ignore(os.Interrupt)
	}
	var input []byte
	if info, err := os.Stdin.Stat(); err == nil && info.Mode()&os.ModeCharDevice == 0 {
		input, _ = io.ReadAll(os.Stdin)
	}
	conn, err := net.Dial("tcp", os.Getenv(stageVariable))
	if err != nil {
		return 99
	}
	answer := make(chan string, 1)
	go func() {
		line, _ := bufio.NewReader(conn).ReadString('\n')
		answer <- line
	}()
	fmt.Fprintf(conn, "%q\n", strings.Join(append(words, string(input)), " "))
	select {
	case <-interrupted:
		if slices.Contains(words, "clumsy") {
			return 1
		}
		return 130
	case line := <-answer:
		code, text, _ := strings.Cut(strings.TrimSpace(line), " ")
		text, _ = strconv.Unquote(text)
		if text != "" { // also an empty write ends a program whose output has no reader
			fmt.Print(text)
		}
		if slices.Contains(words, "waits") {
			_, _ = io.Copy(io.Discard, conn)
		}
		n, _ := strconv.Atoi(code)
		return n
	}
}

// stage runs dale in a new project and sees each act that begins.
type stage struct {
	t        *testing.T
	folder   string
	program  string
	env      []string
	began    chan *running
	listener net.Listener
	joined   bool // the two outputs of dale go to the same place
	// redirected is the standard output of a dale in a terminal, as in dale t > file. nil: the terminal.
	redirected *os.File
	// showsToken is why the output can have the secret of the tests. expect fails without it.
	showsToken string
}

type running struct {
	words string
	conn  net.Conn
}

func (r *running) end(code int, output string) { fmt.Fprintf(r.conn, "%d %q\n", code, output) }

func newStage(t *testing.T, file string, env ...string) *stage {
	t.Helper()
	base := t.TempDir()
	s := &stage{t: t, folder: filepath.Join(base, "app"), program: stageProgram, began: make(chan *running, 100)}
	if err := os.Mkdir(s.folder, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(s.folder, "tasks.dale"), []byte(file), 0o600); err != nil {
		t.Fatal(err)
	}

	var err error
	if s.listener, err = net.Listen("tcp", "127.0.0.1:0"); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.listener.Close() })
	go s.listen()
	s.env = append([]string{
		"PATH=" + filepath.Dir(stageProgram), stageVariable + "=" + s.listener.Addr().String(), "DALE_RESOURCES=off", "LANG=C.UTF-8",
		"HOME=" + base, "XDG_CACHE_HOME=" + base, "LOCALAPPDATA=" + base, "USERPROFILE=" + base,
		// A race ends dale at once, because after a Ctrl-C dale ends by a signal, and the detector then gives no code.
		"GORACE=atexit_sleep_ms=0 halt_on_error=1", "TMPDIR=" + base, "TMP=" + base, "TEMP=" + base, "SystemRoot=" + os.Getenv("SystemRoot"),
	}, env...)
	return s
}

func install(t *testing.T, folder, name string) {
	t.Helper()
	if _, err := placeSelf(folder, name); err != nil {
		t.Fatal(err)
	}
}

// placeSelf puts the test binary in the folder with the name, and gives its path.
func placeSelf(folder, name string) (string, error) {
	self, err := os.Executable()
	if err != nil {
		return "", err
	}
	file := filepath.Join(folder, name)
	if runtime.GOOS == "windows" {
		file += ".exe"
	}
	if os.Link(self, file) == nil {
		return file, nil
	}
	data, err := os.ReadFile(self)
	if err != nil {
		return "", err
	}
	return file, os.WriteFile(file, data, 0o700)
}

// listen keeps each connection until the end of the test, because the garbage collector closes one that nothing uses.
// The act then ends with code 0, also when the test did not answer it.
func (s *stage) listen() {
	var conns []net.Conn
	defer func() {
		for _, conn := range conns {
			conn.Close()
		}
	}()
	for {
		conn, err := s.listener.Accept()
		if err != nil {
			return
		}
		conns = append(conns, conn)
		line, err := bufio.NewReader(conn).ReadString('\n')
		if err != nil {
			continue
		}
		words, _ := strconv.Unquote(strings.TrimSpace(line))
		s.began <- &running{strings.TrimSpace(words), conn}
	}
}

// next gives the act that begins next.
func (s *stage) next() *running {
	s.t.Helper()
	select {
	case r := <-s.began:
		return r
	case <-time.After(20 * time.Second):
		s.t.Fatal("no program began")
		return nil
	}
}

type startedDale struct {
	cmd    *exec.Cmd
	out    bytes.Buffer
	errs   bytes.Buffer
	ended  chan struct{}
	result error
	heard  chan string // what dale writes in a terminal, for await
}

func (s *stage) start(args ...string) *startedDale {
	s.t.Helper()
	return s.startWith(nil, args...)
}

// startWith gives dale an input. A nil input is the null device.
func (s *stage) startWith(input io.Reader, args ...string) *startedDale {
	s.t.Helper()
	c := &startedDale{cmd: exec.CommandContext(s.t.Context(), s.program, args...), ended: make(chan struct{})}
	c.cmd.Stdin = input
	c.cmd.Dir, c.cmd.Env, c.cmd.Stdout, c.cmd.Stderr = s.folder, s.env, &c.out, &c.errs
	if s.joined {
		c.cmd.Stderr = &c.out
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

// expect waits for the end of the call and checks its exit code.
func (s *stage) expect(c *startedDale, code int) string {
	s.t.Helper()
	select {
	case <-c.ended:
	case <-time.After(30 * time.Second):
		s.t.Fatal("dale did not end")
	}
	var exit *exec.ExitError
	if c.result != nil && !errors.As(c.result, &exit) {
		s.t.Fatal(c.result)
	}
	output := c.out.String() + c.errs.String()
	if got := codeOf(c.cmd.ProcessState); got != code {
		s.t.Errorf("the exit code is %d, want %d\n%s", got, code, output)
	}
	if s.showsToken == "" && hasToken(output) {
		s.t.Errorf("the secret is in the output:\n%s", output)
	}
	return output
}

// token is the secret of the tests. No output of dale can have it, or a half of it.
const token = "s3cr3t-t0ken"

func hasToken(output string) bool {
	output += ansi.Strip(output)
	return strings.Contains(output, token[:6]) || strings.Contains(output, token[6:])
}

// perform runs dale to its end. Each act ends at once, with code 1 if failing has its words.
func (s *stage) perform(code int, failing []string, args ...string) (output string, order []string) {
	s.t.Helper()
	c := s.start(args...)
	for {
		select {
		case r := <-s.began:
			order = append(order, r.words)
			result := 0
			if slices.Contains(failing, r.words) {
				result = 1
			}
			r.end(result, "")
		case <-c.ended:
			return s.expect(c, code), order
		case <-time.After(30 * time.Second):
			s.t.Fatal("dale did not end")
		}
	}
}

// answer ends each program that begins with the answer of its words. One without an answer runs until dale stops it.
func (s *stage) answer(c *startedDale, answers map[string]func(*running)) (order []string) {
	for {
		select {
		case r := <-s.began:
			order = append(order, r.words)
			if answer := answers[r.words]; answer != nil {
				answer(r)
			}
		case <-c.ended:
			return order
		}
	}
}

func gives(code int, output string) func(*running) {
	return func(r *running) { r.end(code, output) }
}

func expectOrder(t *testing.T, got []string, want ...string) {
	t.Helper()
	if !slices.Equal(got, want) {
		t.Errorf("the programs ran as %q, want %q", got, want)
	}
}

func expectText(t *testing.T, output, want string) {
	t.Helper()
	if !strings.Contains(output, want) {
		t.Errorf("the output has no %q:\n%s", want, output)
	}
}
