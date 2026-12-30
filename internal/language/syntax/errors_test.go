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
	{diagnostic.ShellSign, "run eslint «src/*.ts»", ""},
	{diagnostic.ShellSign, "run rm «*»", ""},
	{diagnostic.ShellSign, "run rm «/tmp/a/**/*.log»", ""},
	{diagnostic.ShellSign, "run rm «/*.log»", ""},
	{diagnostic.ShellSign, "run grep -r a «--include=*.go»", `"--include=*.go"`},
	{diagnostic.ShellSign, "run curl «https://a.com/*»", `"https://a.com/*"`},
	{diagnostic.ShellSign, "run rm -f «src/*.{js,ts}»", ""},
	{diagnostic.ShellSign, "run rm -f «src/*.[jt]s»", ""},
	{diagnostic.ShellSign, "run rm -f «a?.txt»", ""},
	{diagnostic.ShellSign, "run rm -f «" + strings.Repeat("long/", 20) + "*.js»", ""},
	{diagnostic.ShellSign, "run rm -f «a.{js,ts}»", ""},
	{diagnostic.ShellSign, "run rm -f «a{1..3}»", ""},
	{diagnostic.NotExpected, "run npm «test{»\n    timeout 1m\n  }", "test {"},
	{diagnostic.NotExpected, "check curl «\"a b\"{» # c\n    timeout 1m\n  }", `"a b" {`},
	{diagnostic.ShellSign, "run npm «test{a»", `"test{a"`},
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
	{diagnostic.NotAStep, "«npm» test", "run npm …"},
	{diagnostic.NotAStep, "«@npm» test", "run npm"},
	{diagnostic.AssignInRun, "«FOO=bar» npm test", ""},
	{diagnostic.ShellSign, "sha=«$(git rev-parse HEAD)»", "run git rev-parse HEAD"},
	{diagnostic.ShellSign, "x = «$(shell git tag)»", "run git tag"},
	{diagnostic.ShellSign, "x = «$(wildcard src/*.c)»", ""},
	{diagnostic.OpenQuote, "run a «\"b #12 c»", ""},
	{diagnostic.NotAStep, "«bun» install", "run bun …"},
	{diagnostic.NotAStep, "«@run» a", "run"},
	{diagnostic.CdNoEffect, "«cd» my\\ dir", ""},
	{diagnostic.CdNoEffect, "«cd» 'web site' && rm a", `in "web site" run …`},
	{diagnostic.CdNoEffect, "«cd» 'web site", ""},
	{diagnostic.CdNoEffect, "«cd» my dir", ""},
	{diagnostic.CdNoEffect, "«cd» web # the site", `in "web" run …`},
	{diagnostic.SingleQuote, "run rm Tom«'s Jerry'»s", ""},
	{diagnostic.SingleQuote, "run a --b=«'c d'»", `"c d"`},
	{diagnostic.CdNoEffect, "«cd» \"web\"/site", ""},
	{diagnostic.CdNoEffect, "«cd» web/'my site'", ""},
	{diagnostic.AssignInRun, "«FOO=~/bin» npm test", ""},
	{diagnostic.AssignInRun, "«FOO=\"C:\\new\"» npm test", ""},
	{diagnostic.AssignInRun, "run «FOO=~/bin» npm test", ""},
	{diagnostic.NotAStep, "«Run» npm test", "run"},
	{diagnostic.OpenQuote, "print «\"a\t# b»", ""},
	{diagnostic.NotExpected, "confirm«:» Deploy now?", ""},
	{diagnostic.NotExpected, "confirm«:» \"Deploy now?\"", "confirm \"Deploy now?\""},
	{diagnostic.NotExpected, "run«:» npm ci && npm test", ""},
	{diagnostic.NotExpected, "task a {\n  param t: «secret or nil»\n  run b ${t}\n}", ""},
	{diagnostic.ChoiceComma, "task a {\n  param t: «dev | secret | nil»\n  run b ${t}\n}", "dev or secret or nil"},
	{diagnostic.NotAStep, "«tests» -f x", "run tests …"},
	{diagnostic.NotAStep, "«prnit» \"a\"", "print"},
	{diagnostic.NotExpected, "run«:» npm test --reporter=dot", "run npm test --reporter=dot"},
	{diagnostic.NotExpected, "run«:» |", ""},
	{diagnostic.AssignInRun, "«FOO=\"a b\"» npm test", ""},
	{diagnostic.ShellSign, "run scp «server:/var/log/*.log» .", `"server:/var/log/*.log"`},
	{diagnostic.NotExpected, "run«:» ./deploy.sh --service api --region eu-west-1 --tag v1.2.3 --only web --dry-run", "run ./deploy.sh --service api --region eu-west-1 --tag v1.2.3 --only web --dry-run"},
	{diagnostic.NotAQuestion, "if a is not \"b\" or «\"c\"» {\n    run d\n  }", ""},
	{diagnostic.NotAQuestion, "if a is \"b\" or «\"c\"» {\n    run d\n  }", `a is "c"`},
	{diagnostic.ShellSign, "x = «$(run date)»", "run date"},
	{diagnostic.ShellSign, "x = «$(date)»", "run date"},
	{diagnostic.ShellSign, "x = «$(CC)»", ""},
	{diagnostic.NotInLanguage, "«do» npm test", ""},
	{diagnostic.NotExpected, "run«:» npm test", "run npm test"},
	{diagnostic.NotExpected, "print«:» \"a\"", `print "a"`},
	{diagnostic.Reserved, "«run»: text = \"a\"", "my_run"},
	{diagnostic.UnknownBlock, "«do» {\n    run b\n  }", ""},
	{diagnostic.NoType, "b«:»= 1", ""},
	{diagnostic.NoType, "a«:»\ntask b {\n  run c\n}", ""},
	{diagnostic.NotAStep, "«echo» \"a\"", "run echo …"},
	{diagnostic.ProgramAsValue, "sha = «git» rev-parse HEAD", "run git …"},
	{diagnostic.NotExpected, `x = «quiet» in "web" run g a=1`, `x = in "web" run g a=1`},
	{diagnostic.NotExpected, `env X = «quiet» in dir run g`, `env X = in dir run g`},
	{diagnostic.NotExpected, `x = «quiet» run g`, `x = run g`},
	{diagnostic.NotExpected, `x = «quiet» in "web" g`, ""},
	{diagnostic.NoCommand, "«run»", ""},
	{diagnostic.AssignInRun, "run «LOG_LEVEL=error» npm test", ""},
	{diagnostic.NoBlock, "«task test»\n  run a\n}", ""},
	{diagnostic.NoBlock, "«on exit»", ""},
	{diagnostic.OpenBlock, "«task a {»\n  print \"a\"", ""},
	{diagnostic.EmptyBlock, "run a {\n    «on error» {\n    }\n  }", ""},
	{diagnostic.OnErrorOutside, "run a «on error» {\n    print \"b\"\n  }", ""},
	{diagnostic.OnErrorOutside, "run a «on error» { print \"b\" }", ""},
	{diagnostic.OnErrorOutside, "x = in \"web\" run a «on error» {\n    print \"b\"\n  }", ""},
	{diagnostic.OnErrorOutside, "check a «on error» {\n    print \"b\"\n  }", ""},
	// A space before the { would only give the error above.
	{diagnostic.OnErrorOutside, "run a «on error»{\n    print \"b\"\n  }", ""},
	// A typo of run gives run, because run rn would call a program rn.
	{diagnostic.NotAStep, "«rn» echo c", "run"},
	// A task with more indentation than the line of its block is inside it, and the } of the block is not missing.
	{diagnostic.NotExpected, "task a {\n  «task» b {\n    run c\n  }\n  run d\n}", ""},
	{diagnostic.NotExpected, "task a {\n  «function» b {\n    run c\n  }\n  run d\n}", ""},
	{diagnostic.NotExpected, "task a { «task» b { run c } }", ""},
	{diagnostic.OpenBlock, "«task a {»\n  run c\ntask b {\n  run d\n}", ""},
	{diagnostic.NotExpected, "run a «on exit» {\n    print \"b\"\n  }", ""},
	{diagnostic.NotExpected, "needs b «on» error {\n    print \"b\"\n  }", ""},
	{diagnostic.NotExpected, "run a {\n    stdin \"x\" «on» error {\n      print \"b\"\n    }\n  }", ""},
	{diagnostic.UnknownBlock, "«on finish» {\n    print \"a\"\n  }", "on exit {"},
	{diagnostic.UnknownBlock, "«on_exit» {\n    print \"a\"\n  }", "on exit {"},
	{diagnostic.UnknownBlock, "«parallel» {\n    print \"a\"\n  }", ""}, // on exit would run the steps in another order
	{diagnostic.UnknownBlock, "«loop» {\n    print \"a\"\n  }", ""},
	{diagnostic.UnknownBlock, "run a {\n    «on_error» {\n      print \"b\"\n    }\n  }", "on error {"},
	{diagnostic.NotInLanguage, "«set» -e", ""},
	{diagnostic.ProgramAsValue, "x = «glob» \"src/*.ts\"", ""},
	{diagnostic.NotAValue, "for f in «src/*.ts» {\n    print f\n  }", ""},
	{diagnostic.NotAStep, "«@output»", "print @output"},
	{diagnostic.CdNoEffect, "«cd» web && ls", `in "web" run …`},
	{diagnostic.CdNoEffect, "«cd» $target", ""},
	{diagnostic.CdNoEffect, "«cd»", ""},
	{diagnostic.NotAValue, "print «@args...»", ""},
	{diagnostic.NotExpected, "needs b «{»\n    run a\n  }", ""},
	{diagnostic.MissingPart, `file "a" move «"b"»`, ""},
	{diagnostic.NoText, "«confirm»", ""},
	{diagnostic.NoElse, "mode = \"a\" «if» watch", ""},
	{diagnostic.NoSeparator, "x = list a «join»", ""},
	{diagnostic.PadSide, "x = text n pad «3» with \"0\"", ""},
	{diagnostic.NowForm, "x = «now»", ""},
	{diagnostic.UnknownAction, `folder "a" «rename» to "b"`, ""},
	{diagnostic.UnknownAction, `x = text a «lins»`, "lines"},
	{diagnostic.PathFirst, `file «write» "a" "b"`, ""},
	{diagnostic.NeedsFamily, "x = «files size»", ""},
	{diagnostic.NeedsFamily, "a = \"xyz\"\n  if «a contains \"y\"» {", `text a contains "y"`},
	{diagnostic.LockQuotes, "task a lock «\"db\"» {\n  run b\n}", ""},
	{diagnostic.NotExpected, "task a {\n  param to: «\"staging\"»\n  print to\n}", ""},
	{diagnostic.JSONColon, "x = json {\n    text«:» \"a\"\n  }", ""},
	{diagnostic.Comma, "task a {\n  needs lint«,» test\n}", ""},
	{diagnostic.Parentheses, "if fast and staging «or» force {", ""},
	{diagnostic.NotWithIs, "if (a\n    and «not env is production») {", "env is not production"},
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
	{diagnostic.NeedsLate, "task a {\n  b = run c {\n    on error {\n      run d\n      b = \"e\"\n    }\n  }\n  «needs» c\n}", ""},
	{diagnostic.NeedsLate, "task a {\n  env B = \"b\"\n  «needs» c\n}", ""},
	{diagnostic.NeedsLate, "task a {\n  if b {\n    confirm \"c\"\n    run d\n  }\n  «needs» c\n}", ""},
	{diagnostic.NotExpected, "task a {\n  if b {\n    «needs» c\n  }\n}", ""},
	{diagnostic.RunAtTop, "top:sha = «run» git log", ""},
	{diagnostic.RunAtTop, "top:sha = «file» \"a\" read", ""},
	{diagnostic.OnErrorOutside, "«on error» {\n    print \"a\"\n  }", ""},
	{diagnostic.ReturnInTask, "«return» \"a\"", ""},
	{diagnostic.ReturnInTask, "«return» a if b else c", ""},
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
	{diagnostic.NoUnit, "run a {\n    timeout «5 min»\n  }", "5m"},
	{diagnostic.NoUnit, "run a {\n    timeout «5 seconds»\n  }", "5s"},
	{diagnostic.NoUnit, "run a {\n    timeout «5 steps»\n  }", ""},
	{diagnostic.NoUnit, "run a {\n    timeout «5 hello»\n  }", ""},
	{diagnostic.NotExpected, "task a {\n  param to: «secret or nil»\n  print \"a\"\n}", ""},
	{diagnostic.ChoiceComma, "task a {\n  param to: «secret | nil»\n  print \"a\"\n}", ""},
	{diagnostic.ChoiceComma, "task a {\n  param to: «dev|stg» = dev\n  print to\n}", "dev or stg"},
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
	{diagnostic.NeedsFamily, "x = []\n  «x add \"a\"»", `list x add "a"`},
	{diagnostic.TooEarly, "env PORT = «3000»", `"3000"`},
	{diagnostic.NeedsFamily, "a = \"b\"\n  c = «a extract /b (c)/i» # d", "text a extract /b (c)/i"},
	{diagnostic.NeedsFamily, "a = \"b\"\n  c = «a extract /" + strings.Repeat("long ", 20) + "/»", "text a extract /" + strings.Repeat("long ", 20) + "/"},
	{diagnostic.NeedsFamily, "a = \"b\"\n  c = «a replace \"b\" with \"d\"» # e", ""},
	{diagnostic.NeedsFamily, "if «docker exists» { run ls }", "program docker exists"},
	{diagnostic.NotExpected, "a = \"b\"\n  c = «lines a»", "text a lines"},
	{diagnostic.NotExpected, "a = \"b\"\n  c = «extract a /b (c)/i» # d", "text a extract /b (c)/i"},
	{diagnostic.NotExpected, "a = \"b\"\n  c = «contains a \"b\"»", `text a contains "b"`},
	{diagnostic.NotExpected, "a = \"b\"\n  c = «upper a»", ""},
	{diagnostic.NotExpected, "c = «read \"a.txt\"»", `file "a.txt" read`},
	{diagnostic.NotExpected, "a = [\"b\"]\n  c = a«[»0]", ""},
	{diagnostic.NotExpected, "a = [\"b\"]\n  print a«[»0]", ""},
	{diagnostic.NotExpected, "a = [\"b\"]\n  if a«[»0] is \"b\" {", ""},
	{diagnostic.NotExpected, "print a «+» 1", ""},
	{diagnostic.NotExpected, "list all add a «+» 1", ""},
	{diagnostic.NotExpected, "list all add «text» a lines", ""},
	{diagnostic.NotExpected, "list all add «run» ls", ""},
	{diagnostic.NotExpected, `«write» "a" to "b"`, ""},
	{diagnostic.NotExpected, `«delete» "b"`, ""},
	{diagnostic.NotExpected, `«create» "b"`, ""},
	{diagnostic.NotExpected, `if "b" «in» all {`, ""},
	{diagnostic.NotExpected, `if b «in» all and c {`, ""},
	{diagnostic.NotExpected, `if a «=>» 5 {`, ""},
	{diagnostic.NotExpected, "task a {\n  «include» \"b.dale\"\n}", ""},
	{diagnostic.NotInLanguage, "for x in all {\n    «break»\n  }", ""},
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
	{diagnostic.NotExpected, "x = run a b {\n    «print» \"c\"\n  }", ""},
	{diagnostic.NotExpected, "task a {\n  param b: a or «\"b c\"»\n  run c ${b}\n}", ""},
	{diagnostic.ChoiceComma, "task a {\n  param b: «\"dev\", \"stg\"» = dev\n  run c ${b}\n}", "dev or stg"},
	{diagnostic.NotExpected, "task a {\n  param b: «18»\n  run c ${b}\n}", ""},
	{diagnostic.NotExpected, "task a {\n  param b: 18 or «+»20\n  run c ${b}\n}", ""},
	{diagnostic.NotExpected, "task a {\n  param b: 18 or «20.»\n  run c ${b}\n}", ""},
	{diagnostic.ChoiceComma, "task a {\n  param b: «18, t3.micro»\n  run c ${b}\n}", "18 or t3.micro"},
	{diagnostic.NotAValue, "x = «notes.txt»", `"notes.txt"`},
	{diagnostic.NotExpected, "task a {\n  param b: «\"a b\"» or \"c\"\n  run c ${b}\n}", ""},
	{diagnostic.ChoiceComma, "task a {\n  param b: «\"18\" | \"3.10\"»\n  run c ${b}\n}", "18 or 3.10"},
	{diagnostic.ShellVariable, "run awk \"{print «$1»}\" a", ""},
	{diagnostic.ShellVariable, "run a \"«$@»\"", "${@args...}"},
	{diagnostic.ShellVariable, "run a «$@»", "${@args...}"},
	{diagnostic.ShellVariable, "for x in «$@» {", "@args"},
	{diagnostic.ShellVariable, "run a b«$5»", ""},
	{diagnostic.ShellVariable, "run a \"«$$»HOME\"", ""},
	{diagnostic.ShellVariable, "run a \"«$$»\"", ""},
	{diagnostic.ShellVariable, "print «$#»", ""},
	{diagnostic.BadEscape, "run a b«\\$5$HOME»\"c\"", `"\$5\$HOME"`},
	{diagnostic.BadEscape, "run a «\\${x}»", `"\${x}"`},
	{diagnostic.BadEscape, "run a «\\$5\\n»", ""},
	{diagnostic.ShellSign, "run a «$((1 + 1))»", ""},
	{diagnostic.ShellSign, "x = «$((1 + 1))»", ""},
	{diagnostic.NotExpected, "in \"web\" «sha =» run git log -1", `sha = in "web" run git log -1`},
	{diagnostic.HelpLate, "task a {\n  b = \"c\"\n  «help» \"d\"\n  run e ${b}\n}", ""},
	{diagnostic.HelpLate, "task a {\n  help \"b\"\n  needs c\n  «help» \"d\"\n}", ""},
	{diagnostic.ParamLate, "task a {\n  b = \"c\"\n  «param» d: text\n}", ""},
	{diagnostic.HelpLate, "task a {\n  help \"b\"\n  «help» \"c\"\n  run d\n}", ""},
	{diagnostic.NotExpected, `if a { print "b" «print» "c" }`, ""},
	{diagnostic.NotInLanguage, `if a { print "b"«;» print "c" }`, ""},
	{diagnostic.ShellSign, "if a { run b«;» run c }", ""},
	{diagnostic.NotExpected, "if a { run «b}»\n  run c", "b }"},
	{diagnostic.NotExpected, "if a { if b { run c «}}»\n  run c", "} }"},
	{diagnostic.NotExpected, "if a { run «\"b\"}» # c\n  run c", `"b" }`},
	{diagnostic.ShellSign, "if a { run «b}c» }\n  run c", `"b}c"`},
	{diagnostic.MissingPart, "if a { print \"b\" «#» }\n  run c", ""},
	{diagnostic.NotExpected, "run jq «{» a, b }", ""},
	{diagnostic.NotExpected, "x = run jq «{» a }", ""},
	{diagnostic.NotExpected, "run npm «test{» timeout 1m }", "test {"},
	{diagnostic.EmptyBlock, "«if» x { }", ""},
	{diagnostic.EmptyBlock, "«check» curl a { }", ""},
	{diagnostic.EmptyBlock, "«check» curl a {\n    # timeout 1m\n  }", ""},
	{diagnostic.NotExpected, "run a «{timeout» 5m }", "{ timeout"},
	{diagnostic.NotExpected, "check a «{timeout» 5m }", "{ timeout"},
	{diagnostic.NotExpected, "run a «b{timeout» 5m }", "b { timeout"},
	{diagnostic.NotExpected, "run a «{on» error { fail \"no\" } }", "{ on"},
	{diagnostic.ShellSign, "run a «{timeout}» b", `"{timeout}"`},
	{diagnostic.EmptyBlock, "run a { «on error» { } }", ""},
	{diagnostic.NoStdinHere, "x = run a { «stdin» \"b\" }", ""},
	{diagnostic.NoTimeout, "«check» a { interval 1s }", ""},
	{diagnostic.UnknownBlock, "run a { «on failure {» print \"b\" } }", "on error {"},
	{diagnostic.CdNoEffect, "if a { «cd» app }", `in "app" run …`},
	{diagnostic.NotInLanguage, `if a { «let» b = "x" }`, `b = "x"`},
	{diagnostic.OpenQuote, `if a { print «"b» }`, `"b"`},
	{diagnostic.NotAStep, "if a { «npm» test }", "run npm …"},
	{diagnostic.NotExpected, "if a { in \"web\" «sha =» run git log }", `sha = in "web" run git log`},
	{diagnostic.TextNeedsQuotes, "if a { fail «no way» }", `"no way"`},
	{diagnostic.NotExpected, "print \"a\" «{» b }", ""},
	{diagnostic.NotExpected, "if a { run b } «run» c", ""},
	{diagnostic.NotExpected, "task a { run b } «task» c { run d }", ""},
	{diagnostic.NotExpected, "task a { run b }\n«}»", ""},
	{diagnostic.NotAQuestion, "if «yes» {", ""},
	{diagnostic.NotAQuestion, "if «no» and a {", ""},
	{diagnostic.NotAQuestion, "x = 1 if «yes» else 2", ""},
	{diagnostic.TooEarly, "«spawn» sleep 125", ""},
	{diagnostic.TooEarly, "«spawn» sleep 125 {\n    run a\n  }", ""},
	{diagnostic.TooEarly, "«spawn»", ""},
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
				t.Errorf("got %s, want %s with %q at %v\n%s", got[0].ID, test.id, test.suggestion, at, shownWithLine(got[0], source))
			}
		})
	}
}

func TestAnAdviceWithAWordOfALaterVersionSaysTheVersion(t *testing.T) {
	for step, word := range map[string]string{
		"break": "skip", "continue": "skip", `write "a" to "b"`: `file "…" write`, `delete "b"`: `file "…" delete`, `create "b"`: `folder "…" create`,
		"x = a[0]": "list a item 0", "print a + 1": "a calculation", "list b add a + 1": "a calculation", "if a => 5 {\n    run b\n  }": ">=",
		"if \"a\" in b {\n    run c\n  }": `list b contains "a"`, "c = upper a": "text a upper", "c = a upper": "", `include "b.dale"`: "include",
		`lock "b"`: "line of a task", `sha256 "b"`: "of a download", "executable": "of a download",
	} {
		_, found := Parse("tasks.dale", "task t {\n  a = \"1\"\n  "+step+"\n}\n")
		if len(found) != 1 || !strings.Contains(found[0].Cause, word) || !strings.HasSuffix(strings.ToLower(found[0].Cause), "comes in version 0.2") || found[0].Suggestion != "" {
			t.Errorf("%s\n%+v", step, found)
		}
	}
	onlyTask(t, "task t {\n  param mode: run or text = run\n  modes = [mode]\n  list modes add run\n  list modes add text\n  print modes\n}\n")
}

func TestALineOfARequestThatStandsAloneSaysItsVersionAndSuggestsNoProgram(t *testing.T) {
	for _, step := range []string{"method GET", `query "a" = "b"`, `header "a" = "b"`, `body "b"`, "retry 3"} {
		_, found := Parse("tasks.dale", "task t {\n  "+step+"\n}\n")
		if len(found) != 1 || !strings.HasSuffix(found[0].Cause, "goes inside the { } of a request. It comes in version 0.3") || found[0].Suggestion != "" {
			t.Errorf("%s\n%+v", step, found)
		}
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

func TestAChoiceThatStartsWithYesSaysToPutAnotherOptionFirst(t *testing.T) {
	for typ, right := range map[string]string{"yes or no «or» auto": "auto or yes or no", "yes or «auto»": "auto or yes"} {
		source, at := marked(t, "task t {\n  param x: "+typ+"\n  print x\n}")
		_, found := Parse("tasks.dale", source)
		if len(found) != 1 || found[0].Place != at || !strings.HasSuffix(found[0].Cause, "another option goes before yes, as in "+right) {
			t.Errorf("%d errors\n%s", len(found), texts(found, source))
		}
		onlyTask(t, "task t {\n  param x: "+right+"\n  print x\n}")
	}
}

func TestEachDollarThatDaleDoesNotReadSaysHowToWriteAPlainOne(t *testing.T) {
	for _, form := range []string{"$name", "$HOME", "$known", "$root", "$(ls)", "$((1+1))", "$?", "$@", "$*", "$1", "$5", "$$", "$!", "$#", "${1}", "${HOME:-x}"} {
		for step, end := range map[string]string{
			"run a " + form:            `. For a $ that is only text, write \$ in quotes`,
			"run a \"b " + form + "\"": `. For a $ that is only text, write \$`,
			"run a {\n    stdin \"\"\"\n    b " + form + "\n    \"\"\"\n  }": `. For a $ that is only text, write \$`,
			"x = " + form: `. For a $ that is only text, write \$ in quotes`,
		} {
			source := "task t {\n  known = \"a\"\n  " + step + "\n}\n"
			_, found := Parse("tasks.dale", source)
			if len(found) != 1 || !strings.HasSuffix(found[0].Cause, end) {
				t.Errorf("%s\n%s", source, texts(found, source))
			}
		}
		plain := `"` + strings.ReplaceAll(form, "$", `\$`) + `"`
		if _, found := Parse("tasks.dale", "task t {\n  run a "+plain+"\n  x = "+plain+"\n}\n"); len(found) != 0 {
			t.Errorf("%s has an error\n%s", plain, texts(found, plain))
		}
	}
}

func TestTheAdviceForASettingThatOnlyARunAloneTakes(t *testing.T) {
	const first = "if run calls a function, put %s inside the function. If it starts a program, keep the other lines of the block and write:\n"
	tests := []struct{ step, setting, code string }{
		{"b: secret = run act {\n    on error {\n      b = \"\"\n    }\n    «stdin» \"c\"\n  }", "stdin", "run act {\n  stdin \"c\"\n  b: secret = @output\n}"},
		{"env B = \\\n    run act {\n    «stdin» \\\n      \"c\" # d\n  }", "stdin", "run act {\n  stdin  \"c\"\n  env B = @output\n}"},
	}
	for _, test := range tests {
		source, at := marked(t, test.step)
		_, found := Parse("tasks.dale", source)
		want := strings.Replace(first, "%s", test.setting, 1) + test.code
		if len(found) != 1 || found[0].Place != at || found[0].Next != want {
			t.Errorf("%d errors\n%s\nwant %s", len(found), texts(found, source), want)
		}
	}
}

func TestAChoiceBetweenTwoValuesNeedsANameInTheLineBefore(t *testing.T) {
	long := strings.Repeat("long ", 20)
	tests := []struct{ step, next string }{
		{`print name «if» watch else other`, "result = name if watch else other\nprint result"},
		{"function f {\n  return target «if» ready is yes and a else \"b\"\n}\ntask t {\n  run f\n}", "result = target if ready is yes and a else \"b\"\nreturn result"},
		{`print "C:\\ # x" «if» b else "y\\"`, `result = "C:\\ # x" if b else "y\\"` + "\nprint result"},
		{`print "a" «if» b else c # d`, "result = \"a\" if b else c\nprint result"},
		{"print a \\\n    «if» b else \\\n    \"" + long + "\"", "result = a  if b else  \"" + long + "\"\nprint result"},
		{"result = \"a\"\n  print result «if» b else c", "my_result = result if b else c\nprint my_result"},
	}
	for _, test := range tests {
		source, at := marked(t, test.step)
		_, found := Parse("tasks.dale", source)
		if len(found) != 1 || found[0].Place != at || found[0].Suggestion != "" || found[0].Next != "write these two lines:\n"+test.next {
			t.Errorf("%d errors\n%s\nwant %s", len(found), texts(found, source), test.next)
		}
	}
	source, _ := marked(t, "print «stay if you can»")
	if _, found := Parse("tasks.dale", source); len(found) != 1 || found[0].Suggestion != `"stay if you can"` {
		t.Errorf("a sentence without quotes\n%s", texts(found, source))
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
		all.WriteString(string(d.ID) + " " + shownWithLine(d, source) + "\n")
	}
	return all.String()
}

// shownWithLine gives the text of a problem with the line of the file, as dale shows it.
func shownWithLine(d diagnostic.Problem, source string) string {
	file, _ := Parse("tasks.dale", source)
	return file.Excerpt().Show(d).String()
}

func TestAProgramCanGetTheWordsOnErrorWhereNoBlockFollowsOrInQuotes(t *testing.T) {
	onlyTask(t, "task t {\n  run a on error\n  run a on \"error\" {\n    print \"b\"\n  }\n  run a on exit\n}\n")
}
