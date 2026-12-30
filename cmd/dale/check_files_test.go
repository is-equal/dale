package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestTheCheckOfTheFileWarnsAboutAFileOfStdinThatNoProgramCanRead(t *testing.T) {
	const read = "run act {\n    stdin file \"model.txt\"\n  }\n"
	for name, one := range map[string]struct{ file, want string }{
		"in a step that runs for sure":   {"task a {\n  " + read + "}\n", "tasks.dale:3:16  warning: model.txt does not exist\n  Cause: a uses it"},
		"in an if":                       {"task a {\n  if @system is macos {\n  " + read + "}\n}\n", "tasks.dale:4:16  warning: model.txt does not exist"},
		"in a for":                       {"task a {\n  for f in folder \".\" glob \"*.none\" {\n  print f\n  " + read + "}\n}\n", "warning: model.txt does not exist"},
		"in an on error":                 {"task a {\n  run f {\n    on error {\n  " + read + "}\n  }\n}\nfunction f {\n  fail \"stops\"\n}\n", "tasks.dale:5:16  warning: model.txt does not exist"},
		"in two tasks":                   {"task a {\n  " + read + "  " + read + "}\ntask b {\n  " + read + "}\n", "Cause: a and b use it"},
		"a folder of an in in two tasks": {"task a {\n  run f\n}\ntask b {\n  run f\n}\nfunction f {\n  in \"gone\" run act\n}\n", "Cause: a and b use it"},
		"a folder":                       {strings.Replace("task a {\n  "+read+"}\n", "model.txt", "folder", 1), "warning: folder is a folder\n  Cause: file reads one file, and a uses it"},
		"with a similar name":            {strings.Replace("task a {\n  "+read+"}\n", "model.txt", "foldr", 1), "Cause: a uses it\n  did you mean: folder"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s := newStage(t, one.file)
			if err := os.Mkdir(filepath.Join(s.folder, "folder"), 0o700); err != nil {
				t.Fatal(err)
			}
			output, _ := s.perform(0, nil, "--check")
			expectText(t, output, one.want)
			expectText(t, output, "Machine   ok, 1 warning")
		})
	}
}

func TestTheCheckOfTheFileHasNoWarningForAFileThatCanStillCome(t *testing.T) {
	const read = "run act {\n    stdin file \"model.txt\"\n  }\n"
	for name, file := range map[string]string{
		"an earlier program can make it":  "task a {\n  run act\n  " + read + "}\n",
		"a task that this one needs":      "task a {\n  needs build\n  " + read + "}\ntask build {\n  run act\n}\n",
		"the task asks about it":          "task a {\n  if file \"model.txt\" exists {\n  " + read + "}\n}\n",
		"the task asks and then ends":     "task a {\n  if not file \"model.txt\" exists {\n    fail \"run dale build first\"\n  }\n  " + read + "}\n",
		"dale does not know the path yet": "task a {\n  param name: text\n  run act {\n    stdin file \"${name}.txt\"\n  }\n}\n",
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			output, _ := newStage(t, file).perform(0, nil, "--check")
			if !strings.HasSuffix(strings.TrimSpace(output), "Machine   ok") {
				t.Errorf("dale warns:\n%s", output)
			}
		})
	}
}

// The program of one task is no reason to be silent about the file of another one.
func TestTheCheckOfTheFileLooksAtTheFilesOfEachTaskOnItsOwn(t *testing.T) {
	output, _ := newStage(t, "task a {\n  run act\n}\ntask b {\n  run act {\n    stdin file \"model.txt\"\n  }\n}\n").perform(0, nil, "--check")
	expectText(t, output, "warning: model.txt does not exist\n  Cause: b uses it")
}

func TestTheWarningOfAFileOfStdinHidesASecretInItsPath(t *testing.T) {
	s := newStage(t, "env TOKEN: secret\n\ntask a {\n  run act {\n    stdin file \"keys/${TOKEN}.txt\"\n  }\n}\ntask b {\n  run act ${TOKEN}\n}\n", "TOKEN="+token)
	output, _ := s.perform(0, nil, "--check")
	expectText(t, output, ".txt does not exist\n  Cause: a uses it")
	if strings.Contains(output, token) {
		t.Errorf("the secret is in the output:\n%s", output)
	}
}
