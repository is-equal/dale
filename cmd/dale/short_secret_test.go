package main

import (
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"testing"
	"time"
)

// textCase makes dale write some of its texts. OUT in the args and in the variable OUT is a value from outside.
type textCase struct {
	name string
	file string
	args string
	code int
	want string // a text of the case, so that a case that stops early fails
	env  string
	// inPath tells that a path has the value from outside. On Windows a path cannot have a *, so the case leaves it out there.
	inPath bool
	// only keeps the lines with this text, for a case whose other lines depend on the time.
	only string
}

const onWindows = runtime.GOOS == "windows"

// Each short secret of this test is in the names, the numbers and the texts of these files.
var textCases = []textCase{
	{name: "an error with its line", args: "e1", code: 1, want: "called from e1, at tasks.dale:4:3", file: `task e1 {
  env PIN: secret
  env OUT: text
  run e2 tag="1 e } * ${OUT}"
}
function e2 {
  param tag: text
  env PIN: secret
  in "dir1" run act fail ${tag} "1 e } *" ${PIN}
}`},
	{name: "a failure with a message", args: "e1", code: 1, want: "error: no 1 e } * ", file: `task e1 {
  env PIN: secret
  env OUT: text
  run act fail {
    on error {
      fail "no 1 e } * ${PIN} ${OUT}"
    }
  }
  print PIN
}`},
	{name: "a line of a task", args: "e1", want: "step 1 e } * ${PIN} ", file: `task e1 {
  env PIN: secret
  env OUT: text
  print "step 1 e } * ${PIN} ${OUT}"
  got = run act tell
  print "1 e } * ${got}"
}`},
	{name: "the headers of a for", args: "e1", want: "▸ 1e}*  1 of 5", file: `lines = """
  1e
  }*
  """
task e1 {
  env PIN: secret
  env OUT: text
  for one in ["1e}*", "1 e", "1${OUT}e", OUT, PIN] {
    print "1e"
  }
  for one in text lines lines {
    print one
  }
  for one in folder "dir1/e" glob "1e*" {
    print one
  }
}`},
	{name: "the names of tasks and the final list", args: "e1 --word=OUT", want: " count=1 kind=dev ", file: `task e1 {
  param word: text
  env PIN: secret
  needs e2 count=1 word=${word}
  needs e2 count=2 word="1 e } *"
  needs e2 count=3 word=${word} kind=prod
  needs e3
  run act done
}
task e2 {
  param word: text
  param count: text
  param kind: dev or prod = dev
  env PIN: secret
  quiet run act text ${word} ${count} ${kind}
}
task e3 {
  param tag: text = "1e}*"
  param fine: yes or no = yes
  if fine {
    print tag
  }
}`},
	{name: "the lines of a parallel task", args: "e1", want: "e2 word=1e | 1 e } * ", only: "1e | ", file: `task e1 {
  env PIN: secret
  needs parallel {
    e2 word=1e
    e2 word=e1
  }
}
task e2 {
  param word: text
  env OUT: text
  print "1 e } * ${OUT}"
  run act text ${word}
}`},
	{name: "failures that the task ignores", args: "e1", want: ", 1 failure ignored: act fail 1 e } * ", file: `task e1 {
  env PIN: secret
  env OUT: text
  needs e2
  run act fail 1 e "}" "*" ${OUT} ${PIN} {
    on error {
      print "goes on"
    }
  }
}
task e2 {
  env PIN: secret
  env OUT: text
  if OUT is "1 e } *" {
    run act
  }
  if OUT is "1 e" {
    run act
  }
  check act flaky 1e ${OUT} {
    interval 1ms
    timeout 1m
  }
}`},
	{name: "a missing folder", inPath: true, args: "e1", code: 2, want: "the folder 1e}*/", file: `task e1 {
  env PIN: secret
  env OUT: text
  in "1e}*/${OUT}" run act
}`},
	{name: "a missing file", inPath: true, args: "e1", code: 2, want: "does not exist", file: `task e1 {
  env PIN: secret
  env OUT: text
  got = file "1e}*/${OUT}" read
  print got
}`},
	{name: "a program that is not there", args: "e1", code: 2, want: "Cause: e2 and e1 use it", file: `task e1 {
  env PIN: secret
  needs e2
  run 1e.sh
}
task e2 {
  run 1e.sh
}`},
	{name: "a program without permission", args: "e1", code: 2, want: map[bool]string{false: "chmod +x ", true: "Windows cannot start this type of file"}[onWindows], file: `task e1 {
  env PIN: secret
  run ./dir1/closed1e
}`},
	{name: "a time that ended", args: "e1", code: 1, want: "ran out of time after 111ms", file: `task e1 {
  env PIN: secret
  run act hold 1e {
    timeout 111ms
  }
}`},
	{name: "a question without a person", args: "e1 --kind=dev --word1e=ZZ -- ZZ", code: 2, want: "dale e1 --kind=dev --word1e=ZZ --dry-run -- ZZ", file: `task e1 {
  param kind: dev or prod
  param word1e: text
  env PIN: secret
  needs e2
  confirm "Go 1 e } * ${word1e}?"
  run act ${kind} ${word1e} ${@args...}
}
task e2 {
  confirm "Go 2 e?"
  run act
}`},
	{name: "an approval", args: "e1 --confirm", want: `confirmed by --confirm: e1, "Go 1 e } * `, file: `task e1 {
  env PIN: secret
  env OUT: text
  confirm "Go 1 e } * ${OUT}?"
  run act
}`},
	{name: "a dry run", args: "e1 --word=OUT --dry-run", want: "At the same time", file: `task e1 {
  param word: text
  env PIN: secret
  env OUT: text
  needs e2 count=1
  needs parallel {
    e2 count=2
    e3
  }
  confirm "Go 1 e } * ${word}?"
  tag = run act tell 1e
  file1 = file "dir1/e" read
  names = ["1", "e"]
  list names add tag
  run act ${names...}
  env TAG = "1e-${tag}"
  in "1e/${word}" {
    run act ${tag} "1 e } *" ${word} ${file1}
  }
  for one in ["1", "e", word] {
    run act ${one}
  }
  if tag is "1 e } *" {
    run act
  } else if tag is "1" {
    run act
  } else {
    fail "1 e } * ${word}"
  }
  run tell tag=1e${word} -- 1e {
    on error {
      run act clean
    }
  }
  check act 1e {
    stdin PIN
    timeout 11s
  }
}
function tell {
  param tag: text
  run act ${tag} ${@args...} {
    stdin "1 e } *"
    on error {
      print "1"
    }
  }
}
task e2 {
  param count: text
  run act ${count}
}
task e3 {
  run act
}`},
	{name: "the check of the file", args: "--check", code: 2, want: "tasks.dale:2:7  warning: ", env: "KIND=OUT", file: `task e1 {
  env KIND: dev or staging1
  env PIN: secret
  env MISSING1: text
  env API1_KEY: text = ""
  run act ${KIND} ${MISSING1} ${API1_KEY}
  if file "1e" exists and file "a line that is too long has a warning with its columns" exists {
    run act
  }
  run 1e.sh
  run ./dir1/closed1e {
    on error {
      print "only 1 e"
    }
  }
}
task e2 {
  env TOOL: act1 or act
  run ${TOOL}
}`},
	{name: "a value of the environment", args: "e1", code: 2, want: "KIND accepts dev, staging1", env: "KIND=OUT", file: `task e1 {
  env KIND: dev or staging1
  env PIN: secret
  run act ${KIND}
}`},
	{name: "a value of the call", args: "e1 --count1=OUT", code: 2, want: "count1 accepts on, off", file: `task e1 {
  param count1: on or off
  env PIN: secret
  run act ${count1}
}`},
	{name: "a param that does not exist", args: "e1 --OUT=1", code: 2, want: "e1 has no param --", file: `task e1 {
  param tag1: text = "1e"
  env PIN: secret
  run act ${tag1}
}`},
	{name: "a value of a call inside the file", args: "e1", code: 2, want: "kind accepts dev, staging1", file: `task e1 {
  env PIN: secret
  env OUT: text
  needs e2 kind=${OUT}
}
task e2 {
  param kind: dev or staging1
  run act ${kind}
}`},
	{name: "the help of a task", args: "e1 --help", want: "--kind1", file: `task e1 {
  help "Does 1 e } *"
  param kind1: dev or staging1 = dev
  env PIN: secret
  run act ${kind1}
}`},
	{name: "a wait", args: "all", want: "waiting: first run of e6", env: "DALE_RESOURCES=", only: "waiting", file: `task all {
  env PIN: secret
  needs parallel {
    e1
    e2
    e3
    e4
    e5
    e6
  }
  run act
}
task e1 {
  run act
}
task e2 {
  run act
}
task e3 {
  run act
}
task e4 {
  run act
}
task e5 {
  run act
}
task e6 {
  run act
}`},
}

const (
	harmlessSecret = "Q7xW9zK4vB2mN8pL"
	harmlessValue  = "ZZZ" // as wide as ***, so that the columns are the same
)

var (
	durationText = regexp.MustCompile(`\d+(\.\d+)?s\b`)
	endTime      = regexp.MustCompile(`(?m) +TIME$`) // of the final list, which has none for a task of 0.0s
)

// A person who knows the texts of dale reads a secret in a word that is missing. With each short secret, dale writes
// the same as with a long one, and only the value from outside, which is equal to the secret, becomes ***.
func TestAShortSecretChangesNoTextOfDale(t *testing.T) {
	for _, one := range textCases {
		t.Run(one.name, func(t *testing.T) {
			t.Parallel()
			secrets := []string{"1", "e", "}", "*"}
			if onWindows && one.inPath {
				secrets = secrets[:3]
				one.file, one.want = strings.ReplaceAll(one.file, "*", ""), strings.ReplaceAll(one.want, "*", "")
			}
			want := strings.ReplaceAll(textsOf(t, one, harmlessSecret, harmlessValue), harmlessValue, "***")
			expectText(t, want, comparable(one.want, ""))
			for _, secret := range secrets {
				if got := textsOf(t, one, secret, secret); got != want {
					t.Errorf("with the secret %s dale writes\n%s\nand without it\n%s", secret, got, want)
				}
			}
		})
	}
}

func textsOf(t *testing.T, one textCase, secret, outside string) string {
	t.Helper()
	env := []string{"PIN=" + secret, "OUT=" + outside}
	if one.env != "" {
		env = append(env, strings.ReplaceAll(one.env, "OUT", outside))
	}
	s := newStage(t, one.file+"\n", env...)
	folder := filepath.Join(s.folder, "dir1")
	if err := os.MkdirAll(filepath.Join(folder, "e"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(folder, "closed1e"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	c := s.start(strings.Fields(strings.ReplaceAll(one.args, "OUT", outside))...)
	tries := 0
	var held []*running
	for {
		select {
		case r := <-s.began:
			switch word, _, _ := strings.Cut(r.words, " "); word {
			case "fail":
				r.end(1, "")
			case "tell":
				r.end(0, outside+"\n")
			case "flaky":
				tries++
				r.end(max(0, 2-tries), "")
			case "hold":
				held = append(held, r)
			default:
				r.end(0, "")
			}
		case <-c.ended:
			for _, r := range held {
				r.conn.Close()
			}
			return comparable(s.expect(c, one.code), one.only)
		case <-time.After(30 * time.Second):
			t.Fatal("dale did not end")
		}
	}
}

// comparable takes out the times, but only if dale wrote them whole, and the quotes of a call to copy, because a shell
// needs them only around some values.
func comparable(output, only string) string {
	var kept strings.Builder
	output = endTime.ReplaceAllString(durationText.ReplaceAllString(output, "TIME"), "")
	output = strings.ReplaceAll(output, map[bool]string{false: "'", true: `"`}[onWindows], "")
	for line := range strings.Lines(output) {
		if strings.Contains(line, only) {
			kept.WriteString(line)
		}
	}
	return kept.String()
}
