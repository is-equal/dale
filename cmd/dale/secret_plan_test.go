package main

import (
	"strings"
	"testing"
)

func TestADryRunHidesEachValueThatTheRunHidesForTheNameOfASecret(t *testing.T) {
	for name, lines := range map[string]string{
		"on a line below":           "login: secret = run act mint\nrun act ${login}\nVALUE",
		"below an unknown if":       "got = run act got\nif got is \"\" {\nlogin: secret = run act mint\n} else {\nlogin: secret = run act other\n}\nrun act ${login}\nVALUE",
		"in the block of a command": "login: secret = run act mint\nrun act ${login} {\nVALUE\nrun act ${login}\n}",
		"in a for":                  "login: secret = run act mint\nrun act ${login}\nfor x in [\"a\", \"b\"] {\nVALUE\nrun act ${login} ${x}\n}",
		"in an on exit":             "login: secret = run act mint\nrun act ${login}\non exit {\nVALUE\nrun act ${login}\n}",
		"from another name":         "login: secret = run act mint\nrun act ${login}\nguest = \"guest-pw\"\nrun act ${guest}\nlogin = guest",
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s := newStage(t, "task a {\n"+strings.ReplaceAll(lines, "VALUE", "other = \"guest-pw\"\nlogin = other")+"\nrun act ${login}\nprint \"it is ${login}\"\n}\n")
			plan, _ := s.perform(0, nil, "a", "--dry-run")
			expectText(t, plan, "act ${login}")
			output, _ := s.perform(0, nil, "a")
			if strings.Contains(output, "guest") {
				t.Errorf("the run shows it, so this test asks too much of the plan:\n%s", output)
			}
			wrote := 0
			if name == "from another name" {
				wrote = 1 // the line of the common name
			}
			if strings.Count(plan, "guest") != wrote {
				t.Errorf("the value is in the plan:\n%s", plan)
			}
		})
	}
}

func TestTheNameOfASecretOfTheTaskIsACommonNameInAFunction(t *testing.T) {
	s := newStage(t, "task a {\nlogin: secret = run act mint\nrun act ${login}\nrun f\n}\nfunction f {\nlogin = \"guest\"\nrun act ${login}\n}\n")
	plan, _ := s.perform(0, nil, "a", "--dry-run")
	expectText(t, plan, "act guest\n")
}

func TestADryRunHidesTheValueForTheFailureOfASecretAsTheRunDoes(t *testing.T) {
	const handled = " {\non error {\nVALUE\nrun act inside ${NAME}\n}\n}"
	for name, one := range map[string]struct{ secret, lines string }{
		"with the type":        {"login", "login: secret = run act mint" + handled},
		"a name with a secret": {"key", "env TOKEN: secret\nkey = TOKEN\nkey = run act mint" + handled},
		"a variable":           {"MADE", "env MADE: secret\nenv MADE = run act mint" + handled},
		"only the new value":   {"login", "login: secret = run act mint {\non error {\nlogin = \"\"\n}\n}\nVALUE"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			value := one.secret + " = other"
			if one.secret == "MADE" {
				value = "env " + value
			}
			value = "other = \"guest-pw\"\n" + value
			lines := strings.NewReplacer("VALUE", value, "NAME", one.secret).Replace(one.lines)
			s := newStage(t, "task a {\n"+lines+"\nrun act ${"+one.secret+"}\nprint \"it is ${"+one.secret+"}\"\n}\n", "TOKEN="+token, "MADE="+token)
			plan, _ := s.perform(0, nil, "a", "--dry-run")
			expectText(t, plan, "act ${"+one.secret+"}")
			output, _ := s.perform(0, []string{"mint"}, "a")
			expectText(t, output, "it is ${"+one.secret+"}")
			for _, text := range []string{plan, output} {
				if strings.Contains(text, "guest") {
					t.Errorf("the value appears:\n%s", text)
				}
			}
		})
	}
}
