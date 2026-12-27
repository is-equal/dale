package main

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/x/ansi"
)

// secretSource is a way to get a secret. The secret is always the token.
type secretSource struct {
	name              string
	top, header, line string // what the file has: at the top, at the start of the task, and before its steps
	value             string // the name that holds the secret
	shown             string // how dale writes the secret, ${value} if it is empty
	word, env, pipe   string // what the call gives, without the token
	// late tells that dale knows the secret only after a step, so it cannot hide the token before that.
	late bool
	// everyView is for a few sources, because a view gets the token and does not know its source.
	everyView bool
	// belowNeeds tells that dale refuses the line above a needs.
	belowNeeds bool
}

var secretSources = []secretSource{
	{name: "a param", header: "param made: secret", value: "made", word: "--made=", everyView: true},
	{name: "a param of the type text", top: "env MADE: secret", header: "param open: text = MADE", value: "open", shown: "${MADE}", env: "MADE="},
	{name: "a variable", header: "env MADE: secret", value: "MADE", env: "MADE="},
	{name: "a variable of the top", top: "env MADE: secret", value: "MADE", env: "MADE="},
	{name: "a variable of the type text", header: "env MADE: secret\n  env OPEN: text = MADE", value: "OPEN", shown: "${MADE}", env: "MADE="},
	{name: "a value of the type text", header: "env MADE: secret", line: "open: text = MADE", value: "open", env: "MADE="},
	{name: "a param of a function", top: "function same {\n  param open: text\n  return open\n}", header: "env MADE: secret",
		line: "open = run same open=${MADE}", value: "open", env: "MADE="},
	{name: "a text with a secret", header: "env MADE: secret", line: `url = "x${MADE}"`, value: "url", shown: "x${MADE}", env: "MADE="},
	{name: "a program", line: "made: secret = run act mint", value: "made", late: true, everyView: true},
	{name: "a program, for a variable", line: "made: secret = run act mint\n  env API_KEY = made", value: "API_KEY", shown: "${made}", late: true,
		belowNeeds: true},
	{name: "the pipe", line: "made: secret = @pipe", value: "made", pipe: "\n", late: true, everyView: true},
	{name: "a part of a secret", header: "env MADE: secret", line: "part = text MADE extract /^Bearer (.+)$/", value: "part", shown: "${MADE}",
		env: "MADE=Bearer ", late: true},
	{name: "a function", top: "function part {\n  env MADE: secret\n  found = text MADE extract /^Bearer (.+)$/\n  return found\n}",
		line: "part = run part", value: "part", shown: "${MADE}", env: "MADE=Bearer ", late: true},
}

// secretExit is a way for a text to leave dale. VALUE is the name that holds the secret, and SHOWN is how dale writes
// it. The program tell writes the token, so a value that it gives is not a secret for the file, and dale writes ***.
type secretExit struct {
	name  string
	needs string
	steps string
	tasks string // the other tasks
	args  string
	code  int
	want  string
	early bool // the text appears before dale knows a late secret
	// live is what the live view shows while a program or a question waits, if that is another exit.
	live     string
	liveCode int
}

const (
	inParallel = "needs parallel {\n    b\n    c\n  }"
	// The line of the secret goes above the needs, so that dale knows a late secret before the other tasks write.
	knownFirst = "confirm \"Go?\"\n  run act ${VALUE}"
	taskC      = "task c {\n  run act\n}\n"
)

func taskB(steps string) string { return "task b {\n  " + steps + "\n}\n\n" + taskC }

var secretExits = []secretExit{
	{name: "print", steps: `print "value: ${VALUE}"`, want: "value: SHOWN"},
	{name: "print of an output", steps: "got = run act tell\n  print got\n  run act ${VALUE}", want: "it is ***"},
	{name: "a header of an item", steps: "for one in [VALUE, \"b\"] {\n    print one\n  }", want: "SHOWN  1 of 2"},

	{name: "a quiet program that fails", steps: "quiet run act break ${VALUE}", code: 1, want: "it is ***\n"},
	{name: "a quiet program that fails without an end of line", steps: "quiet run act break-open ${VALUE}", code: 1, want: "it is ***\n"},
	{name: "a program that gives a value and fails", steps: "got = run act break ${VALUE}\n  print got", code: 1, want: "it is ***\n"},
	{name: "a parallel task", needs: inParallel, steps: knownFirst, tasks: taskB("run act tell"), args: "--confirm", want: "it is ***\n"},
	{name: "a parallel task without an end of line", needs: inParallel, steps: knownFirst, tasks: taskB("run act tell-open waits"),
		args: "--confirm", want: "it is ***\n", live: "b | it is ***"},
	{name: "a parallel task that fails", needs: inParallel, steps: knownFirst, tasks: taskB("run act break"), args: "--confirm", code: 1,
		want: "it is ***\n"},
	{name: "a parallel print", needs: inParallel, steps: knownFirst, tasks: taskB("got = run act tell\n  print got"), args: "--confirm",
		want: "it is ***\n"},

	{name: "fail", steps: `fail "no ${VALUE}"`, code: 1, want: "error: no SHOWN"},
	{name: "fail with @output", steps: "quiet run act break ${VALUE} {\n    on error {\n      fail \"no, ${@output}\"\n    }\n  }", code: 1,
		want: "error: no, it is ***"},
	{name: "the error of a program", steps: "for one in [VALUE] {\n    run act fail ${one}\n  }", code: 1, want: `Cause: one is "SHOWN"`},
	{name: "the error of a missing folder", steps: "in \"${VALUE}\" run act", code: 2, want: "the folder SHOWN does not exist"},
	{name: "the error of a missing file", steps: "got = file VALUE read\n  print got", code: 2, want: "SHOWN does not exist"},
	{name: "the error of a wrong value", steps: "kind: yes or no = VALUE\n  if kind {\n    run act\n  }", code: 2, want: `kind is "SHOWN"`},

	{name: "a question", steps: "got = run act tell\n  confirm \"Sends ${got}\"\n  run act ${VALUE}", code: 2, want: "Question: Sends ${got}",
		live: "Sends it is ***", liveCode: 1},
	{name: "an approval", steps: "got = run act tell\n  confirm \"Sends ${got}\"\n  run act ${VALUE}", args: "--confirm",
		want: `confirmed by --confirm: a, "Sends it is ***"`},
	{name: "the next call", steps: "confirm \"Go?\"\n  run act ${VALUE} ${word}", args: "--word=TOKEN", code: 2, want: "--dry-run", early: true,
		live: "Go?", liveCode: 1},
	{name: "a dry run", steps: "run act ${VALUE} ${word}", args: "--word=TOKEN --dry-run", want: " ***\n", early: true},

	{name: "the params in the summary", steps: "print word\n  run act ${VALUE}", args: "--word=TOKEN", want: "word=***", early: true},
	{name: "the name of a task that runs twice", needs: "needs parallel {\n    b word=${word}\n    b word=\"x\"\n  }", steps: "run act ${VALUE}",
		tasks: "task b {\n  param word: text\n  run act text ${word}\n  print \"fine\"\n}\n", args: "--word=TOKEN", want: "b word=***", early: true},
	{name: "an ignored failure", steps: "run act fail ${VALUE} {\n    on error {\n      print \"goes on\"\n    }\n  }",
		want: "1 failure ignored: act fail SHOWN"},
	{name: "a skipped step", steps: "got = run act tell\n  run act ${VALUE}\n  if got is \"x\" {\n    run act\n  }", want: `got is "it is ***", not "x"`},
	{name: "the tries of a check", steps: "check act flaky ${VALUE} {\n    interval 1ms\n    timeout 1m\n  }", want: "1 try failed before: act flaky SHOWN"},
	{name: "the live line", steps: "got = run act tell\n  for one in [got] {\n    quiet run act hold ${VALUE} ${one}\n  }", want: "a", live: "it is ***"},
}

// secretView is how dale writes: as plain text or in a terminal.
type secretView struct {
	name string
	env  []string
	live bool
}

var secretViews = []secretView{{name: "plain"}, {name: "live", live: true}, {name: "GitHub", env: []string{"CI=true", "GITHUB_ACTIONS=true"}}}

func TestNoExitOfTextShowsASecret(t *testing.T) {
	for _, source := range secretSources {
		for _, exit := range secretExits {
			if exit.early && source.late || source.belowNeeds && exit.steps == knownFirst {
				continue
			}
			views := secretViews
			if !source.everyView {
				views = views[:1]
			}
			for _, view := range views {
				t.Run(source.name+"/"+exit.name+"/"+view.name, func(t *testing.T) {
					t.Parallel()
					expectNoSecret(t, source, exit, view)
				})
			}
		}
	}
}

func expectNoSecret(t *testing.T, source secretSource, exit secretExit, view secretView) {
	env := view.env
	if source.env != "" {
		env = append(env, source.env+token)
	}
	s := newStage(t, fileOf(source, exit), env...)
	args := append([]string{"a"}, strings.Fields(strings.ReplaceAll(exit.args, "TOKEN", token))...)
	if source.word != "" {
		args = append(args, source.word+token)
	}
	var pipe io.Reader
	if source.pipe != "" {
		pipe = strings.NewReader(token + source.pipe)
	}

	want, code := exit.want, exit.code
	var c *startedDale
	var keyboard *os.File
	if !view.live {
		c = s.startWith(pipe, args...)
	} else if c, keyboard = s.startInTerminalWith(pipe, args...); exit.liveCode != 0 {
		want, code = exit.live, exit.liveCode
	}
	if keyboard != nil && exit.liveCode != 0 {
		go s.answerQuestion(c, keyboard)
	}
	tries := 0
	for done := false; !done; {
		select {
		case r := <-s.began:
			switch words := strings.Fields(r.words + " ."); words[0] {
			case "mint":
				r.end(0, token+"\n")
			case "tell":
				r.end(0, "it is "+token+"\n")
			case "text":
				r.end(0, "text\n")
			case "break":
				r.end(1, "it is "+token+"\n")
			case "break-open":
				r.end(1, "it is "+token)
			case "fail":
				r.end(1, "")
			case "flaky":
				tries++
				r.end(max(0, 2-tries), "")
			case "tell-open":
				r.end(0, "it is "+token)
				if view.live {
					s.await(c, exit.live)
				}
				r.conn.Close()
			case "hold":
				if view.live {
					s.await(c, exit.live)
				}
				r.end(0, "")
			default:
				r.end(0, "")
			}
		case <-c.ended:
			done = true
		case <-time.After(30 * time.Second):
			t.Fatal("dale did not end")
		}
	}
	shown := source.shown
	if shown == "" {
		shown = "${" + source.value + "}"
	}
	expectText(t, ansi.Strip(s.expect(c, code)), strings.ReplaceAll(want, "SHOWN", shown))
}

func fileOf(source secretSource, exit secretExit) string {
	lines := []string{source.header, exit.needs, source.line, exit.steps}
	if exit.steps == knownFirst {
		lines = []string{source.header, source.line, exit.needs, exit.steps}
	}
	if strings.Contains(exit.args, "--word") {
		lines = append([]string{"param word: text"}, lines...)
	}
	var task strings.Builder
	for _, line := range lines {
		if line != "" {
			task.WriteString("  " + line + "\n")
		}
	}
	return source.top + "\n\ntask a {\n" + strings.ReplaceAll(task.String(), "VALUE", source.value) + "}\n\n" + exit.tasks
}

func (s *stage) answerQuestion(c *startedDale, keyboard *os.File) {
	s.await(c, "Continue?")
	_, _ = keyboard.WriteString("n\n")
}

// await waits until dale writes the text in its terminal.
func (s *stage) await(c *startedDale, text string) {
	var heard strings.Builder
	limit := time.After(20 * time.Second)
	for !strings.Contains(ansi.Strip(heard.String()), text) {
		select {
		case more := <-c.heard:
			heard.WriteString(more)
		case <-c.ended:
			return
		case <-limit:
			s.t.Errorf("dale did not write %q:\n%s", text, heard.String())
			return
		}
	}
}

// Another variable or a param can have the text of a secret. Its error comes before any name has the value of the secret.
func TestAnErrorBeforeTheFirstStepHidesEachSecretThatTheCallReaches(t *testing.T) {
	s := newStage(t, `
task deploy {
  env MODE: dev or prod
  env DB_PASS: secret
  run act ${MODE}
}
task all {
  needs first
  needs second
}
task first {
  env URL: x or y
  run act ${URL}
}
task second {
  env DB_PASS: secret
  run act ok
}
task choose {
  param kind: dev or prod
  needs second
  run act ${kind}
}
task pass {
  param word: text
  needs choose kind=${word}
}
task inside {
  env URL: x or y
  run login
}
function login {
  env DB_PASS: secret
  run act ok
}
`, "DB_PASS="+token, "MODE=postgres://u:"+token+"@h", "URL=postgres://u:"+token+"@h")
	for _, one := range []struct {
		args, want string
		code       int
	}{
		{"deploy", `"postgres://u:***@h" is not a value of the environment variable MODE`, 2},
		{"all", `"postgres://u:***@h" is not a value of the environment variable URL`, 2},
		{"inside", `"postgres://u:***@h" is not a value of the environment variable URL`, 2},
		{"--check", `"postgres://u:***@h" is not a value of the environment variable URL`, 0},
		{"choose --kind=" + token, `"***" is not a value of param --kind`, 2},
		{"choose " + token, `choose has no argument ***`, 2},
		{"pass --word=" + token, `"***" is not a value of param kind`, 2},
	} {
		output, _ := s.perform(one.code, nil, strings.Fields(one.args)...)
		expectText(t, output, one.want)
	}
}

// The output of a program has no mark of a secret, so the list gives it.
func TestAnItemAddedToASecretListIsASecret(t *testing.T) {
	s := newStage(t, `
task a {
  all: list of secret = []
  made = run act mint
  list all add made
  got = run act tell
  print got
  for one in all {
    print "value: ${one}"
  }
  print all
  quiet run act tell
}
`)
	c := s.start("a")
	s.next().end(0, token+"\n")
	s.next().end(0, "before the for, "+token+"\n")
	s.next().end(1, "it is "+token+"\n")
	output := s.expect(c, 1)
	expectText(t, output, "before the for, ***")
	expectText(t, output, "value: ${all}")
	expectText(t, output, "it is ***")
}

// The first value makes the name a secret, and the new one comes from outside with no mark.
func TestANewValueFromOutsideInANameThatIsASecretIsASecret(t *testing.T) {
	const fresh = "fresh-4711"
	for name, steps := range map[string]string{
		"@output":          "  run act mint {\n    auth = @output\n  }\n",
		"@output in text":  "  run act mint {\n    auth = \"Bearer ${@output}\"\n  }\n",
		"run":              "  auth = run act mint\n",
		"another name":     "  made = run act mint\n  auth = made\n",
		"a name in a text": "  made = run act mint\n  auth = \"Bearer ${made}\"\n",
		"a function":       "  auth = run f\n",
		"a piece":          "  made = run act mint\n  for line in text made lines {\n    auth = line\n  }\n",
		"a file":           "  run act mint\n  auth = file \"made\" read\n",
	} {
		for _, set := range []string{"", "env "} {
			t.Run(set+name, func(t *testing.T) {
				file := "task a {\n  env TOKEN: secret\n  auth = \"Bearer ${TOKEN}\"\n" + steps + "  run act api ${auth}\n}\n\nfunction f {\n  made = run act mint\n  return made\n}\n"
				if set != "" {
					file = strings.NewReplacer("auth = ", "env AUTH = ", "${auth}", "${AUTH}").Replace(file)
				}
				s := newStage(t, file, "TOKEN="+token)
				if err := os.WriteFile(filepath.Join(s.folder, "made"), []byte(fresh), 0o600); err != nil {
					t.Fatal(err)
				}
				c := s.start("a")
				s.next().end(0, fresh+"\n")
				api := s.next()
				expectText(t, api.words, fresh)
				api.end(1, "")
				output := s.expect(c, 1)
				expectText(t, strings.ToLower(output), `auth is "${auth}"`)
				if name != "a file" && strings.Contains(output, fresh) {
					t.Errorf("the new secret is in the output:\n%s", output)
				}
			})
		}
	}
}

// Only the names that get a secret first are secret, so a common value before it, or beside it in a list, still appears.
func TestAValueBeforeASecretInTheSameNameStillAppears(t *testing.T) {
	s := newStage(t, `
task a {
  env TOKEN: secret
  param host: text
  url = host
  print url
  url = "${TOKEN}@${host}"
  words = [TOKEN]
  list words add host
  print words
  print url
  url = "none"
  print url
}
`, "TOKEN="+token)
	output, _ := s.perform(0, nil, "a", "--host=example")
	expectText(t, output, "example\n${TOKEN}\nexample\n${TOKEN}@example\nnone\n")
}

// dale knows the whole secret, but a program writes only a piece of it.
func TestAPieceOfASecretInAForIsASecret(t *testing.T) {
	s := newStage(t, `
task a {
  env LOGIN: secret
  for part in text LOGIN extract /[^:]+/g {
    got = run act ${part}
    print got
  }
}
`, "LOGIN=admin:"+token)
	c := s.start("a")
	s.next().end(0, "it is admin\n")
	s.next().end(0, "it is "+token+"\n")
	expectText(t, s.expect(c, 0), "it is ***")
}

// The paths have the mark of the secret, so dale writes its name and not only ***.
func TestThePathsFoundInAFolderWithASecretAreSecret(t *testing.T) {
	for _, action := range []string{`folder "${NAME}" glob "*"`, `folder "." glob "${NAME}/*"`} {
		s := newStage(t, "task a {\n  env NAME: secret\n  for one in "+action+" {\n    print one\n  }\n}\n", "NAME=xyz")
		if err := errors.Join(os.Mkdir(filepath.Join(s.folder, "xyz"), 0o755), os.WriteFile(filepath.Join(s.folder, "xyz", "f"), nil, 0o600)); err != nil {
			t.Fatal(err)
		}
		if output := s.expect(s.start("a"), 0); strings.Contains(output, "xyz") || !strings.Contains(output, "${NAME}") {
			t.Errorf("%s gives:\n%s", action, output)
		}
	}
}

// The screen does not hide what the file writes, so a value from another place can never count as written in the file.
func TestAValueFromAnyOtherPlaceHidesASecretInIt(t *testing.T) {
	s := newStage(t, `
task a {
  env TOKEN: secret
  env SAME: text
  param word: text
  print SAME
  print word
  print @args
  content = file "kept/file" read
  print content
  for line in text content lines {
    print line
  }
  piece = text content extract /.+/
  print piece
  for one in folder "kept" glob "s*" {
    print one
  }
  got = run act mint
  print got
}
`, "TOKEN="+token, "SAME="+token)
	kept := filepath.Join(s.folder, "kept")
	if err := errors.Join(os.Mkdir(kept, 0o700), os.WriteFile(filepath.Join(kept, "file"), []byte(token), 0o600), os.WriteFile(filepath.Join(kept, token), nil, 0o600)); err != nil {
		t.Fatal(err)
	}
	c := s.start("a", "--word="+token, "--", token)
	s.next().end(0, token+"\n")
	if output := s.expect(c, 0); strings.Count(output, "***") < 9 {
		t.Errorf("a value is missing:\n%s", output)
	}
}

// The mark of a secret stays in an answer about it, but a program can still write "no" and "yes".
func TestAnAnswerAboutASecretDoesNotHideTheWordsOfAProgram(t *testing.T) {
	s := newStage(t, `
task a {
  env TOKEN: secret
  found = text TOKEN contains "zzz"
  print found
  got = run act note
  print got
}
`, "TOKEN="+token)
	c := s.start("a")
	s.next().end(0, "no note\n")
	output := s.expect(c, 0)
	expectText(t, output, "${TOKEN}\n")
	expectText(t, output, "no note\n")
}

// TestOnlyTheExceptionsOfTheDocsShowASecret has the exceptions of section 2.5 of docs/language.md. If one of them hides
// the secret now, take it out here and in the docs.
func TestOnlyTheExceptionsOfTheDocsShowASecret(t *testing.T) {
	t.Run("a program writes straight to the output", func(t *testing.T) {
		s := newStage(t, "task a {\n  env TOKEN: secret\n  run act tell ${TOKEN}\n}\n", "TOKEN="+token)
		s.showsToken = "rule 4: dale does not see the output of a plain run"
		c := s.start("a")
		s.next().end(0, token+"\n")
		expectText(t, s.expect(c, 0), token)
	})
}
