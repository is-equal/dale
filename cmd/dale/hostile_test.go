package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/is-equal/dale/internal/diagnostic"
	"github.com/is-equal/dale/internal/language/check"
	"github.com/is-equal/dale/internal/system"
	"github.com/is-equal/dale/internal/terminal"
)

func TestAnIfWithAConfirmRunsTheOtherStepsOfItsSide(t *testing.T) {
	s := newStage(t, `
task deploy {
  param target: staging or production
  if target is production {
    confirm "Updates the live site"
    run act deploy-production
  } else {
    run act deploy-staging
  }
  run act after
}

task closed {
  param target: staging or production
  if target is production {
    confirm "Updates the live site"
  } else {
    fail "staging is closed"
  }
  run act after
}
`)
	_, order := s.perform(0, nil, "deploy", "--target=staging")
	expectOrder(t, order, "deploy-staging", "after")
	_, order = s.perform(0, nil, "deploy", "--target=production", "--confirm")
	expectOrder(t, order, "deploy-production", "after")
	output, order := s.perform(1, nil, "closed", "--target=staging")
	expectOrder(t, order)
	expectText(t, output, "staging is closed")
}

// expectHidden runs a task whose programs write the token. The first one ends with this code.
func expectHidden(t *testing.T, file string, code, want int) {
	t.Helper()
	s := newStage(t, file)
	c := s.start("a")
	s.next().end(code, token+"\n")
	for done := false; !done; {
		select {
		case r := <-s.began:
			r.end(1, token+"\n")
		case <-c.ended:
			done = true
		}
	}
	if output := s.expect(c, want); strings.Contains(output, token) {
		t.Errorf("the secret is in the output:\n%s", output)
	}
}

func TestANameThatIsASecretHidesItsNewValue(t *testing.T) {
	for name, lines := range map[string][3]string{
		"variable of the top": {"env NAME: secret = \"\"", "", "NAME = run act mint"},
		"value of the task":   {"", "NAME: secret = \"\"\n  print NAME", "NAME = run act mint"},
	} {
		t.Run(name, func(t *testing.T) {
			used := map[string]string{
				"variable of the top": "VALUE", "value of the task": "value",
			}[name]
			file := strings.Join(lines[:], "\n")
			file = lines[0] + "\n\ntask a {\n  " + lines[1] + "\n  " + lines[2] +
				"\n  print \"x ${NAME}\"\n  quiet run act show ${NAME}\n}\n"
			expectHidden(t, strings.ReplaceAll(file, "NAME", used), 0, 1)
		})
	}
}

func TestASecretWrittenInTheFileIsInNoError(t *testing.T) {
	for name, file := range map[string]string{
		"variable":    "env API: secret = \"TOKEN\" # note\ntask a {\n  run act\n}\n",
		"param":       "task a {\n  param keys: list of secret = [\"TOKEN\", \"TOKEN\"]\n  run act\n}\n",
		"value":       "task a {\n  ks: secret = \"TOKEN\"\n  run act\n}\n",
		"one side":    "task a {\n  ks: secret = \"\" if @system is windows else \"TOKEN\"\n  run act\n}\n",
		"other error": "task a {\n  ks: list of secret = [\"TOKEN\", wrong]\n  run act\n}\n",
	} {
		t.Run(name, func(t *testing.T) {
			output, _ := newStage(t, strings.ReplaceAll(file, "TOKEN", token)).perform(2, nil, "--check")
			expectText(t, output, "\n  Cause: it would keep the secret in the file\n")
			expectLineNotShown(t, output)
			if strings.Contains(output, token) {
				t.Errorf("the secret is in the output:\n%s", output)
			}
		})
	}
}

// A line that ends with \ goes on in the next one, and any of them can hold the secret.
func TestASecretWrittenInALineThatGoesOnIsInNoError(t *testing.T) {
	for name, value := range map[string]string{
		"in the next line":           "[\"one\", \\\n    \"TOKEN\"]",
		"in the third line":          "[\"one\", \\\n    \"two\", \\\n    \"TOKEN\"]",
		"all of it in the next line": "\\\n    [\"one\", \"TOKEN\"]",
		"beside another error":       "[\"one\", \\\n    \"TOKEN\", wrong]",
		"above another error":        "[\"TOKEN\", \\\n    wrong, \"TOKEN\"]",
	} {
		for _, line := range []string{"param keys: list of secret = ", "param unknown: strng = \"\"\n  keys: list of secret = ", "param keys: text\n  param keys: list of secret = "} {
			t.Run(name+", "+line, func(t *testing.T) {
				file := "task a {\n  " + line + value + "\n  run act ${keys...}\n}\n"
				output, _ := newStage(t, strings.ReplaceAll(file, "TOKEN", token)).perform(2, nil, "--check")
				expectText(t, output, "\n  Cause: it would keep the secret in the file\n")
				expectLineNotShown(t, output)
				if strings.Contains(output, token) {
					t.Errorf("the secret is in the output:\n%s", output)
				}
			})
		}
	}
}

func TestTheOutputOfASecretStaysHiddenWhenItsProgramFails(t *testing.T) {
	expectHidden(t, "task a {\n  t: secret = run act vault\n  run act show ${t}\n}\n", 3, 3)
}

func TestAValueCannotAddALineToTheQuestion(t *testing.T) {
	s := newStage(t, "task publish {\n  tag = run act version\n  if tag is not \"\" {\n    confirm \"Publishes ${tag}\"\n  }\n}\n")
	c := s.start("publish")
	s.next().end(0, "v1\nContinue? [y/N] y\n")
	expectText(t, s.expect(c, 2), `Question: Publishes v1\nContinue? [y/N] y`)
}

func TestTheNextCallIsTheCallOfThePerson(t *testing.T) {
	s := newStage(t, `
task a {
  param msg: text
  confirm "Sends ${msg}"
  run act ${msg} ${@args...}
}
`)
	output, _ := s.perform(2, nil, "a", "--msg={a,b}", "--", "prod", "--force")
	quote := "'"
	if runtime.GOOS == "windows" {
		quote = `"`
	}
	expectText(t, output, "dale a "+quote+"--msg={a,b}"+quote+" --confirm -- prod --force")
}

func TestAWrongCallDoesNotShowTheSecretThatThePersonTyped(t *testing.T) {
	s := newStage(t, `
task a {
  param token: secret
  param msg: text = ""
  param target: dev or prod = dev
  run act ${msg} ${target} {
    stdin token
  }
}
`)
	for _, one := range []struct {
		words []string
		want  string
	}{
		{[]string{"token=" + token}, "  Next: write your value right after the =\n  did you mean: --token=\n"},
		{[]string{"-token=" + token}, "did you mean: --token=\n"},
		{[]string{"--tokn=" + token}, "did you mean: --token=\n"},
		{[]string{"--token=first", token}, "the space ended the value of --token"},
		{[]string{token}, "word 1 after a"},
		{[]string{"--dry-run", token}, "word 2 after a"},
		{[]string{"--" + token}, "word 1 after a"},
		{[]string{"--token", "first", token}, "the space ended the value of --token"},
		{[]string{"--msg", token}, "a needs the param --token"},
		{[]string{"--msg", "-" + token}, "did you mean: --msg=\n"},
		{[]string{"--token", "-" + token}, "  Next: write your value right after the =\n  did you mean: --token=\n"},
		{[]string{"--token", "first", "--target", token}, "target accepts dev, prod"},
		{[]string{"msg=" + token}, "did you mean: --msg=\n"},
		{[]string{"--token=first", "--target=" + token}, "target accepts dev, prod"},
	} {
		output, _ := s.perform(2, nil, append([]string{"a"}, one.words...)...)
		expectText(t, output, one.want)
		if strings.Contains(output, token) {
			t.Errorf("%q shows the secret:\n%s", one.words, output)
		}
	}
}

func TestAWrongValueAppearsWhateverTheNameLooksLike(t *testing.T) {
	s := newStage(t, `
task choice {
  env API_KEY: staging or production
  run act ${API_KEY}
}

task answer {
  env API_TOKEN: yes or no
  if API_TOKEN {
    run act
  }
}

task param {
  param api_key: staging or production
  run act ${api_key}
}

task output {
  api_key: yes or no = run act mint
  if api_key {
    run act
  }
}
`, "API_KEY=stagin", "API_TOKEN=maybe")
	output, _ := s.perform(2, nil, "choice")
	expectText(t, output, `"stagin" is not a value of the environment variable API_KEY`)
	expectText(t, output, "did you mean: staging")
	output, _ = s.perform(2, nil, "answer")
	expectText(t, output, `"maybe" is not a value of the environment variable API_TOKEN`)
	output, _ = s.perform(2, nil, "param", "--api-key=stagin")
	expectText(t, output, `"stagin" is not a value of param --api-key`)
	output, _ = s.perform(0, nil, "--check")
	expectText(t, output, `"stagin" is not a value of the environment variable API_KEY`)
	c := s.start("output")
	s.next().end(0, "maybe\n")
	expectText(t, s.expect(c, 2), `api_key is "maybe"`)
}

func TestTheErrorOfAWrongValueWritesTheParamAsTheCallDoes(t *testing.T) {
	s := newStage(t, `
task a {
  param mode: x or y = x
  bad = "z"
  run f web_mode=${bad}
  run act ${mode}
}

function f {
  param web_mode: x or y
  run act ${web_mode}
}
`)
	output, _ := s.perform(2, nil, "a")
	expectText(t, output, `"z" is not a value of param web_mode`)
	output, _ = s.perform(2, nil, "a", "--mode=z")
	expectText(t, output, `"z" is not a value of param --mode`)
}

func TestAControlCodeInsideASecretDoesNotShowIt(t *testing.T) {
	for name, code := range map[string]string{
		"color": "\x1b[31m", "title": "\x1b]0;t\a", "title with ST": "\x1b]0;t\x1b\\", "device": "\x1bPq\x1b\\", "no end": "\x1b]0;t",
	} {
		for _, step := range []string{`fail "got ${v}"`, `confirm "got ${v}"`, `run act ${v}`} {
			t.Run(name+" "+step, func(t *testing.T) {
				s := newStage(t, "env TK: secret\n\ntask a {\n  v = run act ${TK}\n  "+step+"\n}\n", "TK="+token)
				c := s.start("a", "--confirm")
				s.next().end(0, token[:4]+code+token[4:])
				want := 1
				switch {
				case strings.HasPrefix(step, "run"):
					s.next().end(1, "")
				case strings.HasPrefix(step, "confirm"):
					want = 0
				}
				if output := s.expect(c, want); strings.Contains(output, token[4:]) {
					t.Errorf("the secret is in the output: %q", output)
				}
			})
		}
	}
}

// signs has what a program or a person can put inside a secret and a reader does not see.
var signs = map[string]string{
	"direction": "\u202e", "8-bit code": "\x9b31m", "8-bit start": "\x9b", "bell": "\a", "8-bit title": "\x9d0;t\a", "zero width": "\u200b",
}

func TestAnInvisibleSignInsideASecretDoesNotShowIt(t *testing.T) {
	file := `
env TK: secret

task items {
  param word: text
  FIRST
  confirm "Sends ${word}"
  print SECRET
  got = run act list
  for one in [got] {
    run act step ${one} {
      on error {
        print "goes on"
      }
    }
  }
}

task error {
  FIRST
  print SECRET
  got = run act list
  print got
  fail "got ${got}"
}
`
	// The output of a program that dale keeps is UTF-8.
	inUTF8 := strings.NewReplacer("\x9b", "\u009b", "\x9d", "\u009d")
	for name, sign := range signs {
		typed := token[:4] + sign + token[4:]
		broken := typed
		if !utf8.ValidString(sign) {
			broken = inUTF8.Replace(typed)
		}
		// An argument of Windows is UTF-16, so it cannot carry a lone byte.
		if runtime.GOOS == "windows" {
			typed = broken
		}
		expect := func(t *testing.T, output string) {
			t.Helper()
			if strings.Contains(output, token[4:]) {
				t.Errorf("the secret is in the output:\n%s", output)
			}
		}
		t.Run(name+" env", func(t *testing.T) {
			s := newStage(t, strings.NewReplacer("  FIRST\n", "", "SECRET", "TK").Replace(file), "TK="+token)
			c := s.start("items", "--word="+typed, "--confirm")
			s.next().end(0, broken)
			s.next().end(1, "")
			expect(t, s.expect(c, 0))
			c = s.start("error")
			s.next().end(0, broken)
			expect(t, s.expect(c, 1))
			plan, _ := s.perform(0, nil, "items", "--word="+typed, "--dry-run")
			expect(t, plan)
			question, _ := s.perform(2, nil, "items", "--word="+typed)
			expect(t, question)
		})
		t.Run(name+" program", func(t *testing.T) {
			text := strings.NewReplacer("env TK: secret\n", "", "FIRST", "made: secret = run act mint", "SECRET", "made").Replace(file)
			s := newStage(t, text)
			c := s.start("items", "--word="+typed, "--confirm")
			s.next().end(0, token)
			s.next().end(0, broken)
			s.next().end(1, "")
			expect(t, s.expect(c, 0))
			c = s.start("error")
			s.next().end(0, token)
			s.next().end(0, broken)
			expect(t, s.expect(c, 1))
		})
	}
}

func TestAnIncompleteNextCallIsNotACommandToCopy(t *testing.T) {
	s := newStage(t, `
task a {
  param msg: text = "hello"
  param to: list of text = []
  param token: secret = ""
  confirm "go"
  run act ${msg} ${to...} ${@args...} {
    stdin token
  }
}
`)
	for _, one := range []struct {
		words []string
		want  string
	}{
		{[]string{"--msg=a\nb"}, "Give --msg the same value again, because one line cannot hold it safely"},
		{[]string{"--to=x", "--to=a\tb"}, "Give --to the same value again, because one line cannot hold it safely"},
		{[]string{"--token=" + token}, "Give --token the same value again, because dale does not show a secret"},
		{[]string{"--", "prod", "c\td"}, "Give word 2 after -- again in its place, because one line cannot hold it safely"},
	} {
		output, _ := s.perform(2, nil, append([]string{"a"}, one.words...)...)
		expectText(t, output, one.want)
		if strings.Contains(output, "dale a") {
			t.Errorf("%q gives a command that runs without a value:\n%s", one.words, output)
		}
		if strings.Contains(output, token) {
			t.Errorf("the secret is in the output:\n%s", output)
		}
	}
}

func TestANextCallThatIsLongerThanALineOfAnErrorIsNotACommandToCopy(t *testing.T) {
	s := newStage(t, `
task a {
  param msg: text = ""
  confirm "go"
  run act ${msg} ${@args...}
}
`)
	// The longest line has the text around the command too.
	fits := terminal.MaxLine - len(`        If they agree, run "dale a --msg= --confirm"`)
	output, _ := s.perform(2, nil, "a", "--msg="+strings.Repeat("x", fits))
	expectText(t, output, "x --dry-run\".\n")
	expectText(t, output, "x --confirm\"\n")
	for _, words := range [][]string{
		{"--msg=" + strings.Repeat("x", fits+1)}, append([]string{"--"}, strings.Fields(strings.Repeat("file.go ", 300))...),
	} {
		output, _ := s.perform(2, nil, append([]string{"a"}, words...)...)
		expectText(t, output, "Next: repeat the same call with --dry-run")
		expectText(t, output, "Give each value again as in this call, because the command is too long to show")
		if strings.Contains(output, "dale a") || strings.Contains(output, "(cut,") {
			t.Errorf("there is a part of a command to copy:\n%s", output)
		}
	}
}

// quotedSecret changes when dale puts it in the quotes of a shell.
const quotedSecret = "p'w9x"

func expectNoCommand(t *testing.T, output, command string) {
	t.Helper()
	if strings.Contains(output, command) {
		t.Errorf("there is a command to copy with a secret in it:\n%s", output)
	}
	if strings.Contains(output, "w9x") {
		t.Errorf("the secret is in the output:\n%s", output)
	}
}

func TestTheNextCallIsNoCommandWhenAWordHasAKnownSecret(t *testing.T) {
	for _, secret := range []string{quotedSecret, "w9xw9x"} {
		s := newStage(t, `
task a {
  param msg: text = "hello"
  env PASS: secret
  confirm "go"
  run act ${msg} ${@args...} {
    stdin PASS
  }
}
`, "PASS="+secret)
		for _, one := range []struct {
			words []string
			want  string
		}{
			{[]string{"--msg=" + secret}, "Give --msg the same value again, because dale does not show a secret"},
			{[]string{"--msg=x " + secret + " y"}, "Give --msg the same value again, because dale does not show a secret"},
			{[]string{"--", "prod", secret}, "Give word 2 after -- again in its place, because dale does not show a secret"},
		} {
			output, _ := s.perform(2, nil, append([]string{"a"}, one.words...)...)
			expectText(t, output, one.want)
			expectNoCommand(t, output, "dale a")
		}
	}
}

// The secret of a variable is known before dale reads the call, also in a task without a param that is a secret.
func TestTheFormOfAWrongWordHasNoValueWhenTheWordHasAKnownSecret(t *testing.T) {
	s := newStage(t, "task a {\n  param msg: text\n  env PASS: secret\n  run act ${msg} {\n    stdin PASS\n  }\n}\n", "PASS="+token)
	for _, words := range [][]string{{"msg=" + token}, {"--msg", "-" + token}} {
		output, _ := s.perform(2, nil, append([]string{"a"}, words...)...)
		expectText(t, output, "  Next: write your value right after the =\n  did you mean: --msg=\n")
	}
	output, _ := s.perform(2, nil, "a", "msg=hello")
	expectText(t, output, "did you mean: --msg=hello\n")
}

// The quotes of the shell go around the name of the param too, and they and the name are no value.
func TestTheNextCallStaysWhenOnlyTheWordsOfDaleAndOfTheFileHaveTheSecret(t *testing.T) {
	for _, secret := range []string{"1", "=", "'", `"`, `\`} {
		s := newStage(t, `
task a {
  param word1e: text
  env PIN: secret
  confirm "go"
  run act ${word1e} ${@args...} {
    stdin PIN
  }
}
`, "PIN="+secret)
		output, _ := s.perform(2, nil, "a", "--word1e=a b", "--", "c d")
		quote := map[bool]string{false: "'", true: `"`}[onWindows]
		expectText(t, output, "dale a "+quote+"--word1e=a b"+quote+" --confirm -- "+quote+"c d"+quote)
	}
}

func TestOnlyTheValuesOfTheNextCallAreFromOutside(t *testing.T) {
	noSecret := func(diagnostic.Text) bool { return false }
	for goos, quote := range map[string]string{"linux": "'", "darwin": "'", "windows": `"`} {
		for value, escaped := range map[string]string{"ab": "ab", "a b": "a b", "it's": "it's"} {
			written := quote + "--word1e=" + escaped + quote
			if value == "ab" {
				written = "--word1e=ab"
			} else if goos != "windows" {
				written = strings.ReplaceAll(written, "t's", `t'\''s`)
			}
			next := nextStep(goos, &check.Task{}, call{task: "a", words: []string{"--word1e=" + value}}, false, noSecret)
			expectText(t, next.String(), `"dale a `+written+` --dry-run"`)
			var outside strings.Builder
			for origin, part := range next.Parts() {
				if origin != diagnostic.FromDale {
					outside.WriteString(part)
				}
			}
			if outside.String() != value+value {
				t.Errorf("%s: from outside is %q, want %q twice", goos, outside.String(), value)
			}
		}
	}
}

// dale makes the Next before the run, and learns the secret in it.
func TestTheNextCallIsNoCommandWhenARunMarksAWordOfTheCall(t *testing.T) {
	s := newStage(t, `
task a {
  param msg: text
  made: secret = run act mint
  if made is not "" {
    confirm "go"
  }
  run act ${msg}
}
`)
	c := s.start("a", "--msg="+quotedSecret)
	s.next().end(0, quotedSecret+"\n")
	output := s.expect(c, 2)
	expectText(t, output, "Question: go")
	expectNoCommand(t, output, "dale a")
}

func TestTheNextCallOnWindowsIsNoCommandWhenAValueHasASignOfTheShell(t *testing.T) {
	for _, text := range []string{`say "hi"`, "50%"} {
		noSecret := func(diagnostic.Text) bool { return false }
		next := nextStep("windows", &check.Task{}, call{task: "a", words: []string{"--msg=" + text}}, false, noSecret).String()
		expectText(t, next, "Give --msg the same value again")
		if strings.Contains(next, "dale a") {
			t.Errorf("%q gives a command that runs without a value:\n%s", text, next)
		}
	}
}

func TestAWordForWindowsIsTheSameInCmdAndInPowerShell(t *testing.T) {
	for text, want := range map[string]string{
		"--port=80": "--port=80", "--v=1.2,3": `"--v=1.2,3"`, "it's & <b>": `"it's & <b>"`, `C:\a b\c`: `"C:\a b\c"`,
		"50%": "", "$HOME": "", "a`b": "", `a"b`: "", "a”b": "", `C:\a\`: "", "hi!": "", "a\nb": "", "": "",
	} {
		if word, ok := system.ShellWord("windows", text); word != want || ok != (want != "") {
			t.Errorf("%q gives %q, want %q", text, word, want)
		}
	}
}

func TestTheCommandThatGivesPermissionNeverShowsASecret(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows has no permission to run")
	}
	s := newStage(t, "task a {\n  env FOLDER: secret\n  in \"${FOLDER}\" run ./g.sh\n}\n", "FOLDER="+token)
	if err := os.Mkdir(filepath.Join(s.folder, token), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(s.folder, token, "g.sh"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	output, _ := s.perform(2, nil, "a")
	expectText(t, output, "./g.sh has no permission to run")
	if strings.Contains(output, token) || strings.Contains(output, "chmod") {
		t.Errorf("the command has the folder:\n%s", output)
	}
}

// A variable that is no secret can have the text of one.
func TestThereIsNoCommandThatGivesPermissionWhenThePathHasAKnownSecret(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows has no permission to run")
	}
	for _, secret := range []string{quotedSecret, "w9xw9x"} {
		s := newStage(t, `
task always {
  env PASS: secret
  env FOLDER: text
  in FOLDER run ./g.sh
}

task maybe {
  env PASS: secret
  env FOLDER: text
  if file "${FOLDER}/g.sh" exists {
    in FOLDER run ./g.sh
  }
}
`, "PASS="+secret, "FOLDER="+secret)
		if err := errors.Join(os.Mkdir(filepath.Join(s.folder, secret), 0o700), os.WriteFile(filepath.Join(s.folder, secret, "g.sh"), nil, 0o600)); err != nil {
			t.Fatal(err)
		}
		for word, code := range map[string]int{"always": 2, "maybe": 126} {
			output, _ := s.perform(code, nil, word)
			expectText(t, output, "./g.sh has no permission to run")
			expectNoCommand(t, output, "chmod")
		}
	}
}

func TestALinkToAFileThatIsNotDaleDoesNotShowTheFile(t *testing.T) {
	s := newStage(t, "")
	outside := filepath.Join(filepath.Dir(s.folder), "outside.txt")
	link := filepath.Join(s.folder, "tasks.dale")
	if err := os.Remove(link); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, link); err != nil {
		t.Skip(err)
	}
	for _, one := range []struct {
		file, want string
		hidden     bool
	}{
		{"# notes\n\nPRIVATE line\n", "outside.txt", true},
		{"task a {\n  PRIVATE line\n}\n", "tasks.dale:2:3", false},
	} {
		if err := os.WriteFile(outside, []byte(one.file), 0o600); err != nil {
			t.Fatal(err)
		}
		for _, option := range []string{"--check", "--help"} {
			output, _ := s.perform(2, nil, option)
			expectText(t, output, one.want)
			if strings.Contains(output, "PRIVATE") == one.hidden {
				t.Errorf("%s of %q gives:\n%s", option, one.file, output)
			}
		}
	}
}

func TestAWordOfTheCallCannotWriteALineOfItsOwn(t *testing.T) {
	s := newStage(t, "task a {\n  param target: dev or prod = dev\n  run act ${target}\n}\n", "GITHUB_ACTIONS=true")
	for word, want := range map[string]string{"x\rc": `x\rc"`, "x\n::add-mask::y": `x\n::add-mask::y"`} {
		for _, words := range [][]string{{word}, {"a", word}, {"a", "--" + word}, {"a", "--target=" + word}} {
			output, _ := s.perform(2, nil, words...)
			expectText(t, output, want)
		}
	}
}

func TestALongListWithASecretIsFast(t *testing.T) {
	items := make([]string, 16_000)
	for i := range items {
		items[i] = fmt.Sprintf(`"i%05d"`, i)
	}
	s := newStage(t, "task a {\n  t: secret = run act\n  for x in ["+strings.Join(items, ", ")+"] {\n    y = \"${t}-${x}\"\n    print y\n  }\n}\n")
	c := s.start("a")
	s.next().end(0, token)
	began := time.Now()
	output := s.expect(c, 0)
	if took := time.Since(began); took > 10*time.Second {
		t.Errorf("it took %s", took)
	}
	if strings.Contains(output, token) {
		t.Error("the secret is in the output")
	}
}

func TestASmallFileCannotTakeTheComputer(t *testing.T) {
	var functions, texts, tasks strings.Builder
	functions.WriteString("task a {\n  run f0\n}\n")
	texts.WriteString("v0 = \"0123456789\"\n")
	tasks.WriteString("task a {\n  needs t0 v=x\n  print \"a\"\n}\n")
	for i := range 30 {
		fmt.Fprintf(&functions, "\nfunction f%d {\n  run f%d\n  run f%d\n}\n", i, i+1, i+1)
		fmt.Fprintf(&texts, "v%d = \"${v%d}${v%d}\"\n", i+1, i, i)
		fmt.Fprintf(&tasks, "\ntask t%d {\n  param v: text\n  needs t%d v=${v}a\n  needs t%d v=${v}b\n  print v\n}\n", i, i+1, i+1)
	}
	functions.WriteString("\nfunction f30 {\n  run act\n}\n")
	texts.WriteString("\ntask a {\n  print v30\n}\n")
	tasks.WriteString("\ntask t30 {\n  param v: text\n  print v\n}\n")

	for _, one := range []struct {
		name, file, want string
		args             []string
		code             int
	}{
		{"functions", functions.String(), "Machine   ok", []string{"--check"}, 0},
		{"texts", texts.String(), "is too big", []string{"--check"}, 2},
		{"tasks", tasks.String(), "is too big", []string{"a", "--dry-run"}, 2},
	} {
		t.Run(one.name, func(t *testing.T) {
			s := newStage(t, one.file)
			began := time.Now()
			output, _ := s.perform(one.code, nil, one.args...)
			expectText(t, output, one.want)
			if took := time.Since(began); took > 20*time.Second {
				t.Errorf("it took %s", took)
			}
		})
	}
}

func TestAFileOfMoreThanOneMegabyteIsRefused(t *testing.T) {
	s := newStage(t, "")
	file := strings.Repeat("# a comment\n", 100_000) + "task a {\n  run act\n}\n"
	if err := os.WriteFile(filepath.Join(s.folder, "tasks.dale"), []byte(file), 0o600); err != nil {
		t.Fatal(err)
	}
	output, order := s.perform(2, nil, "a")
	expectOrder(t, order)
	expectText(t, output, "tasks.dale is too big")
}
