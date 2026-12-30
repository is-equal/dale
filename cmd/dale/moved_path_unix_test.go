//go:build !windows

package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const movedCause = "\n  Cause: inside an in, a path starts from that folder. Before 0.1.2, it started from the project folder\n"

const (
	asksWebIn = "has = file \"web/in.txt\" exists\nprint has\n"
	callsF    = "in \"web\" {\nrun f\n}\n}\nfunction f {\n"
)

// Each suggestion must be right: the file with it has no warning.
func TestAPathThatStartedInTheProjectFolderGivesAWarningWithTheOneThatWorks(t *testing.T) {
	for name, one := range map[string]struct{ steps, wrong, at, right string }{
		"a file":                             {"in \"web\" {\n" + asksWebIn + "}", `"web/in.txt"`, "3:7  warning: web/in.txt does not exist in the folder web", `"in.txt"`},
		"a folder":                           {"in \"web\" {\nhas = folder \"web/site\" exists\nprint has\n}", `"web/site"`, "3:7  warning: web/site does not exist", `"site"`},
		"a file of the root":                 {"in \"web\" {\nif not file \"root.txt\" exists {\nprint \"no\"\n}\n}", `"root.txt"`, "3:8  warning: root.txt does not exist in the folder web", `"../root.txt"`},
		"read":                               {"in \"web\" {\nx = file \"root.txt\" read\nprint x\n}", `"root.txt"`, "3:5  warning: root.txt does not exist", `"../root.txt"`},
		"glob in a for":                      {"in \"web\" {\nfor f in folder \"web/site\" glob \"*\" {\nprint f\n}\n}", `"web/site"`, "3:10  warning: web/site does not exist", `"site"`},
		"glob as a value":                    {"in \"web\" {\nl = folder \"web/site\" glob \"*\"\nprint l\n}", `"web/site"`, "3:5  warning: web/site does not exist", `"site"`},
		"in a value if":                      {"in \"web\" {\nx = \"1\" if file \"web/in.txt\" exists else \"2\"\nprint x\n}", `"web/in.txt"`, "warning: web/in.txt does not exist", `"in.txt"`},
		"in an else":                         {"in \"web\" {\nif file \"none\" exists {\nprint \"a\"\n} else {\nif file \"web/in.txt\" exists {\nprint \"b\"\n}\n}\n}", `"web/in.txt"`, "6:4  warning: web/in.txt does not exist", `"in.txt"`},
		"a known folder":                     {"dir = \"web\"\nin dir {\n" + asksWebIn + "}", `"web/in.txt"`, "4:7  warning: web/in.txt does not exist", `"${@root}/web/in.txt"`},
		"a value in the path":                {"n = \"in\"\nin \"web\" {\nhas = file \"web/${n}.txt\" exists\nprint has\n}", `"web/${n}.txt"`, "4:7  warning: web/in.txt does not exist", `"${@root}/web/${n}.txt"`},
		"a value as the path":                {"p = \"web/in.txt\"\nin \"web\" {\nhas = file p exists\nprint has\n}", `p exists`, "4:7  warning: web/in.txt does not exist", `"${@root}/${p}"`},
		"a folder from outside":              {"in \"ROOT/web\" {\n" + asksWebIn + "}", `"web/in.txt"`, "3:7  warning: web/in.txt does not exist", `"in.txt"`},
		"a nested in":                        {"in \"web\" {\nin \"site\" {\nhas = file \"root.txt\" exists\nprint has\n}\n}", `"root.txt"`, "4:7  warning: root.txt does not exist in the folder web/site", `"../../root.txt"`},
		"the folder of an inner":             {"in \"web\" {\nin \"web/site\" {\nprint \"a\"\n}\n}", `"web/site"`, "3:4  warning: web/site does not exist in the folder web", `"site"`},
		"the folder of a run":                {"in \"web\" {\nin \"web/site\" run /bin/echo\n}", `"web/site"`, "3:4  warning: web/site does not exist in the folder web", `"site"`},
		"in a function":                      {"run f\n}\nfunction f {\nin \"web\" {\n" + asksWebIn + "}", `"web/in.txt"`, "6:7  warning: web/in.txt does not exist", `"in.txt"`},
		"a function in the in":               {callsF + strings.TrimSuffix(asksWebIn, "\n"), `"web/in.txt"`, "7:7  warning: web/in.txt does not exist in the folder web", `"${@root}/web/in.txt"`},
		"a program that the task asks about": {callsF + "if program ./api/only exists {\nrun ./api/only\n}", "exists", "7:4  warning: ./api/only does not exist in the folder web", `${@root}/api/only`},
		"its own in":                         {callsF + "in \"web/site\" {\nprint \"a\"\n}", `"web/site"`, "7:4  warning: web/site does not exist in the folder web", `"${@root}/web/site"`},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s := newStage(t, "")
			s.addTree()
			root, err := filepath.EvalSymlinks(s.folder) // on macOS, the temporary folder is behind a link
			if err != nil {
				t.Fatal(err)
			}
			file := strings.ReplaceAll("task t {\n"+one.steps+"\n}\n", "ROOT", root)
			s.rewrite(file)
			output, _ := s.perform(0, nil, "--check")
			expectText(t, output, one.at)
			expectText(t, output, movedCause+"  did you mean: "+one.right)
			expectText(t, output, "Machine   ok, 1 warning\n")
			want := 1
			if strings.Contains(one.steps, " exists") { // no is a right answer, so only the check of the file doubts it
				want = 0
				if output, _ = s.perform(0, nil, "t"); strings.Contains(output, "warning") {
					t.Errorf("the call has a warning about exists:\n%s", output)
				}
			}
			if output, _ = s.perform(0, nil, "t", "--dry-run"); strings.Count(output, "warning: ") != want {
				t.Errorf("want %d warnings in the plan:\n%s", want, output)
			}
			right := one.right
			if one.wrong == "p exists" {
				right += " exists"
			}
			fixed := strings.Replace(file, one.wrong, right, 1)
			if one.wrong == "exists" { // the question and the step both have the path
				fixed = strings.ReplaceAll(file, "./api/only", right)
			}
			s.rewrite(fixed)
			if output, _ = s.perform(0, nil, "--check"); strings.Contains(output, "warning") {
				t.Errorf("the suggestion gives a warning:\n%s", output)
			}
			if output, _ = s.perform(0, nil, "t"); strings.Contains(output, "warning") {
				t.Errorf("the call with the suggestion gives a warning:\n%s", output)
			}
		})
	}
}

// Such a program is already an error or a warning, so it gets only the path.
func TestAProgramThatStartedInTheProjectFolderSaysThePathThatWorks(t *testing.T) {
	for name, one := range map[string]struct{ steps, wrong, says, right string }{
		"a function in the in": {callsF + "run ./web/tool", "./web/tool", "error: ./web/tool does not exist\n    Cause: it starts from the folder web\n           t uses it\n    did you mean: ", "${@root}/web/tool"},
		"a nested in":          {"in \"web\" {\nin \"api\" run ./only\n}", "./only", "error: ./only does not exist\n    Cause: it starts from the folder web/api\n           t uses it\n    did you mean: ", "../../api/only"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s := newStage(t, "task t {\n"+one.steps+"\n}\n")
			s.addTree()
			output, _ := s.perform(2, nil, "--check")
			expectText(t, output, one.says+one.right+"\n")
			output, _ = s.perform(2, nil, "t")
			expectText(t, output, "did you mean: "+one.right+"\n")
			s.rewrite(strings.Replace("task t {\n"+one.steps+"\n}\n", one.wrong, one.right, 1))
			output, _ = s.perform(0, nil, "t")
			expectText(t, output, "tool\n")
		})
	}
}

// The missing folder of an in is one slip, so one message has the path, also if a program or a stdin file needs the folder.
func TestTheFolderOfAnInThatMovedIsSaidOnce(t *testing.T) {
	for name, one := range map[string]struct {
		step string
		code int
	}{
		"a program with a path": {"run ./only", 2},
		"a stdin file":          {"run act {\nstdin file \"in.txt\"\n}", 0},
		"a program by its name": {"run act", 0},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s := newStage(t, "task t {\nin \"api\" {\nin \"web/site\" {\n"+one.step+"\n}\n}\n}\n")
			s.addTree()
			output, _ := s.perform(one.code, nil, "--check")
			if strings.Count(output, `did you mean: "../web/site"`) != 1 || strings.Count(output, "web/site does not exist") != 1 {
				t.Errorf("want the folder once:\n%s", output)
			}
			output, order := s.perform(2, nil, "t")
			expectOrder(t, order)
			expectText(t, output, `did you mean: "../web/site"`)
		})
	}
}

func TestAMovedProgramThatOnlyItsLineNeedsHasThePathInItsError(t *testing.T) {
	s := newStage(t, "task t {\n"+callsF+"run act\nrun ./api/only\n}\n")
	s.addTree()
	output, order := s.perform(127, nil, "t")
	expectOrder(t, order, "")
	expectText(t, output, "./api/only does not exist")
	expectText(t, output, "did you mean: ${@root}/api/only\n")
}

func TestTheTimeoutOfACommandNamesTheFolderOfItsIn(t *testing.T) {
	s := newStage(t, "task t {\ndir = \"site\"\nin \"web\" {\nin dir run act {\ntimeout 100ms\n}\n}\n}\n")
	s.addTree()
	output := s.expect(s.start("t"), 1)
	expectText(t, output, "folder: web/site")
}

func TestAPathOfAnInHasNoWarningWithoutADoubt(t *testing.T) {
	for name, steps := range map[string]string{
		"it is in both":             "in \"web\" {\nhas = file \"both.txt\" exists\nprint has\n}",
		"it is in none":             "in \"web\" {\nhas = file \"none\" exists\nprint has\n}",
		"the full path":             "in \"web\" {\nhas = file \"${@root}/root.txt\" exists\nprint has\n}",
		"outside an in":             "in \"web\" {\nprint \"a\"\n}\nhas = file \"root.txt\" exists\nprint has",
		"a program can create it":   "in \"web\" {\nrun act\nhas = file \"root.txt\" exists\nprint has\n}",
		"a folder of the run":       "d = run act\nin d {\nhas = file \"root.txt\" exists\nprint has\n}",
		"below such a folder":       "d = run act\nin d {\nin \"web\" {\nhas = file \"root.txt\" exists\nprint has\n}\n}",
		"a param of the call":       "param p: text = \"root.txt\"\nin \"web\" {\nhas = file p exists\nprint has\n}",
		"the other kind":            "in \"api\" {\nhas = file \"web\" exists\nprint has\n}",
		"a side that never runs":    "if @system is windows {\nin \"web\" {\nhas = file \"root.txt\" exists\nprint has\n}\n}",
		"a function without a path": callsF + "run act",
		"an inner in that is there": "in \"web\" {\nin \"api\" run act\n}",
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s := newStage(t, "task t {\n"+steps+"\n}\n")
			s.addTree()
			if output, _ := s.perform(0, nil, "--check"); strings.Contains(output, "warning") {
				t.Errorf("dale warns:\n%s", output)
			}
		})
	}
	s := newStage(t, "task t {\nin \"later\" {\nhas = file \"root.txt\" exists\nprint has\n}\n}\n")
	s.addTree()
	output, _ := s.perform(0, nil, "--check")
	expectText(t, output, "Machine   ok, 1 warning\n")
	expectText(t, output, "warning: the folder later does not exist\n")
}

func TestAMissingFileOfStdinInsideAnInSaysWhereItIs(t *testing.T) {
	s := newStage(t, "task t {\nin \"web\" {\nrun act {\nstdin file \"web/in.txt\"\n}\n}\n}\n")
	s.addTree()
	const says = "web/in.txt does not exist\n  Cause: it starts from the folder web"
	output, _ := s.perform(0, nil, "--check")
	expectText(t, output, "tasks.dale:4:12  warning: "+says+", and t uses it\n  did you mean: \"in.txt\"\n")
	expectText(t, output, "Machine   ok, 1 warning\n")
	output, order := s.perform(2, nil, "t")
	expectOrder(t, order)
	expectText(t, output, "tasks.dale:4:12  error: "+says+"\n  did you mean: \"in.txt\"\n")
}

func TestTheWarningOfAMovedPathHidesASecret(t *testing.T) {
	s := newStage(t, "env TOKEN: secret\n\ntask t {\nin \"${TOKEN}\" {\nx = file \"${TOKEN}/f\" read\nprint x\n}\n}\ntask u {\nrun act ${TOKEN}\n}\n", "TOKEN="+token)
	if err := os.Mkdir(filepath.Join(s.folder, token), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(s.folder, token, "f"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	for args, code := range map[string]int{"--check": 0, "t": 2, "t --dry-run": 0} {
		output, _ := s.perform(code, nil, strings.Fields(args)...) // it fails if the token is there
		expectText(t, output, "did you mean: \"${@root}/${TOKEN}/f\"")
	}
}

// A path starts from the folder of its in, so the same path in two folders is two programs.
func TestTheSamePathFromTwoFoldersIsCheckedInEachFolder(t *testing.T) {
	s := newStage(t, "task a {\nin \"web\" run ./tool\n}\ntask b {\nrun ./tool\n}\n")
	s.addTree()
	output, _ := s.perform(2, nil, "--check")
	expectText(t, output, "error: ./tool does not exist\n    Cause: b uses it\n\n  ok: ./tool from the folder web\n")
}
