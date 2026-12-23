package syntax

import (
	"slices"
	"strings"
	"testing"

	"github.com/is-equal/dale/internal/diag"
)

// TestEachMistakeHasItsErrorAtTheWrongPiece has the wrong piece between « and ». A source without "task" or
// "top:" is a step.
func TestEachMistakeHasItsErrorAtTheWrongPiece(t *testing.T) {
	tests := []struct {
		id         diag.ID
		source     string
		suggestion string
	}{
		{diag.NotInLanguage, `if tag «==» "v1" {`, "is"},
		{diag.NotInLanguage, `if «!» fast {`, "not"},
		{diag.NotInLanguage, "task a {\n  param tag: text «default» \"x\"\n  print tag\n}", ""},
		{diag.ShellSign, "run cat a «|» grep b", ""},
		{diag.ShellSign, "run a «&&» run b", ""},
		{diag.ShellSign, "run npm publish --tag «$(git tag)»", "name = run …"},
		{diag.ShellSign, "run eslint «src/*.ts»", `"src/*.ts"`},
		{diag.ShellSign, "run curl «https://a.com/?q=1»", `"https://a.com/?q=1"`},
		{diag.ShellVariable, `run curl «$API_URL»`, ""},
		{diag.ShellVariable, "API = \"a\"\n  run curl «$APi»", "${API}"},
		{diag.ShellVariable, "print «$?»", ""},
		{diag.NotAStep, "«skpi»", "run skpi"},
		{diag.NotExpected, "top:«includ» \"b.dale\"", ""},
		{diag.NeedsBraces, "image = \"a\"\n  run docker push «$image»", "${image}"},
		{diag.OnlyNameInBraces, `print "«${text name lower}»"`, ""},
		{diag.NoBracesHere, `if «${watch}» {`, "watch"},
		{diag.NoBracesHere, `for app in «${apps}» {`, "apps"},
		{diag.BadEscape, `print "a«\d»"`, ""},
		{diag.SingleQuote, `name = «'my-app'»`, `"my-app"`},
		{diag.SingleQuote, `run echo «'a b'»`, `"a b"`},
		{diag.OpenQuote, `name = «"my-app»`, `"my-app"`},
		{diag.OpenLong, `name = «"""»my-app`, ""},
		{diag.PatternNeeded, `x = text out extract «"code = ([0-9]+)"»`, "/code = ([0-9]+)/"},
		{diag.PatternNeeded, `if text out matches «"^a"» {`, "/^a/"},
		{diag.OpenPattern, `x = text out find «/abc»`, ""},
		{diag.EmptyPattern, `x = text out find «//»`, ""},
		{diag.PatternLetter, `x = text out find /a/g«x»`, ""},
		{diag.PatternInContains, `if text out contains «/a/» {`, ""},
		{diag.Tab, "«\t»print \"a\"", ""},
		{diag.BadContinuation, "run a «\\» # why\n    b", ""},
		{diag.BadContinuation, "run a «\\»\n", ""},
		{diag.NotExpected, `print "a" «production»`, ""},
		{diag.NotAValue, `x = file «notes.txt» read`, `"notes.txt"`},
		{diag.NotAStep, "«npm» test", "run npm"},
		{diag.NotAStep, "«echo» \"a\"", "run echo"},
		{diag.ProgramAsValue, "sha = «git» rev-parse HEAD", "run git"},
		{diag.NoCommand, "«run»", ""},
		{diag.AssignInRun, "run «LOG_LEVEL=error» npm test", `env LOG_LEVEL = "error"`},
		{diag.NoBlock, "«task test»\n  run a\n}", ""},
		{diag.NoBlock, "«on exit»", ""},
		{diag.OpenBlock, "«task a {»\n  print \"a\"", ""},
		{diag.EmptyBlock, "run a {\n    «on error» {\n    }\n  }", ""},
		{diag.UnknownBlock, "«on finish» {\n    print \"a\"\n  }", "on exit {"},
		{diag.MissingPart, `file "a" move «"b"»`, ""},
		{diag.NoText, "«confirm»", ""},
		{diag.NoElse, "mode = \"a\" «if» watch", ""},
		{diag.NoSeparator, "x = list a «join»", ""},
		{diag.PadSide, "x = text n pad «3» with \"0\"", ""},
		{diag.NowForm, "x = «now»", ""},
		{diag.UnknownAction, `folder "a" «rename» to "b"`, ""},
		{diag.UnknownAction, `x = text a «lins»`, "lines"},
		{diag.PathFirst, `file «write» "a" "b"`, ""},
		{diag.NeedsFamily, "x = «files» size", ""},
		{diag.NeedsFamily, "a = \"xyz\"\n  if «a» contains \"y\" {", `text a contains "y"`},
		{diag.LockQuotes, "task a lock «\"db\"» {\n  run b\n}", ""},
		{diag.ProgramQuotes, `if program «"docker"» exists {`, "program docker exists"},
		{diag.ChoiceQuotes, "task a {\n  param to: «\"staging\" or \"production\"»\n  print to\n}", "staging or production"},
		{diag.JSONColon, "x = json {\n    text«:» \"a\"\n  }", ""},
		{diag.Comma, "task a {\n  needs lint«,» test\n}", ""},
		{diag.Parentheses, "if fast and staging «or» force {", ""},
		{diag.NotWithIs, "if «not» env is production {", "env is not production"},
		{diag.RunInIf, "if «run» git diff {", ""},
		{diag.RunInIf, "for x in «run» git diff {", ""},
		{diag.ChangeInIf, `if file "a" «delete» {`, ""},
		{diag.NameFirst, `if json d get "a" «else» 1 is 1 {`, "give the action a name in the line before"},
		{diag.ActionRight, `if a is «text» b lower {`, ""},
		{diag.XOnlyIs, `if node > «10.x» {`, ">= 11"},
		{diag.NotANumberHere, `if file "a" size > «10MB» {`, "10000000"},
		{diag.TooEarly, "data = «json file \"a.json\" get \"b\"»", ""},
		{diag.IncludeLate, "task a {\n  run b\n}\n«include» \"b.dale\"", ""},
		{diag.ValueLate, "task a {\n  run b\n}\n«registry» = \"b\"", ""},
		{diag.HelpLate, "task a {\n  run b\n  «help» \"b\"\n}", ""},
		{diag.ParamLate, "task a {\n  run b\n  «param» c: text\n}", ""},
		{diag.RunAtTop, "top:sha = «run» git log", ""},
		{diag.RunAtTop, "top:sha = «file» \"a\" read", ""},
		{diag.OnErrorOutside, "«on error» {\n    print \"a\"\n  }", ""},
		{diag.WaitValue, "wait «10s»", ""},
		{diag.NoTimeout, "«check» curl a", ""},
		{diag.NoStdinHere, "x = run a {\n    «stdin» \"b\"\n  }", ""},
		{diag.StdoutForm, "run a {\n    «stdout» \"b.sql\"\n  }", "stdout file \"b.sql\""},
		{diag.Reserved, "«is» = 1", "my_is"},
		{diag.Reserved, "top:«version» = \"1\"", "app_version"},
		{diag.Reserved, "task a {\n  param «env»: staging or production\n  run b ${env}\n}", "target"},
		{diag.Reserved, "task a {\n  for «file» in files {\n    run b ${file}\n  }\n}", "path"},
		{diag.Reserved, "task a {\n  «file»: text = \"b\"\n  run c ${file}\n}\ntask d {\n  path = \"e\"\n  run f ${path}\n}", "my_file"},
		{diag.Reserved, "«spawn» = \"a\"", "my_spawn"},
		{diag.Reserved, "task «parallel» {\n  run a\n}", ""},
		{diag.NotExpected, "run a {\n    timeout «=» 10s\n  }", ""},
		{diag.NoType, "task a {\n  param copies «=» 2\n  print copies\n}", ""},
		{diag.ListNoType, "task a {\n  param b: «list»\n  print b\n}", ""},
		{diag.WholeArgument, "run a \"«${apps...}»\"", ""},
		{diag.OtherWord, "x = «false»", "no"},
		{diag.TextNeedsQuotes, "image = «my-app:latest»", `"my-app:latest"`},
		{diag.TextNeedsQuotes, "confirm «Updates the site»", `"Updates the site"`},
		{diag.TooBig, "x = «9223372036854775808»", ""},
		{diag.NotUTF8, "top:«x» = \"\xff\"", ""},
		{diag.HiddenSign, "top:«\ufeff»task a {\n  run b\n}\n", ""},
		{diag.HiddenSign, "print«\u00a0»\"a\"", ""},
		{diag.HiddenSign, "run a«\u200b» b", ""},
		{diag.NoUnit, "run a {\n    timeout «10»\n  }", "10s"},
		{diag.ChoiceComma, "task a {\n  param to: «dev, stg» \n  print to\n}", "dev or stg"},
		{diag.NotInLanguage, "if x is \"a\" {\n    run b\n  } «elif» x is \"b\" {", "else if"},
		{diag.NotInLanguage, `«let» a = "x"`, `a = "x"`},
		{diag.NotInLanguage, "«//» hi", "# hi"},
		{diag.NotAStep, "«f()»", "run f"},
		{diag.NotAStep, "task a {\n  «parm» b: text\n  run c\n}", "param"},
		{diag.NotAStep, "task a {\n  «hlep» \"b\"\n  run c\n}", "help"},
		{diag.OtherWord, "x = «True»", "yes"},
		{diag.OtherWord, "x = «None»", ""},
		{diag.NotAQuestion, `if a is "x" or «"y"» {`, `a is "y"`},
		{diag.NoBracesHere, `if text «${x}» contains "a" {`, "x"},
		{diag.ShellVariable, "x = \"a\"\n  print «$x»", "x"},
		{diag.ShellVariable, "x = \"a\"\n  y = «$x»", "x"},
		{diag.UnknownBlock, "run a {\n    «on failure» {\n      print \"b\"\n    }\n  }", "on error {"},
		{diag.TextNeedsQuotes, "why = \"disk full\"\n  fail «why»", `"${why}"`},
		{diag.NotExpected, `x = «"a" + "b"»`, `"ab"`},
		{diag.NotExpected, `x = "a"` + "\n  print «\"v:\", x»", `"v: ${x}"`},
		{diag.ShellSign, "x = «$(git log)»", "run git log"},
		{diag.CdNoEffect, "«cd» app", `in "app" run …`},
		{diag.NotExpected, "confirm \"a\" «{»\n    print \"b\"\n  }", ""},
		{diag.NeedsFamily, "x = []\n  «x» add \"a\"", `list x add "a"`},
		{diag.TooEarly, "env PORT = «3000»", `"3000"`},
		{diag.OnlyPath, "env GOPATH «prepend» \"a\"", ""},
	}
	for _, test := range tests {
		t.Run(string(test.id)+" "+test.source, func(t *testing.T) {
			source, at := marked(t, test.source)
			_, diagnostics := Parse("tasks.dale", source)
			got := withoutLaterForms(diagnostics, test.id)
			if len(got) != 1 {
				t.Fatalf("%d errors\n%s", len(got), texts(got, source))
			}
			if got[0].ID != test.id || got[0].Place != at || got[0].Suggestion != test.suggestion {
				t.Errorf("got %s, want %s with %q at %v\n%s", got[0].ID, test.id, test.suggestion, at, got[0].Text(source))
			}
		})
	}
}

func TestALineWithAMistakeAndAWordOfALaterVersionHasOneError(t *testing.T) {
	for _, step := range []string{"file ${x} delete", "if nil {\n    run a\n  }"} {
		source := "task t {\n  " + step + "\n}\n"
		if _, found := Parse("tasks.dale", source); len(found) != 1 {
			t.Errorf("%d errors\n%s", len(found), texts(found, source))
		}
	}
}

// marked gives the whole file and the place of the piece between « and ».
func marked(t *testing.T, source string) (string, diag.Place) {
	t.Helper()
	top, isTop := strings.CutPrefix(source, "top:")
	if isTop {
		source = top
	} else if !strings.Contains(source, "task ") {
		if strings.HasSuffix(source, "{") {
			source += "\n    print \"a\"\n  }"
		}
		source = "task t {\n  " + source + "\n}\n"
	}
	before, rest, ok := strings.Cut(source, "«")
	piece, after, closed := strings.Cut(rest, "»")
	if !ok || !closed {
		t.Fatalf("no « » in %q", source)
	}
	line := before[strings.LastIndex(before, "\n")+1:]
	return before + piece + after, diag.Place{
		File: "tasks.dale", Line: strings.Count(before, "\n") + 1, Column: len([]rune(line)) + 1, Width: len([]rune(piece)),
	}
}

func withoutLaterForms(diagnostics []diag.Diagnostic, wanted diag.ID) []diag.Diagnostic {
	return slices.DeleteFunc(diagnostics, func(d diag.Diagnostic) bool { return d.ID == diag.TooEarly && wanted != diag.TooEarly })
}

func texts(diagnostics []diag.Diagnostic, source string) string {
	var all strings.Builder
	for _, d := range diagnostics {
		all.WriteString(string(d.ID) + " " + d.Text(source) + "\n")
	}
	return all.String()
}
