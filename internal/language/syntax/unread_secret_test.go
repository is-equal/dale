package syntax

import (
	"strings"
	"testing"

	"github.com/is-equal/dale/internal/diagnostic"
)

// unreadTail stops the parser at a """ that is never closed, above the function whose param is a secret.
const unreadTail = "task a {\n  rn signin token=\"hunter2x\"\n}\ntask b {\n  print \"\"\"\n}\nfunction signin {\n  param token: %s\n  run act ${token}\n}\n"

func TestAPartThatTheParserDidNotReadAndThatNamesTheTypeSecretHidesTheLineOfEachError(t *testing.T) {
	file, problems := Parse("tasks.dale", strings.Replace(unreadTail, "%s", "secret", 1))
	if shown := shownAll(file, file.WithSecrets(problems)); strings.Contains(shown, "hunter2x") || !strings.Contains(shown, notShown) {
		t.Errorf("an error shows a line above a part that dale did not read:\n%s", shown)
	}
}

func TestAPartThatTheParserDidNotReadWithoutTheTypeSecretKeepsTheLinesOfTheErrors(t *testing.T) {
	file, problems := Parse("tasks.dale", strings.Replace(unreadTail, "%s", "text", 1))
	if shown := shownAll(file, file.WithSecrets(problems)); !strings.Contains(shown, `rn signin token="hunter2x"`) {
		t.Errorf("an error hides its line, although no part of the file can declare a secret:\n%s", shown)
	}
}

// skippedBlocks have a statement whose block the parser goes over after its error, with the declaration of the param token
// inside, and a broken call that gives a written value to token.
var skippedBlocks = map[string]string{
	"a word of the top with a typo":  "tsk shipit {\n  param token: %s\n  run ./shipit.sh ${token}\n}\ntask ci {\n  rn shipit token=\"hunter2x\"\n}\n",
	"a step at the top":              "run ./setup.sh {\n  param token: %s\n}\ntask ci {\n  rn shipit token=\"hunter2x\"\n}\n",
	"the rest of a broken line":      "function shipit {\n  run ./shipit.sh\n}\ntask setup {\n  print \"a\" ä { param token: %s }\n}\ntask ci {\n  rn shipit token=\"hunter2x\"\n}\n",
	"lines of a text without its \"": "function shipit {\n  print \"a\n  param token: %s\n  \"\n  run ./shipit.sh ${token}\n}\ntask ci {\n  rn shipit token=\"hunter2x\"\n}\n",
	"a form of a later version":      "task setup {\n  download \"https://example.com/a\" {\n    param token: %s\n  }\n}\ntask ci {\n  rn shipit token=\"hunter2x\"\n}\n",
}

func TestABlockThatTheParserSkipsAndThatNamesTheTypeSecretHidesTheLineOfEachError(t *testing.T) {
	for name, source := range skippedBlocks {
		file, problems := Parse("tasks.dale", strings.Replace(source, "%s", "secret", 1))
		if shown := shownAll(file, file.WithSecrets(problems)); strings.Contains(shown, "hunter2x") || !strings.Contains(shown, notShown) {
			t.Errorf("%s: an error shows a line, although a skipped block can declare a secret:\n%s", name, shown)
		}
	}
}

func TestABlockThatTheParserSkipsWithoutTheTypeSecretKeepsTheLinesOfTheErrors(t *testing.T) {
	for name, source := range skippedBlocks {
		file, problems := Parse("tasks.dale", strings.Replace(source, "%s", "text", 1))
		if shown := shownAll(file, file.WithSecrets(problems)); !strings.Contains(shown, `rn shipit token="hunter2x"`) {
			t.Errorf("%s: an error hides its line, although no part of the file can declare a secret:\n%s", name, shown)
		}
	}
}

func TestTheNameOfAForOverAnyListThatReadsASecretTouchesTheSecret(t *testing.T) {
	for _, list := range []string{"text TOKEN lines", `[TOKEN, "b"]`, `["x${TOKEN}", "b"]`, `text @system extract /a${TOKEN}/g`} {
		source := "env TOKEN: secret\ntask a {\n  for line in " + list + " {\n    if line is hunter2x { print \"a\" }\n  }\n}\n"
		file, problems := Parse("tasks.dale", source)
		if len(problems) > 0 {
			t.Fatalf("for line in %s: %s", list, problems[0].Message)
		}
		// The check gives the error of the text without quotes.
		quotes := diagnostic.New(diagnostic.TextNeedsQuotes, diagnostic.Place{File: "tasks.dale", Line: 4, Column: 16, Width: 8}, "hunter2x")
		if shown := shownAll(file, file.WithSecrets([]diagnostic.Problem{quotes})); strings.Contains(shown, "hunter2x") || !strings.Contains(shown, notShown) {
			t.Errorf("for line in %s: the error shows the line:\n%s", list, shown)
		}
	}
}
