package check

import (
	"strings"
	"testing"

	"github.com/is-equal/dale/internal/diagnostic"
	"github.com/is-equal/dale/internal/language/syntax"
)

// problemsIn gives what dale finds in the steps of a task, or in a whole file.
func problemsIn(text string) (source string, found []diagnostic.Problem) {
	source = wholeFile(text)
	file, found := syntax.Parse("tasks.dale", source)
	if len(found) == 0 {
		_, found = Check(file)
	}
	return source, found
}

// pasted puts a text in the place of the wrong piece.
func pasted(source string, at diagnostic.Place, text string) string {
	lines := strings.Split(source, "\n")
	line := []rune(lines[at.Line-1])
	lines[at.Line-1] = string(line[:at.Column-1]) + text + string(line[at.Column-1+at.Width:])
	return strings.Join(lines, "\n")
}

const withParam = "\nfunction f {\n  param t: text\n  print t\n}"

func TestAPastedSuggestionLeavesNoOtherError(t *testing.T) {
	for _, one := range []struct{ wrong, message, cause, suggestion string }{
		{"run ls @args", "@args is only text here", "in a command, a list of dale is ${@args...}", "${@args...}"},
		{"run ls ${args...}", "args does not exist", "the values that dale gives begin with @", "${@args...}"},
		{"run ls ${args}", "args does not exist", "the values that dale gives begin with @", "${@args...}"},
		{"run ls \"${args}\"", "args does not exist", "the values that dale gives begin with @", "${@args...}"},
		{"run ls \"${@args}\"", "@args is a list", "${@args} is one argument, and a list has many", "${@args...}"},
		{"files = [\"a\"]\nrun ls ${files...} ${fils}", "fils does not exist", "no line gives it a value", "${files...}"},
		{"task a {\n  run f l=${args...}\n}\nfunction f {\n  param l: list of text\n  run ls ${l...}\n}", "args does not exist", "the values that dale gives begin with @", "${@args...}"},
		{"files = [\"a\"]\nfor x in fils {\n  run ls ${x} ${files...}\n}", "fils does not exist", "no line gives it a value", "files"},

		{"task a {\n  run f t = x\n}" + withParam, "t is not name=value", "a function takes name=value without spaces, and other words after --", "t=x"},
		{"task a {\n  run f t =\"a b\"\n}" + withParam, "t is not name=value", "a function takes name=value without spaces, and other words after --", "t=\"a b\""},
		{"task a {\n  run f t= x\n}" + withParam, "x is not name=value", "a function takes name=value without spaces, and other words after --", "t=x"},
		{"task a {\n  run f w\n}" + withParam, "w is not name=value", "a function takes name=value without spaces, and other words after --", "t=w"},

		{"z = \"a\"\nprint \"${ z }\"", "only a name goes inside ${ }", "the name goes without spaces inside ${ }", "${z}"},
		{"run ls ${ @args ... }", "only a name goes inside ${ }", "the name goes without spaces inside ${ }", "${@args...}"},
		{"z = \"a\"\nprint ${ z }", "only a name goes inside ${ }", "the name goes without spaces, and here also without ${ }", "z"},
	} {
		source, found := problemsIn(one.wrong)
		if len(found) != 1 || found[0].Message != one.message || found[0].Cause != one.cause || found[0].Suggestion != one.suggestion {
			t.Errorf("%s\ngot  %+v\nwant %+v", source, found, one)
			continue
		}
		if fixed, left := problemsIn(pasted(source, found[0].Place, one.suggestion)); len(left) > 0 {
			t.Errorf("%s\nstill has %+v", fixed, left)
		}
	}
}

// Each of these has no name to suggest, and the cause says what to do.
func TestAMistakeWithoutARightPieceHasNoSuggestion(t *testing.T) {
	const noAccent = "a name has only the letters a to z, digits and _, without accents"
	for _, one := range []struct{ wrong, message, cause string }{
		{"if foo {\n  run ls\n}", "foo does not exist", "no line gives it a value"},
		{"if foo is \"x\" {\n  run ls\n}", "foo does not exist", "no line gives it a value"},
		{"for x in foo {\n  run ls ${x}\n}", "foo does not exist", "no line gives it a value"},
		{"if file {\n  run ls\n}", "file does not exist", "file is a word of dale, and no value has this name"},
		{"if FOO is \"x\" {\n  run ls\n}", "FOO does not exist", "dale reads a variable only after a line such as env FOO: text"},
		{"print \"a ${args}\"", "args does not exist", "the values that dale gives begin with @. @args is a list, and a text has one value"},
		{"x = \"a\"\nif x is b {\n  run ls\n}", "", ""},

		{"list foo add \"x\"", "foo does not exist", "no line gives it a value"},
		{"x = file x read\nprint x", "x does not exist yet", "no line above gives it a value"},
		{"list foo add \"x\"\nfoo = []\nrun ls ${foo...}", "foo does not exist yet", "line 3 gives it its first value"},

		{"x = print \"a\"", "print is not a value", "print is a word of dale, and it gives back no value"},
		{"x = return \"a\"", "return is not a value", "return is a word of dale, and it gives back no value"},
		{"env X = check act", "check is not a value", "check is a word of dale, and it gives back no value"},
		{"x = exit 1", "exit is not a value", "fail \"…\" stops the task, and return ends it as done"},
		{"x = try act", "try is not a value", "on error, in the block of a command, says what to do if it fails"},

		{"task a {\n  run f t=a b\n}" + withParam, "b is not name=value", "a function takes name=value without spaces, and other words after --"},
		{"task a {\n  run f t=a t = b\n}" + withParam, "t is not name=value", "a function takes name=value without spaces, and other words after --"},

		{"return 1", "a task cannot return a value", "only a function returns a value"},
		{"fail \"\"", "fail has no text", "the person needs to know what went wrong"},
		{"fail \" \"", "fail has no text", "the person needs to know what went wrong"},

		{"x = [\"a\"]\nif x is empty {\n  run ls\n}", "a text needs quotes", "a text with nothing is \"\", and a list with nothing is []"},

		{"café = \"a\"", "café cannot be a name", noAccent},
		{"época = \"a\"", "época cannot be a name", noAccent},
		{"forêt = \"a\"", "forêt cannot be a name", noAccent},
		{"cafe\u0301: text = \"a\"", "cafe\u0301 cannot be a name", noAccent},
		{"for é in [\"a\"] {\n  run ls\n}", "é cannot be a name", noAccent},
		{"env AÇÃO = \"a\"\nrun ls", "AÇÃO cannot be a name", noAccent},
		{"task a {\n  param café: text\n  run ls\n}", "café cannot be a name", noAccent},
		{"task construção {\n  run ls\n}", "construção cannot be a name", "a name has only the letters a to z, digits, - and _, without accents"},
		{"café = \"a\"\ntask a {\n  run ls\n}", "café cannot be a name", noAccent},

		{"y = file \"$d/x\" read\nprint y", "$d is not a value", "dale does not read shell variables. For a $ that is only text, write \\$"},
		{"dist = file \"$dst/x\" read\nprint dist", "$dst is not a value", "dale does not read shell variables. For a $ that is only text, write \\$"},
	} {
		source, found := problemsIn(one.wrong)
		if one.message == "" { // here a text can go, so the quotes are right
			if len(found) != 1 || found[0].Suggestion != `"b"` {
				t.Errorf("%s\ngot  %+v", source, found)
			}
			continue
		}
		if len(found) != 1 || found[0].Message != one.message || found[0].Cause != one.cause || found[0].Suggestion != "" {
			t.Errorf("%s\ngot  %+v\nwant %+v", source, found, one)
		}
	}
}

func TestAQuestionAboutTrueSaysALineThatWorks(t *testing.T) {
	for wrong, one := range map[string]struct{ next, right string }{
		"if true {\n  run ls\n}": {"write ready = yes in a line before the if, and ready in the place of true", "ready = yes\nif ready {\n  run ls\n}"},
		"ready = no\nif ready {\n  run ls\n} else if not False {\n  run ls\n}": {
			"write my_ready = no in a line before the if, and my_ready in the place of False",
			"ready = no\nmy_ready = no\nif ready {\n  run ls\n} else if not my_ready {\n  run ls\n}",
		},
	} {
		source, found := problemsIn(wrong)
		if len(found) != 1 || found[0].Next != one.next || found[0].Suggestion != "" {
			t.Errorf("%s\ngot  %+v\nwant %s", source, found, one.next)
		}
		if source, left := problemsIn(one.right); len(left) > 0 {
			t.Errorf("%s\nstill has %+v", source, left)
		}
	}
	if source, found := problemsIn("x = yes\nif true is x {\n  run ls\n}"); len(found) != 1 || found[0].Suggestion != "yes" {
		t.Errorf("%s\ngot  %+v", source, found)
	}
}

func TestAProgramInQuotesInTheFunctionWithItsNameIsRight(t *testing.T) {
	if source, found := problemsIn("function ls {\n  run \"ls\" -la\n}\ntask a {\n  run ls\n}"); len(found) > 0 {
		t.Errorf("%s\ngot %+v", source, found)
	}
	if source, found := problemsIn("function ls {\n  run \"ls\" -la\n}\ntask a {\n  run \"ls\"\n}"); len(found) != 1 || found[0].Place.Line != 5 {
		t.Errorf("%s\ngot %+v", source, found)
	}
}

// The line of the warning for a secret keeps the default, and names each other line that changes with it.
func TestTheLineForASecretWithADefaultOrAnOnErrorIsWhole(t *testing.T) {
	for wrong, one := range map[string]struct{ next, right string }{
		"env API_TOKEN: text = \"\"\nrun ls":  {"env API_TOKEN: secret = \"\"", "env API_TOKEN: secret = \"\"\nrun ls"},
		"env API_TOKEN: text = \"a\"\nrun ls": {"env API_TOKEN: secret", "env API_TOKEN: secret\nrun ls"},
		"env API_TOKEN = run act {\n  on error {\n    env API_TOKEN = \"z\"\n  }\n}\nrun ls": {
			"api_token: secret = run act {\nand after it env API_TOKEN = api_token\nand in its on error api_token = in the place of env API_TOKEN =, with no value that the file writes",
			"api_token: secret = run act {\n  on error {\n    api_token = \"\"\n  }\n}\nenv API_TOKEN = api_token\nrun ls",
		},
		"env API_TOKEN = run act { on error { fail \"no\" } }\nrun ls": {
			"api_token: secret = run act { on error { fail \"no\" } }\nand after it env API_TOKEN = api_token",
			"api_token: secret = run act { on error { fail \"no\" } }\nenv API_TOKEN = api_token\nrun ls",
		},
	} {
		source, found := problemsIn(wrong)
		if len(found) != 1 || found[0].ID != diagnostic.WarnSecret || found[0].Next != "if nobody may see it, write "+one.next {
			t.Errorf("%s\ngot  %+v\nwant %s", source, found, one.next)
		}
		if source, left := problemsIn(one.right); len(left) > 0 {
			t.Errorf("%s\nstill has %+v", source, left)
		}
	}
}

func TestAWrongPatternWithAValueShowsThePieceOfTheFile(t *testing.T) {
	const steps = "z = \"a\"\ny1 = \"b\"\ny = text @system extract %s\nprint \"${y}${y1}${z}\""
	for pattern, cause := range map[string]string{
		"/${z}(/":      "missing closing ): `${z}(`",
		"/[${z}/":      "missing closing ]: `[${z}`",
		"/${y1}[${z}/": "missing closing ]: `[${z}`",
	} {
		source, found := problemsIn(strings.Replace(steps, "%s", pattern, 1))
		if len(found) != 1 || found[0].ID != diagnostic.BadPattern || found[0].Cause != cause {
			t.Errorf("%s\ngot  %+v\nwant %s", source, found, cause)
		}
	}
	// Only the run knows the value, so it can be right.
	for _, pattern := range []string{"/[${z}-z]/", "/[y-${z}]/"} {
		if source, found := problemsIn(strings.Replace(steps, "%s", pattern, 1)); len(found) > 0 {
			t.Errorf("%s\ngot %+v", source, found)
		}
	}
}
