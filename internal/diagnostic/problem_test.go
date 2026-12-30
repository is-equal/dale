package diagnostic

import (
	"os"
	"regexp"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
)

func TestEachIDHasATextAndEachTextHasAnID(t *testing.T) {
	code, err := os.ReadFile("id.go")
	if err != nil {
		t.Fatal(err)
	}
	declared := map[ID]bool{}
	for _, match := range regexp.MustCompile(`ID = "([^"]+)"`).FindAllStringSubmatch(string(code), -1) {
		id := ID(match[1])
		if declared[id] {
			t.Errorf("%s is declared twice", id)
		}
		declared[id] = true
		if table[id].message == "" {
			t.Errorf("%s has no text", id)
		}
	}
	if len(declared) != len(table) {
		t.Errorf("%d ids and %d texts", len(declared), len(table))
	}
}

func TestArgsFillTheNamesInTheOrderOfTheTexts(t *testing.T) {
	d := New(NeedsFamily, Place{}, "size", "list", "files")
	if d.Message != "size needs list before files" || d.Suggestion != "list files size" {
		t.Errorf("got %q, %q", d.Message, d.Suggestion)
	}
}

func TestASuggestionWithNoArgStaysOut(t *testing.T) {
	if d := New(NoValue, Place{}, "imge"); d.Suggestion != "" || d.Cause == "" {
		t.Errorf("got cause %q and suggestion %q", d.Cause, d.Suggestion)
	}
}

func TestAnErrorExitsWith2UnlessTheTableSaysAnotherCodeAndAWarningExitsWith0(t *testing.T) {
	for id, want := range map[ID]int{NoValue: 2, SaidNo: 1, AfterCtrlC: 130, WarnG: 0} {
		if got := New(id, Place{}, "a", "b").Code; got != want {
			t.Errorf("%s: code %d, want %d", id, got, want)
		}
	}
}

func TestAWordOfALaterVersionSaysWhatToDoToday(t *testing.T) {
	if d := New(TooEarly, Place{}, "list join", "0.2"); !strings.Contains(d.Cause, "join the items in a for") {
		t.Errorf("got cause %q", d.Cause)
	}
	if d := New(TooEarly, Place{}, "text upper", "0.2"); d.Cause != "" {
		t.Errorf("got cause %q for a word with no advice", d.Cause)
	}
}

func TestTheMarksAreUnderThePiece(t *testing.T) {
	tests := map[string]struct{ line, piece string }{
		"plain":               {"  run docker push ${imge}", "${imge}"},
		"accents":             {`  print "ação é ${nome}"`, "${nome}"},
		"wide characters":     {`  print "日本語 ${nome}"`, "${nome}"},
		"a wide piece":        {`  print "日本語"`, `"日本語"`},
		"a combining accent":  {"  print \"e\u0301 ${nome}\"", "${nome}"},
		"an emoji of 2 runes": {"  print \"❤️ ${nome}\"", "${nome}"},
	}
	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			shown, marks := excerpt(t, test.line, test.piece)
			want := ansi.StringWidth(shown[:strings.Index(shown, test.piece)])
			if got := strings.Index(marks, "^"); got != want {
				t.Errorf("the marks start at %d, want %d\n%s\n%s", got, want, shown, marks)
			}
			if got, want := strings.Count(marks, "^"), ansi.StringWidth(test.piece); got != want {
				t.Errorf("%d marks, want %d", got, want)
			}
		})
	}
}

func TestATabTakesOneColumnInTheExcerpt(t *testing.T) {
	shown, marks := excerpt(t, "\t\trun x", "x")
	if shown != "    run x" || strings.Index(marks, "^") != 8 {
		t.Errorf("got\n%q\n%q", shown, marks)
	}
}

func TestALongLineIsCutAroundThePiece(t *testing.T) {
	shown, marks := excerpt(t, strings.Repeat("a", 500)+" here "+strings.Repeat("語", 500), "here")
	if ansi.StringWidth(shown) > maxColumns+2 {
		t.Errorf("the line has %d columns", ansi.StringWidth(shown))
	}
	if got, want := strings.Index(marks, "^"), ansi.StringWidth(shown[:strings.Index(shown, "here")]); got != want {
		t.Errorf("the marks start at %d, want %d", got, want)
	}
}

func TestAControlCharacterOfTheFileDoesNotReachTheTerminal(t *testing.T) {
	shown, _ := excerpt(t, "run \x1b[31m x", "x")
	if strings.ContainsRune(shown, '\x1b') {
		t.Errorf("got %q", shown)
	}
}

func TestEachPartOfAnErrorHasItsLine(t *testing.T) {
	d := New(NeedsPerson, Place{}, "publish")
	d.Questions = []string{"Question: Updates the live site"}
	d.Next = "show the person \"dale publish --dry-run\".\nIf they agree, run \"dale publish --confirm\""
	want := `error: publish needs a person to confirm it
  Cause: there is no terminal to ask
  Question: Updates the live site
  Next: show the person "dale publish --dry-run".
        If they agree, run "dale publish --confirm"`
	if got := d.Text(); got != want {
		t.Errorf("got\n%s", got)
	}
}

func TestNearestFindsATypingMistakeAndNothingElse(t *testing.T) {
	known := []string{"build", "staging", "production", "image", "i", "os", "install", "enable-tls", "include-db", "umount"}
	for word, want := range map[string]string{
		"biuld": "build", "stagin": "staging", "prod": "production", "imge": "image", "IMAGE": "image",
		"I": "i", "oss": "os",
		"nuild": "build", "ubild": "build", "instal": "install",
		"uninstall": "", "disable-tls": "", "exclude-db": "", "mount": "", // the opposite of a word is no typing mistake
		"deploy": "", "x": "", "": "", "ab": "", "o": "", "is": "", // one letter that is the same is no likeness
	} {
		if got := Nearest(word, known); got != want {
			t.Errorf("Nearest(%q) = %q, want %q", word, got, want)
		}
	}
}

// An output of megabytes can be the value of a param.
func TestNearestDoesNotReadAValueThatIsFarLongerThanEachWord(t *testing.T) {
	long, known := strings.Repeat("a", 100000), []string{"staging", "production"}
	if got := testing.AllocsPerRun(1, func() { Nearest(long, known) }); got > 100 {
		t.Errorf("a value of 100,000 letters takes %v pieces of memory", got)
	}
}

func FuzzTextNeverPanics(f *testing.F) {
	f.Add("run\tx\n", 1, 1, 3)
	f.Add("語\xff\r\n", 1, 2, 90)
	f.Fuzz(func(t *testing.T, source string, line, column, width int) {
		withLines(New(NoValue, Place{File: "f", Line: line, Column: column, Width: width}, "x"), source)
	})
}

// withLines gives the text of a problem with the line of a file that has no secret.
func withLines(d Problem, source string) Text {
	return Source{Text: source, Hide: func(d Problem) Problem { return d }}.Show(d)
}

func excerpt(t *testing.T, line, piece string) (shown, marks string) {
	t.Helper()
	column := len([]rune(line[:strings.Index(line, piece)])) + 1
	at := Place{File: "tasks.dale", Line: 2, Column: column, Width: len([]rune(piece))}
	lines := strings.Split(withLines(New(NoValue, at, "x"), "first\n"+line+"\r\n").String(), "\n")
	if len(lines) < 4 {
		t.Fatalf("no excerpt in %q", lines)
	}
	return lines[2], lines[3]
}
