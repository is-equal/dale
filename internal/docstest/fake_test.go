package docstest

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"
)

// scriptVariable makes the test binary act as a fake program. dale passes it on to each program.
const scriptVariable = "DALE_SITETEST_SCRIPT"

// noSuchCall is the exit code of a fake program that dale called with other words than the page has.
const noSuchCall = 99

// rule is the answer of one fake program to one command line.
type rule struct {
	Program string
	Args    []string // "*" takes one word, "**" takes the rest
	Stdout  string
	Stderr  string
	Exit    int
	Once    bool // the text is printed by the first matching call only
	Stay    bool // the program runs until it is stopped
}

func TestMain(m *testing.M) {
	if script := os.Getenv(scriptVariable); script != "" {
		os.Exit(actAsProgram(script, os.Args, os.Stdout, os.Stderr))
	}
	os.Exit(m.Run())
}

func actAsProgram(script string, command []string, stdout, stderr io.Writer) int {
	text, err := os.ReadFile(script)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return noSuchCall
	}
	var rules []rule
	if err := json.Unmarshal(text, &rules); err != nil {
		fmt.Fprintln(stderr, err)
		return noSuchCall
	}
	name := strings.TrimSuffix(filepath.Base(command[0]), ".exe")
	for i, r := range rules {
		if r.Program != name || !argsMatch(r.Args, command[1:]) {
			continue
		}
		if !r.Once || isFirstCall(script+"."+strconv.Itoa(i)) {
			fmt.Fprint(stdout, r.Stdout)
			fmt.Fprint(stderr, r.Stderr)
		}
		if r.Stay {
			// A limit, so that no fake outlives the tests when dale fails to stop it.
			time.Sleep(30 * time.Second)
		}
		return r.Exit
	}
	fmt.Fprintf(stderr, "the page has no call %q\n", append([]string{name}, command[1:]...))
	return noSuchCall
}

func isFirstCall(mark string) bool {
	file, err := os.OpenFile(mark, os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return false
	}
	return file.Close() == nil
}

func argsMatch(pattern, args []string) bool {
	for i, word := range pattern {
		if word == "**" {
			return true
		}
		if i >= len(args) || (word != "*" && word != args[i]) {
			return false
		}
	}
	return len(pattern) == len(args)
}

// installProgram puts the test binary at path, under the name of a program.
func installProgram(path string) error {
	self, err := os.Executable()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	if runtime.GOOS != "windows" {
		return os.Symlink(self, path)
	}
	if err := os.Link(self, path+".exe"); err == nil {
		return nil
	}
	bytes, err := os.ReadFile(self)
	if err != nil {
		return err
	}
	return os.WriteFile(path+".exe", bytes, 0o700)
}

func TestAFakeProgramAnswersByItsNameAndItsWords(t *testing.T) {
	dir := t.TempDir()
	program := filepath.Join(dir, "npm")
	if err := installProgram(program); err != nil {
		t.Fatal(err)
	}
	script := filepath.Join(dir, "script.json")
	rules := []rule{{Program: "npm", Args: []string{"test"}, Stdout: "12 passed\n", Exit: 3, Once: true}}
	text, err := json.Marshal(rules)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(script, text, 0o600); err != nil {
		t.Fatal(err)
	}
	run := func(word string) (string, int) {
		cmd := exec.Command(program, word)
		cmd.Env = append(os.Environ(), scriptVariable+"="+script)
		output, _ := cmd.Output()
		return string(output), cmd.ProcessState.ExitCode()
	}

	if output, code := run("test"); output != "12 passed\n" || code != 3 {
		t.Fatalf("got %q %d", output, code)
	}
	if output, code := run("test"); output != "" || code != 3 {
		t.Fatalf("the text is printed once, got %q %d", output, code)
	}
	if _, code := run("ci"); code != noSuchCall {
		t.Fatalf("a call that the page does not have ends with %d", code)
	}
}
