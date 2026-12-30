package main

import (
	"strings"
	"testing"
)

// asked puts lines in a task that then asks about a text with their value. name has the value.
func asked(lines, name string) string {
	return "task a {\n" + lines + "  label = \"by ${" + name + "}\"\n  print label\n  confirm \"Sort ${label}?\"\n  quiet run act ${label}\n}\n"
}

func TestANameNeverMakesASecret(t *testing.T) {
	for name, one := range map[string]struct {
		file, given string
		programs    int
	}{
		"a text of the file":   {asked("  api_key = \"name\"\n", "api_key"), "", 0},
		"a param":              {asked("  param api_key: text\n", "api_key"), "--api-key=name", 0},
		"a variable":           {asked("  env API_TOKEN: text\n", "API_TOKEN"), "", 0},
		"an output":            {asked("  api_key = run act\n", "api_key"), "", 1},
		"an output, with type": {asked("  api_key: text = run act\n", "api_key"), "", 1},
		"an output, variable":  {asked("  env API_KEY = run act\n", "API_KEY"), "", 1},
	} {
		t.Run(name, func(t *testing.T) {
			s := newStage(t, one.file, "API_TOKEN=name")
			c := s.start(strings.Fields("a --confirm " + one.given)...)
			for range one.programs {
				s.next().end(0, "name\n")
			}
			s.next().end(1, "the program says name\n")
			output := s.expect(c, 1)
			for _, want := range []string{"by name\n", "Sort by name?", "the program says name\n", `label is "by name"`} {
				expectText(t, output, want)
			}
		})
	}
}

// docs/language.md, section 2.3: nobody writes a secret in the file. A statement gives one error, which shows no secret of
// its lines, also if it has two.
func TestASecretWrittenInTheFileIsAnErrorInEachPlaceAndAppearsInNone(t *testing.T) {
	const f = "function f {\n  param s: secret\n  param t: secret = \"\"\n  run act ${s} ${t}\n}\ntask b {\n  param s: secret\n  run act ${s}\n}\n"
	const wrong = "error: a secret has no written value\n"
	for step, errors := range map[string]int{
		`run f s="K3YVAL" t=K4YVAL`:                       1,
		`run f t="K4YVAL" s="K3YVAL" more`:                1,
		`run f s = "K3YVAL"`:                              1,
		`needs b s=K3YVAL`:                                1,
		"x: secret = run act\n  x = \"K3YVAL\"":           1,
		"env X: secret = \"\"\n  env X = \"K3YVAL\"":      1,
		"x: list of secret = []\n  list x add \"K3YVAL\"": 1,
		"run f \\\n    s=K3YVAL \\\n    t=K4YVAL":         1,
	} {
		output, _ := newStage(t, f+"task a {\n  "+step+"\n}\n").perform(2, nil, "--check")
		if got := strings.Count(output, wrong); got != errors {
			t.Errorf("%s: %d errors, want %d:\n%s", step, got, errors, output)
		}
		if strings.Contains(output, "K3YVAL") || strings.Contains(output, "K4YVAL") {
			t.Errorf("%s: the error shows a secret:\n%s", step, output)
		}
	}
}

func TestAnEmptySecretAndANameThatOnlyHeldOneTakeAWrittenValue(t *testing.T) {
	newStage(t, "env T: secret = \"\"\nfunction f {\n  param s: secret\n  run act ${s}\n}\ntask a {\n  run f s=${T}\n  run f s=\"\"\n  key = T\n  key = \"none\"\n  run act ${key}\n}\n").perform(0, nil, "--check")
}

// A line about the top would show the value, so the error of the secret comes first.
func TestASecretOfTheTopWrittenAgainInATaskAppearsInNoError(t *testing.T) {
	for _, file := range []string{
		"env TOK: secret\ntask a {\n  env TOK = \"K3YVAL\"\n  run act\n}\n",
		"tok: secret = \"\"\ntask a {\n  tok = \"K3YVAL\"\n  run act ${tok}\n}\n",
	} {
		output, _ := newStage(t, file).perform(2, nil, "--check")
		expectText(t, output, "error: a secret has no written value\n")
		if strings.Contains(output, "K3YVAL") {
			t.Errorf("the error shows the secret:\n%s", output)
		}
	}
}
