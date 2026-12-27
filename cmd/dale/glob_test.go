package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestAnEmptyPatternOfGlobIsAnError(t *testing.T) {
	for name, one := range map[string]struct{ pattern, want string }{
		"written":      {`""`, "error: the pattern is empty\n\n"},
		"from a param": {`"${given}"`, "error: the pattern is empty\n  Cause: a value in the pattern is empty\n"},
	} {
		t.Run(name, func(t *testing.T) {
			s := newStage(t, "task a {\n  param given: text\n  print given\n  for f in folder \".\" glob "+one.pattern+" {\n    print f\n  }\n  run act after\n}\n")
			output, order := s.perform(2, nil, "a", "--given=")
			expectOrder(t, order)
			expectText(t, output, one.want)
		})
	}
}

func TestAPatternThatStartsWithASlashGoesOnWithAWarning(t *testing.T) {
	s := newStage(t, "task a {\n  for f in folder \".\" glob \"/dist/*\" {\n    run act ${f}\n  }\n}\n")
	if err := os.Mkdir(filepath.Join(s.folder, "dist"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(s.folder, "dist", "one"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	_, order := s.perform(0, nil, "a")
	expectOrder(t, order, "dist/one")
	output, _ := s.perform(0, nil, "--check")
	expectText(t, output, `tasks.dale:2:28  warning: the pattern starts at the folder, also with a / in front
  Cause: a path from the root of the disk goes after folder, as in folder "/tmp" glob "*"
  did you mean: "dist/*"
`)
}

func TestAPathOfExistsThatLooksLikeAPatternGoesOnWithAWarning(t *testing.T) {
	s := newStage(t, "task a {\n  if not file \"dist/*.js\" exists {\n    run act build\n  }\n}\n")
	_, order := s.perform(0, nil, "a")
	expectOrder(t, order, "build")
	output, _ := s.perform(0, nil, "--check")
	expectText(t, output, `warning: * is only a letter of the name here
  Cause: file exists looks for one path, and only glob finds several
  did you mean: files = folder "dist" glob "*.js"
`)
}
