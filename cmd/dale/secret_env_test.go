package main

import (
	"strings"
	"testing"
)

// The mark of the function comes after the program of the caller, so --check says to put it at the program.
func TestCheckSaysThatTheVariableOfAFunctionIsMarkedLate(t *testing.T) {
	const deploy = "function deploy {\nenv DEPLOY_TOKEN: secret\nrun act ${DEPLOY_TOKEN}\n}\n"
	for name, one := range map[string]struct {
		task string
		line string // of the program, or empty for no warning
	}{
		"of the task":               {"task a {\nenv DEPLOY_TOKEN = run act mint\nrun deploy\n}\n", "2:5"},
		"through another function":  {"task a {\nenv DEPLOY_TOKEN = run act mint\nrun around\n}\nfunction around {\nrun deploy\n}\n", "2:5"},
		"in an if of the function":  {"task a {\nenv DEPLOY_TOKEN = run act mint\nrun maybe\n}\nfunction maybe {\nif file \"none\" exists {\nenv DEPLOY_TOKEN: secret\nrun act ${DEPLOY_TOKEN}\n}\n}\n", "2:5"},
		"already marked":            {"task a {\ndeploy_token: secret = run act mint\nenv DEPLOY_TOKEN = deploy_token\nrun deploy\n}\n", ""},
		"a written value":           {"task a {\nenv DEPLOY_TOKEN = \"\"\nrun deploy\n}\n", ""},
		"below the call":            {"task a {\nrun deploy\nenv DEPLOY_TOKEN = run act mint\n}\n", ""},
		"the function sets its own": {"task a {\nenv DEPLOY_TOKEN = run act mint\nrun act x\nrun own\n}\nfunction own {\nminted: secret = run act mint\nenv DEPLOY_TOKEN = minted\nrun deploy\n}\n", ""},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			output, _ := newStage(t, one.task+deploy, "DEPLOY_TOKEN="+token).perform(0, nil, "--check")
			if one.line == "" {
				if strings.Contains(output, "only at line") {
					t.Errorf("nothing comes late:\n%s", output)
				}
				return
			}
			expectText(t, output, "tasks.dale:"+one.line+"  warning: DEPLOY_TOKEN gets the output of a program, and becomes a secret only at line ")
			expectText(t, output, "Next: write deploy_token: secret = run act mint\n        and after it env DEPLOY_TOKEN = deploy_token")
		})
	}
}

// A secret stays a secret, whatever type reads it. The line of the error is not shown when a line of the task declares
// the variable secret, because the line then names a secret: docs/language.md, section 2.5.
func TestASecretThatAFunctionReadsAsATextStaysASecret(t *testing.T) {
	const shown, hidden = "error: X is a secret\n\n  confirm", "error: *** is a secret\n  " + lineNotShown
	for name, one := range map[string]struct{ caller, function, want string }{
		"directly":                 {"env X = TOKEN\nrun f", "", shown},
		"through a function":       {"env X = TOKEN\nrun g", "", shown},
		"from an if":               {"if not file \"none\" exists {\nenv X: secret\nrun f\n}", "", hidden},
		"from the header":          {"run f", "header", hidden},
		"in a text":                {"env X = \"a ${TOKEN}\"\nrun f", "", shown},
		"for a function that sets": {"env X = \"plain\"\nrun h", "", shown},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			header := ""
			if one.function == "header" {
				header = "env X: secret\n"
			}
			file := "task a {\nenv TOKEN: secret\n" + header + "print TOKEN\n" + one.caller + "\n}\nfunction g {\nrun f\n}\nfunction h {\nenv TOKEN: secret\nenv X = TOKEN\nrun f\n}\nfunction f {\nenv X: text\nprint \"x is ${X}\"\nrun shown\n}\nfunction shown {\nrun act done\n}\n"
			s := newStage(t, file, "TOKEN="+token, "X="+token)
			plan, _ := s.perform(0, nil, "a", "--dry-run") // perform fails if the token is there
			_ = plan
			output, _ := s.perform(0, nil, "a")
			if strings.Contains(output, "x is") && !strings.Contains(output, "${") {
				t.Errorf("the value has no mark:\n%s", output)
			}
			output, _ = newStage(t, strings.Replace(file, "run shown\n}", "confirm \"Go to ${X}?\"\n}", 1), "TOKEN="+token, "X="+token).perform(2, nil, "--check")
			expectText(t, output, one.want)
		})
	}
}

func TestTheOutputOfAFailureIsHiddenInAFunctionThatGivesASecret(t *testing.T) {
	const mint = "function f {\nCOMMAND\nreturn \"x\"\n}\n"
	for name, command := range map[string]string{
		"of a run":           "run act mint {\non error {\nfail \"got ${@output}\"\n}\n}",
		"of a value":         "y = run act mint {\non error {\nfail \"got ${@output}\"\n}\n}\nprint y",
		"of a check":         "check act mint {\ninterval 1m\ntimeout 1s\non error {\nfail \"got ${@output}\"\n}\n}",
		"in a text":          "run act mint {\non error {\npart = \"a ${@output}\"\nprint part\n}\n}",
		"through a function": "run inner",
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s := newStage(t, "task a {\nt: secret = run f\nrun act ${t}\n}\n"+strings.Replace(mint, "COMMAND", command, 1)+"function inner {\nrun act mint {\non error {\nfail \"got ${@output}\"\n}\n}\n}\n")
			c := s.start("a")
			s.next().end(1, token+"\n")
			code := 1
			if name == "in a text" {
				code = 0
				s.next().end(0, "")
			}
			expectText(t, s.expect(c, code), "${@output}") // expect fails if the token is there
		})
	}
}
