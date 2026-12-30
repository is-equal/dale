package main

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// addKinds makes the folder made with the file made/f, the file note and, not on Windows, the link linked to made.
func (s *stage) addKinds() {
	s.t.Helper()
	if err := os.Mkdir(filepath.Join(s.folder, "made"), 0o700); err != nil {
		s.t.Fatal(err)
	}
	for _, file := range []string{"note", "made/f"} {
		if err := os.WriteFile(filepath.Join(s.folder, file), nil, 0o600); err != nil {
			s.t.Fatal(err)
		}
	}
	if runtime.GOOS == "windows" { // a link needs a permission there
		return
	}
	if err := os.Symlink("made", filepath.Join(s.folder, "linked")); err != nil {
		s.t.Fatal(err)
	}
}

func (s *stage) rewrite(file string) {
	s.t.Helper()
	if err := os.WriteFile(filepath.Join(s.folder, "tasks.dale"), []byte(file), 0o600); err != nil {
		s.t.Fatal(err)
	}
}

const afterAsking = " {\nrun act\n}\n}\n"

func TestTheCheckWarnsAboutAPathThatExistsAsTheOtherKind(t *testing.T) {
	for name, one := range map[string]struct{ file, want string }{
		"a folder":           {"task a {\nif file \"made\" exists" + afterAsking, "tasks.dale:2:4  warning: made is a folder\n  Cause: file exists looks only for a file\n  did you mean: folder \"made\" exists\n"},
		"a file":             {"task a {\nif folder \"note\" exists" + afterAsking, "tasks.dale:2:4  warning: note is a file\n  Cause: folder exists looks only for a folder\n  did you mean: file \"note\" exists\n"},
		"with not":           {"task a {\nif not file \"made\" exists" + afterAsking, "tasks.dale:2:8  warning: made is a folder"},
		"with and":           {"task a {\nif file \"note\" exists and file \"made\" exists" + afterAsking, "warning: made is a folder"},
		"compared":           {"task a {\nif file \"made\" exists is no" + afterAsking, "warning: made is a folder"},
		"in an else if":      {"task a {\nif file \"none\" exists {\nrun act\n} else if file \"made\" exists" + afterAsking, "tasks.dale:4:11  warning: made is a folder"},
		"in an else":         {"task a {\nif file \"none\" exists {\nprint \"a\"\n} else {\nif file \"made\" exists" + afterAsking + "}\n", "warning: made is a folder"},
		"in a for":           {"task a {\nfor f in [\"made\", \"note\"] {\nif file f exists" + afterAsking + "}\n", "warning: made is a folder\n  Cause: file exists looks only for a file\n  did you mean: folder f exists"},
		"as a value":         {"task a {\nhas = file \"made\" exists\nif has" + afterAsking, "tasks.dale:2:7  warning: made is a folder"},
		"in a value if":      {"task a {\nx = \"1\" if file \"made\" exists else \"2\"\nrun act ${x}\n}\n", "warning: made is a folder"},
		"a known value":      {"task a {\ndir = \"ma\"\nif file \"${dir}de\" exists" + afterAsking, "warning: made is a folder\n  Cause: file exists looks only for a file\n  did you mean: folder \"${dir}de\" exists"},
		"in a function":      {"task a {\nrun f dir=made\n}\nfunction f {\nparam dir: text\nif file dir exists" + afterAsking, "warning: made is a folder"},
		"from two tasks":     {"task a {\nrun f\n}\ntask b {\nrun f\n}\nfunction f {\nif file \"made\" exists" + afterAsking, "warning: made is a folder"},
		"outside":            {"task a {\nif file \"FOLDER/made\" exists" + afterAsking, "made is a folder"},
		"a link to a folder": {"task a {\nif file \"linked\" exists" + afterAsking, "warning: linked is a folder"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			if name == "a link to a folder" && runtime.GOOS == "windows" {
				t.Skip("a link needs a permission on Windows")
			}
			s := newStage(t, "")
			s.addKinds()
			s.rewrite(strings.ReplaceAll(one.file, "FOLDER", filepath.ToSlash(s.folder)))
			output, _ := s.perform(0, nil, "--check")
			expectText(t, output, one.want)
			expectText(t, output, "Machine   ok, 1 warning\n")
		})
	}
}

func TestTheCheckHasNoWarningForAPathOfTheRightKind(t *testing.T) {
	otherSystem := "windows"
	if runtime.GOOS == "windows" {
		otherSystem = "linux"
	}
	for name, file := range map[string]string{
		"a file":                        "task a {\nif file \"note\" exists" + afterAsking,
		"a folder":                      "task a {\nif folder \"made\" exists" + afterAsking,
		"nothing is there":              "task a {\nif file \"none\" exists or folder \"none\" exists" + afterAsking,
		"below a file":                  "task a {\nif folder \"note/x\" exists" + afterAsking,
		"the task asks for both":        "task a {\nif file \"made\" exists or folder \"made\" exists" + afterAsking,
		"both, one after a program":     "task a {\nif file \"made\" exists {\nrun act\n}\nif folder \"made\" exists" + afterAsking,
		"both, one with a / at its end": "task a {\nif folder \"made/\" exists or file \"made\" exists" + afterAsking,
		"a part that is never asked":    "task a {\nif @system is " + otherSystem + " and file \"made\" exists" + afterAsking,
		"a branch that is never asked":  "task a {\nif @system is not " + otherSystem + " {\nprint \"a\"\n} else if file \"made\" exists" + afterAsking,
		"a program can change it":       "task a {\nrun act\nif file \"made\" exists" + afterAsking,
		"a needed task can change it":   "task a {\nneeds b\nif file \"made\" exists" + afterAsking + "task b {\nrun act\n}\n",
		"after a program that failed":   "task a {\nrun act {\non error {\nif folder \"note\" exists {\nfail \"a\"\n}\n}\n}\n}\n",
		"a value of the call":           "task a {\nparam dir: text\nif file dir exists" + afterAsking,
		"another system":                "task a {\nif @system is " + otherSystem + " {\nif file \"made\" exists" + afterAsking + "}\n",
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s := newStage(t, file)
			s.addKinds()
			if output, _ := s.perform(0, nil, "--check"); strings.Contains(output, "warning") {
				t.Errorf("dale warns:\n%s", output)
			}
		})
	}
}

func TestTheWarningOfTheOtherKindHidesASecretInItsPath(t *testing.T) {
	s := newStage(t, "env TOKEN: secret\n\ntask a {\nif file \"${TOKEN}\" exists {\nrun act ${TOKEN}\n}\n}\ntask b {\nrun act ${TOKEN}\n}\n", "TOKEN="+token)
	if err := os.Mkdir(filepath.Join(s.folder, token), 0o700); err != nil {
		t.Fatal(err)
	}
	output, _ := s.perform(0, nil, "--check")
	expectText(t, output, "is a folder\n  Cause: file exists looks only for a file\n  did you mean: folder \"${TOKEN}\" exists")
	if strings.Contains(output, token) {
		t.Errorf("the secret is in the output:\n%s", output)
	}
}
