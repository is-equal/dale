package main

import (
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"testing"

	"github.com/is-equal/dale/internal/language/syntax"
)

// proof shows that one kind of step is in --dry-run and runs.
type proof struct {
	file  string   // the steps of a task, and maybe a function after it
	shown string   // the line of --dry-run, or empty if the step changes nothing
	ran   []string // the words of each act that began
	said  string   // what the output has, if no act shows that the step ran
	code  int
	// later is the form of a kind that a later version brings. It needs no other field until then.
	later syntax.Form
	// never says why the kind is not a step of a task.
	never string
}

// proofs has each type of step of tree.go and each action of form.go that changes something. stdout file
// changes something too, although it is a part of a run.
var proofs = map[string]proof{
	"Run": {
		file: "  run act one\n}\n", shown: "\n       act one\n", ran: []string{"one"},
	},
	"Assign": {
		file: "  x = run act one\n  run act two ${x}\n}\n", shown: "\n       x = run act one\n", ran: []string{"one", "two"},
	},
	"EnvSet": {
		file: "  env MODE = \"fast\"\n  run act ${MODE}\n}\n", shown: "\n       env MODE = \"fast\"\n", ran: []string{"fast"},
	},
	"In": {
		file: "  in \".\" {\n    run act one\n  }\n}\n", shown: "\n       in \".\"\n         act one\n", ran: []string{"one"},
	},
	"Check": {
		file: "  check act one {\n    timeout 10s\n  }\n}\n", shown: "\n       check act one   up to 10s\n", ran: []string{"one"},
	},
	"If": {
		file:  "  if not file \"none\" exists {\n    run act one\n  }\n}\n",
		shown: "\n       if not file \"none\" exists\n         act one\n", ran: []string{"one"},
	},
	"For": {
		file:  "  for x in [\"a\", \"b\"] {\n    run act ${x}\n  }\n}\n",
		shown: "\n       for x in [\"a\", \"b\"]\n         act ${x}\n", ran: []string{"a", "b"},
	},
	"OnExit": {
		file:  "  on exit {\n    run act last\n  }\n  run act one\n}\n",
		shown: "\n       on exit\n         act last\n", ran: []string{"one", "last"},
	},
	"Print": {
		file: "  print \"hello\"\n}\n", said: "hello\n",
	},
	"Needs": {
		file: "  x = run act one\n  needs b\n  run act ${x}\n}\ntask b {\n  run act two\n}\n", shown: "\n       needs b\n", ran: []string{"one", "two", ""},
	},
	"Confirm": {
		file: "  confirm \"Ships it\"\n  run act one\n}\n", shown: "1  a   asks \"Ships it\"\n", ran: []string{"one"},
		said: "confirmed by --confirm: a, \"Ships it\"\n",
	},
	"Fail": {
		file: "  fail \"stops here\"\n}\n", shown: "\n       fail \"stops here\"\n", said: "stops here", code: 1,
	},
	"Return": {
		file:  "  run early\n}\n\nfunction early {\n  if not file \"none\" exists {\n    run act one\n    return\n  }\n  run act two\n}\n",
		shown: "\n           return\n", ran: []string{"one"},
	},
	string(syntax.ListAdd): {
		file:  "  x = run act one\n  names = [\"a\"]\n  list names add \"b${x}\"\n  run act ${names...}\n}\n",
		shown: "\n       list names add \"b${x}\"\n", ran: []string{"one", "a b"},
	},

	"EnvDecl": {never: "it changes nothing, and the plan names a variable that is missing"},

	"EnvPath":                     {later: syntax.FormEnvPathPrepend},
	"Spawn":                       {later: syntax.FormSpawn},
	"Wait":                        {later: syntax.FormWait},
	"Skip":                        {later: syntax.FormSkip},
	"TemporaryFolder":             {later: syntax.FormTemporaryFolder},
	string(syntax.FormStdoutFile): {later: syntax.FormStdoutFile},
}

func TestEachStepThatAPersonApprovesInADryRunIsAStepThatRuns(t *testing.T) {
	for _, kind := range slices.Concat(stepTypes(t), changesNow(t)) {
		if _, ok := proofs[kind]; !ok {
			t.Errorf("the step %s has no proof that --dry-run shows it and that it runs", kind)
		}
	}
	for _, kind := range slices.Sorted(maps.Keys(proofs)) {
		one := proofs[kind]
		if one.never != "" || one.later != "" && !syntax.Arrived(one.later) {
			continue
		}
		t.Run(kind, func(t *testing.T) { one.expect(t) })
	}
}

func (one proof) expect(t *testing.T) {
	if one.file == "" {
		t.Fatal("this version has the step, so it needs a file that proves it")
	}
	s := newStage(t, "task a {\n"+one.file)
	s.joined = true
	plan, order := s.perform(0, nil, "a", "--dry-run")
	expectOrder(t, order)
	expectText(t, plan, one.shown)

	output, order := s.perform(one.code, nil, "a", "--confirm")
	expectOrder(t, order, one.ran...)
	expectText(t, output, one.said)
}

const syntaxFolder = "../../internal/language/syntax"

// stepTypes reads the source, so that a new step is in the test by itself. An Action is one step for each form
// that changes something.
func stepTypes(t *testing.T) []string {
	t.Helper()
	kinds := found(t, "tree.go", `(?m)^func \(\*(\w+)\) step\(\)`)
	return slices.DeleteFunc(kinds, func(kind string) bool { return kind == "Action" })
}

func changesNow(t *testing.T) []string {
	t.Helper()
	forms := found(t, "form.go", `(?m)^\t\w+ +Form = "([^"]+)"`)
	return slices.DeleteFunc(forms, func(text string) bool {
		return !syntax.Changes(syntax.Form(text)) || !syntax.Arrived(syntax.Form(text))
	})
}

func found(t *testing.T, file, pattern string) []string {
	t.Helper()
	source, err := os.ReadFile(filepath.Join(syntaxFolder, file))
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, match := range regexp.MustCompile(pattern).FindAllStringSubmatch(string(source), -1) {
		names = append(names, match[1])
	}
	if len(names) < 10 {
		t.Fatalf("%s has only %d matches of %s", file, len(names), pattern)
	}
	return names
}
