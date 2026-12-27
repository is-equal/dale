package syntax

import (
	"slices"
	"strings"
	"testing"

	"github.com/is-equal/dale/internal/diagnostic"
)

// wrongPieces has the wrong piece between « and ». A source without "task" or "top:" is a step.
var wrongPieces = []struct {
	id         diagnostic.ID
	source     string
	suggestion string
}{
	{diagnostic.NotInLanguage, `if tag «==» "v1" {`, "is"},
	{diagnostic.NotInLanguage, `if «!» fast {`, "not"},
	{diagnostic.NotExpected, "task a {\n  param tag: text «default» \"x\"\n  print tag\n}", ""},
	{diagnostic.ShellSign, "run cat a «|» grep b", ""},
	{diagnostic.ShellSign, "run a «&&» run b", ""},
	{diagnostic.ShellSign, "run npm publish --tag «$(git tag)»", "name = run …"},
	{diagnostic.ShellSign, "run eslint «src/*.ts»", `files = folder "src" glob "*.ts"`},
	{diagnostic.ShellSign, "run rm «*»", `files = folder "." glob "*"`},
	{diagnostic.ShellSign, "run rm «/tmp/a/**/*.log»", `files = folder "/tmp/a" glob "**/*.log"`},
	{diagnostic.ShellSign, "run rm «/*.log»", `files = folder "/" glob "*.log"`},
	{diagnostic.ShellSign, "run grep -r a «--include=*.go»", `"--include=*.go"`},
	{diagnostic.ShellSign, "run curl «https://a.com/*»", `"https://a.com/*"`},
	{diagnostic.ShellSign, "run rm -f «src/*.{js,ts}»", ""},
	{diagnostic.ShellSign, "run rm -f «src/*.[jt]s»", ""},
	{diagnostic.ShellSign, "run rm -f «a?.txt»", ""},
	{diagnostic.ShellSign, "run rm -f «" + strings.Repeat("long/", 20) + "*.js»", ""},
	{diagnostic.ShellSign, "run rm -f «a.{js,ts}»", ""},
	{diagnostic.ShellSign, "run rm -f «a{1..3}»", ""},
	{diagnostic.ShellSign, "run docker ps --format «{{.ID}}»", `"{{.ID}}"`},
	{diagnostic.ShellSign, "run git show «HEAD@{1}»", `"HEAD@{1}"`},
	{diagnostic.ShellSign, "npm «*»", ""},
	{diagnostic.ShellSign, "run curl «https://a.com/?q=1»", `"https://a.com/?q=1"`},
	{diagnostic.ShellVariable, `run curl «$API_URL»`, ""},
	{diagnostic.ShellVariable, "API = \"a\"\n  run curl «$APi»", "${API}"},
	{diagnostic.ShellVariable, "print «$?»", ""},
	{diagnostic.NotAStep, "«skpi»", "run skpi"},
	{diagnostic.NotExpected, "top:«includ» \"b.dale\"", ""},
	{diagnostic.NeedsBraces, "image = \"a\"\n  run docker push «$image»", "${image}"},
	{diagnostic.OnlyNameInBraces, `print "«${text name lower}»"`, ""},
	{diagnostic.NoBracesHere, `if «${watch}» {`, "watch"},
	{diagnostic.NoBracesHere, `for app in «${apps}» {`, "apps"},
	{diagnostic.BadEscape, `print "a«\d»"`, ""},
	{diagnostic.SingleQuote, `name = «'my-app'»`, `"my-app"`},
	{diagnostic.SingleQuote, `run echo «'a b'»`, `"a b"`},
	{diagnostic.OpenQuote, `name = «"my-app»`, `"my-app"`},
	{diagnostic.OpenLong, `name = «"""»my-app`, ""},
	{diagnostic.PatternNeeded, `x = text out extract «"code = ([0-9]+)"»`, "/code = ([0-9]+)/"},
	{diagnostic.PatternNeeded, `if text out matches «"^a"» {`, "/^a/"},
	{diagnostic.OpenPattern, `x = text out find «/abc»`, ""},
	{diagnostic.EmptyPattern, `x = text out find «//»`, ""},
	{diagnostic.PatternLetter, `x = text out find /a/g«x»`, ""},
	{diagnostic.PatternInContains, `if text out contains «/a/» {`, ""},
	{diagnostic.MixedIndent, "task a {\n\tx = \"\"\"\n\t\tb\n«    »c\n\t\"\"\"\n\tprint x\n}", ""},
	{diagnostic.MixedIndent, "task a {\n\tx = \"\"\"\n\t\tb\n\t«  »c\"\"\"\n\tprint x\n}", ""},
	{diagnostic.BadContinuation, "run a «\\» # why\n    b", ""},
	{diagnostic.BadContinuation, "run a «\\»\n", ""},
	{diagnostic.NotExpected, `print "a" «production»`, ""},
	{diagnostic.NotAValue, `x = file «notes.txt» read`, `"notes.txt"`},
	{diagnostic.NotAStep, "«npm» test", "run npm"},
	{diagnostic.NotAStep, "«echo» \"a\"", "run echo"},
	{diagnostic.ProgramAsValue, "sha = «git» rev-parse HEAD", "run git"},
	{diagnostic.NoCommand, "«run»", ""},
	{diagnostic.AssignInRun, "run «LOG_LEVEL=error» npm test", `env LOG_LEVEL = "error"`},
	{diagnostic.NoBlock, "«task test»\n  run a\n}", ""},
	{diagnostic.NoBlock, "«on exit»", ""},
	{diagnostic.OpenBlock, "«task a {»\n  print \"a\"", ""},
	{diagnostic.EmptyBlock, "run a {\n    «on error» {\n    }\n  }", ""},
	{diagnostic.UnknownBlock, "«on finish» {\n    print \"a\"\n  }", "on exit {"},
	{diagnostic.MissingPart, `file "a" move «"b"»`, ""},
	{diagnostic.NoText, "«confirm»", ""},
	{diagnostic.NoElse, "mode = \"a\" «if» watch", ""},
	{diagnostic.NoSeparator, "x = list a «join»", ""},
	{diagnostic.PadSide, "x = text n pad «3» with \"0\"", ""},
	{diagnostic.NowForm, "x = «now»", ""},
	{diagnostic.UnknownAction, `folder "a" «rename» to "b"`, ""},
	{diagnostic.UnknownAction, `x = text a «lins»`, "lines"},
	{diagnostic.PathFirst, `file «write» "a" "b"`, ""},
	{diagnostic.NeedsFamily, "x = «files» size", ""},
	{diagnostic.NeedsFamily, "a = \"xyz\"\n  if «a» contains \"y\" {", `text a contains "y"`},
	{diagnostic.LockQuotes, "task a lock «\"db\"» {\n  run b\n}", ""},
	{diagnostic.ProgramQuotes, `if program «"docker"» exists {`, "program docker exists"},
	{diagnostic.ChoiceQuotes, "task a {\n  param to: «\"staging\" or \"production\"»\n  print to\n}", "staging or production"},
	{diagnostic.JSONColon, "x = json {\n    text«:» \"a\"\n  }", ""},
	{diagnostic.Comma, "task a {\n  needs lint«,» test\n}", ""},
	{diagnostic.Parentheses, "if fast and staging «or» force {", ""},
	{diagnostic.NotWithIs, "if «not env is production» {", "env is not production"},
	{diagnostic.RunInIf, "if «run» git diff {", ""},
	{diagnostic.RunInIf, "for x in «run» git diff {", ""},
	{diagnostic.ChangeInIf, `if file "a" «delete» {`, ""},
	{diagnostic.NameFirst, `if json d get "a" «default» 1 is 1 {`, "give the action a name in the line before"},
	{diagnostic.NotExpected, `if json d get "a" «else» 1 is 1 {`, "give the action a name in the line before"},
	{diagnostic.NotExpected, `x = json d get "a" where "b" is "c" «else» "none"`, `x = json d get "a" where "b" is "c" default "none"`},
	{diagnostic.NotExpected, `x = version t latest «else» nil`, `x = version t latest default nil`},
	{diagnostic.NotExpected, `x = program docker path «else» nil`, `x = program docker path default nil`},
	{diagnostic.ActionRight, `if a is «text» b lower {`, ""},
	{diagnostic.XOnlyIs, `if node «> 10.x» {`, ">= 11"},
	{diagnostic.NotANumberHere, `if file "a" size > «10MB» {`, "10000000"},
	{diagnostic.TooEarly, "data = «json file \"a.json\" get \"b\"»", ""},
	{diagnostic.IncludeLate, "task a {\n  run b\n}\n«include» \"b.dale\"", ""},
	{diagnostic.ValueLate, "task a {\n  run b\n}\n«registry» = \"b\"", ""},
	{diagnostic.HelpLate, "task a {\n  run b\n  «help» \"b\"\n}", ""},
	{diagnostic.ParamLate, "task a {\n  run b\n  «param» c: text\n}", ""},
	{diagnostic.ParamLate, "task a {\n  print \"b\"\n  «env» C: text\n}", ""},
	{diagnostic.NeedsLate, "task a {\n  run b\n  «needs» c\n}", ""},
	{diagnostic.NeedsLate, "task a {\n  env B = \"b\"\n  «needs» c\n}", ""},
	{diagnostic.NeedsLate, "task a {\n  if b {\n    confirm \"c\"\n    run d\n  }\n  «needs» c\n}", ""},
	{diagnostic.NotExpected, "task a {\n  if b {\n    «needs» c\n  }\n}", ""},
	{diagnostic.RunAtTop, "top:sha = «run» git log", ""},
	{diagnostic.RunAtTop, "top:sha = «file» \"a\" read", ""},
	{diagnostic.OnErrorOutside, "«on error» {\n    print \"a\"\n  }", ""},
	{diagnostic.WaitValue, "wait «10s»", ""},
	{diagnostic.NoTimeout, "«check» curl a", ""},
	{diagnostic.NoStdinHere, "x = run a {\n    «stdin» \"b\"\n  }", ""},
	{diagnostic.StdoutForm, "run a {\n    «stdout» \"b.sql\"\n  }", ""},
	{diagnostic.Reserved, "«is» = 1", "my_is"},
	{diagnostic.Reserved, "top:«version» = \"1\"", "app_version"},
	{diagnostic.Reserved, "task a {\n  param «env»: staging or production\n  run b ${env}\n}", "target"},
	{diagnostic.Reserved, "task a {\n  for «file» in files {\n    run b ${file}\n  }\n}", "path"},
	{diagnostic.Reserved, "task a {\n  «file»: text = \"b\"\n  run c ${file}\n}\ntask d {\n  path = \"e\"\n  run f ${path}\n}", "my_file"},
	{diagnostic.Reserved, "«spawn» = \"a\"", "my_spawn"},
	{diagnostic.Reserved, "task a {\n  param «default»: text\n  print default\n}", "fallback"},
	{diagnostic.Reserved, "«body» = \"a\"\n  print body", "payload"},
	{diagnostic.Reserved, "task a {\n  for «sha256» in files {\n    run b ${sha256}\n  }\n}", "checksum"},
	{diagnostic.Reserved, "task «parallel» {\n  run a\n}", ""},
	{diagnostic.NotExpected, "run a {\n    timeout «=» 10s\n  }", ""},
	{diagnostic.NoType, "task a {\n  param copies «=» 2\n  print copies\n}", ""},
	{diagnostic.ListNoType, "task a {\n  param b: «list»\n  print b\n}", ""},
	{diagnostic.WholeArgument, "run a \"«${apps...}»\"", ""},
	{diagnostic.OtherWord, "x = «false»", "no"},
	{diagnostic.TextNeedsQuotes, "image = «my-app:latest»", `"my-app:latest"`},
	{diagnostic.TextNeedsQuotes, "confirm «Updates the site»", `"Updates the site"`},
	{diagnostic.TooBig, "x = «9223372036854775808»", ""},
	{diagnostic.NotUTF8, "top:«x» = \"\xff\"", ""},
	{diagnostic.HiddenSign, "top:«\ufeff»task a {\n  run b\n}\n", ""},
	{diagnostic.HiddenSign, "print«\u00a0»\"a\"", ""},
	{diagnostic.HiddenSign, "run a«\u200b» b", ""},
	{diagnostic.NoUnit, "run a {\n    timeout «10»\n  }", "10s"},
	{diagnostic.ChoiceComma, "task a {\n  param to: «dev, stg» \n  print to\n}", "dev or stg"},
	{diagnostic.NotInLanguage, "if x is \"a\" {\n    run b\n  } «elif» x is \"b\" {", "else if"},
	{diagnostic.NotInLanguage, `«let» a = "x"`, `a = "x"`},
	{diagnostic.NotInLanguage, "«//» hi", "# hi"},
	{diagnostic.NotAStep, "«f()»", "run f"},
	{diagnostic.NotAStep, "task a {\n  «parm» b: text\n  run c\n}", "param"},
	{diagnostic.NotAStep, "task a {\n  «hlep» \"b\"\n  run c\n}", "help"},
	{diagnostic.OtherWord, "x = «True»", "yes"},
	{diagnostic.OtherWord, "x = «None»", ""},
	{diagnostic.NotAQuestion, `if a is "x" or «"y"» {`, `a is "y"`},
	{diagnostic.NoBracesHere, `if text «${x}» contains "a" {`, "x"},
	{diagnostic.ShellVariable, "x = \"a\"\n  print «$x»", "x"},
	{diagnostic.ShellVariable, "x = \"a\"\n  y = «$x»", "x"},
	{diagnostic.UnknownBlock, "run a {\n    «on failure» {\n      print \"b\"\n    }\n  }", "on error {"},
	{diagnostic.TextNeedsQuotes, "why = \"disk full\"\n  fail «why»", `"${why}"`},
	{diagnostic.NotExpected, `x = «"a" + "b"»`, `"ab"`},
	{diagnostic.NotExpected, `x = "a"` + "\n  print «\"v:\", x»", `"v: ${x}"`},
	{diagnostic.ShellSign, "x = «$(git log)»", "run git log"},
	{diagnostic.CdNoEffect, "«cd» app", `in "app" run …`},
	{diagnostic.NotExpected, "confirm \"a\" «{»\n    print \"b\"\n  }", ""},
	{diagnostic.NeedsFamily, "x = []\n  «x» add \"a\"", `list x add "a"`},
	{diagnostic.TooEarly, "env PORT = «3000»", `"3000"`},
	{diagnostic.OnlyPath, "env GOPATH «prepend» \"a\"", ""},
	{diagnostic.NotExpected, "print «\"a\" + \"\"\"b»\n  npm c", ""},
	{diagnostic.Parentheses, "if a and b «or» " + strings.Repeat("(", 120) + "\n  npm c", ""},
	{diagnostic.NotExpected, "check a {\n    timeout 1m\n    «print» \"b\"\n  }", ""},
	{diagnostic.NotExpected, "run a {\n    timeout 1m\n    «timeout» 2m\n  }", ""},
	{diagnostic.NotExpected, "run a {\n    timeout 1m\n    stdin \"b\"\n    «timeout» 2m\n  }", ""},
	{diagnostic.ParamLate, "run a {\n    run b\n    «timeout» 1m\n  }", ""},
	{diagnostic.ParamLate, "run a {\n    timeout 1m\n    run b\n    «on» error {\n      run c\n    }\n  }", ""},
	{diagnostic.HiddenSign, "x = \"a«\x00»b\"", ""},
	{diagnostic.HiddenSign, "x = text a extract /(b«\x00»)/", ""},
	{diagnostic.NotExpected, "x = run a b {\n    «on error» {\n      x = \"c\"\n    }\n  }", ""},
	{diagnostic.NotExpected, "task a {\n  param b: «18» or 20\n  run c ${b}\n}", ""},
	{diagnostic.ChoiceQuotes, "task a {\n  param b: «\"18\" or \"20\"»\n  run c ${b}\n}", ""},
	{diagnostic.ChoiceQuotes, "task a {\n  param b: «\"dev\", \"stg\"» = dev\n  run c ${b}\n}", "dev or stg"},
	{diagnostic.ShellVariable, "run awk \"{print «$1»}\" a", `\$1`},
	{diagnostic.ShellVariable, "run a \"«$@»\"", "${@args...}"},
	{diagnostic.ShellVariable, "run a «$@»", "${@args...}"},
	{diagnostic.ShellVariable, "for x in «$@» {", "@args"},
	{diagnostic.NotExpected, "in \"web\" «sha =» run git log -1", `sha = in "web" run git log -1`},
	{diagnostic.HelpLate, "task a {\n  param b: text\n  «help» \"c\"\n  run d ${b}\n}", ""},
	{diagnostic.HelpLate, "task a {\n  help \"b\"\n  «help» \"c\"\n  run d\n}", ""},
	{diagnostic.NotExpected, "run a b «{» on error { print \"c\" } }", ""},
	{diagnostic.NotExpected, "if a is b { «fail» \"c\" }", ""},
}

func TestEachMistakeHasItsErrorAtTheWrongPiece(t *testing.T) {
	for _, test := range wrongPieces {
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

func TestNamesInTheLineOfNeedsParallelSayWhereToWriteThem(t *testing.T) {
	for _, line := range []string{"needs parallel «a», b, c", "needs parallel «a» b c", "needs parallel «a», b {\n  }", "needs parallel «[»a, b]"} {
		source, at := marked(t, "task t {\n  "+line+"\n}")
		_, found := Parse("tasks.dale", source)
		if len(found) != 1 || found[0].Place != at || found[0].Cause != "write one name on each line, inside { }" {
			t.Errorf("%d errors\n%s", len(found), texts(found, source))
		}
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

func TestARequestHasOneErrorWithItsVersion(t *testing.T) {
	block := ` {
    query {
      page = 2
    }
    header {
      Accept = "application/json"
    }
    body json {
      tags = ["a"]
    }
    timeout 1m
    on error {
      if @status is 404 {
        run a
      } else {
        fail "no"
      }
    }
  }`
	tests := []struct{ step, version string }{
		{`«download» "https://a.com/b" to "b"`, "0.2"},
		{`«download» url to "b"` + block, "0.2"},
		{`«request» POST "https://a.com"` + block, "0.3"},
		{`check «request» GET url` + block, "0.3"},
		{`x = «request» GET "https://a.com"`, "0.3"},
		{`x = «request» GET "https://a.com"` + block, "0.3"},
		{`env X = «request» GET url` + block, "0.3"},
		{`«response» answer status`, "0.3"},
		{`x = «response» answer header "Location" default nil`, "0.3"},
		{"if «response» answer status is 404 {\n    run a\n  } else {\n    run b\n  }", "0.3"},
	}
	for _, test := range tests {
		t.Run(test.step, func(t *testing.T) {
			source, at := marked(t, "task a {\n  "+test.step+"\n}\ntask b {\n  run a\n}\n")
			file, found := Parse("tasks.dale", source)
			if len(found) != 1 || found[0].ID != diagnostic.TooEarly || found[0].Place != at || !strings.HasSuffix(found[0].Message, test.version) {
				t.Fatalf("want only the error of version %s at %v\n%s", test.version, at, texts(found, source))
			}
			if len(file.Tasks) != 2 {
				t.Errorf("%d tasks, want 2", len(file.Tasks))
			}
		})
	}
}

func TestAProgramOrAVariableCanHaveTheNameOfARequest(t *testing.T) {
	for _, step := range []string{"run download a", "run request", "check \"request\" {\n    timeout 1m\n  }", "x = request"} {
		source := "task a {\n  " + step + "\n}\n"
		if _, found := Parse("tasks.dale", source); len(found) != 0 {
			t.Errorf("%s", texts(found, source))
		}
	}
}

// marked gives the whole file and the place of the piece between « and ».
func marked(t *testing.T, source string) (string, diagnostic.Place) {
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
	return before + piece + after, diagnostic.Place{
		File: "tasks.dale", Line: strings.Count(before, "\n") + 1, Column: len([]rune(line)) + 1, Width: len([]rune(piece)),
	}
}

func withoutLaterForms(diagnostics []diagnostic.Problem, wanted diagnostic.ID) []diagnostic.Problem {
	return slices.DeleteFunc(diagnostics, func(d diagnostic.Problem) bool { return d.ID == diagnostic.TooEarly && wanted != diagnostic.TooEarly })
}

func texts(diagnostics []diagnostic.Problem, source string) string {
	var all strings.Builder
	for _, d := range diagnostics {
		all.WriteString(string(d.ID) + " " + d.Text(source) + "\n")
	}
	return all.String()
}
