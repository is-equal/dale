package main

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestParallelTasksEachKeepTheirOwnFolder(t *testing.T) {
	one := func(name string) string {
		return "task " + name + " {\n  in \"" + name + "\" {\n    run act " + name + "-began\n    run says\n  }\n  run says\n}\n"
	}
	s := newStage(t, "task all {\n  needs parallel {\n    web\n    api\n  }\n  run says\n}\n"+one("web")+one("api")+
		"function says {\n  x = file \"name\" read\n  run act ${x}\n}\n")
	for _, folder := range []string{".", "web", "api"} {
		if err := os.MkdirAll(filepath.Join(s.folder, folder), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(s.folder, folder, "name"), []byte("in-"+folder), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	c := s.start("all")
	// Both are inside their in before one of them goes on.
	first, second := s.next(), s.next()
	first.end(0, "")
	second.end(0, "")
	var order []string
	for range 5 {
		r := s.next()
		order = append(order, r.words)
		r.end(0, "")
	}
	s.expect(c, 0)
	if order[4] != "in-." {
		t.Errorf("the last task is not in the project folder: %q", order)
	}
	slices.Sort(order)
	expectOrder(t, order, "in-.", "in-.", "in-.", "in-api", "in-web")
}

func TestTheFolderOfAnInnerInIsNamedFromTheProjectFolder(t *testing.T) {
	s := newStage(t, "task t {\n  in \"web\" {\n    in \"api\" {\n      print \"a\"\n    }\n  }\n}\n")
	if err := os.MkdirAll(filepath.Join(s.folder, "web", "apis"), 0o700); err != nil {
		t.Fatal(err)
	}
	output, _ := s.perform(2, nil, "t")
	expectText(t, output, "tasks.dale:3:8  error: the folder web/api does not exist\n  did you mean: apis\n")
}

func TestAMissingFolderSuggestsAFolderAndNeverAFile(t *testing.T) {
	s := newStage(t, "task t {\n  in \"web\" run act\n}\n")
	if err := os.WriteFile(filepath.Join(s.folder, "web.txt"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	for call, code := range map[string]int{"--check": 0, "t": 2} {
		output, _ := s.perform(code, nil, call)
		expectText(t, output, "the folder web does not exist\n")
		if strings.Contains(output, "did you mean") {
			t.Errorf("dale suggests a file for the folder of an in:\n%s", output)
		}
	}
	if err := os.Mkdir(filepath.Join(s.folder, "webs"), 0o700); err != nil {
		t.Fatal(err)
	}
	output, _ := s.perform(2, nil, "t")
	expectText(t, output, "did you mean: webs\n")
}

// As with a program, an on error of the call does not handle it.
func TestAMissingFolderStopsTheCallOfAFunctionOnOneLine(t *testing.T) {
	for _, called := range []string{"f", "act"} {
		s := newStage(t, "task t {\n  in \"web\" run "+called+" {\n    on error {\n      run act handled\n    }\n  }\n}\nfunction f {\n  run act\n}\n")
		output, order := s.perform(2, nil, "t")
		expectOrder(t, order)
		expectText(t, output, "error: the folder web does not exist")
	}
}

func TestThePlanShowsTheStepsOfAFunctionInsideTheFolderOfItsCall(t *testing.T) {
	for _, call := range []string{"in \"web\" run f to=a", "in \"web\" {\n    run f to=a\n  }"} {
		s := newStage(t, "task t {\n  "+call+"\n}\nfunction f {\n  param to: text\n  run act ${to}\n}\n")
		output, _ := s.perform(0, nil, "t", "--dry-run")
		expectText(t, output, "  1  t\n       in \"web\"\n         function f to=a\n           act a\n")
	}
}

// The value belongs to the caller, and the function has another one with the same name.
func TestAFailureInAFunctionNamesTheFolderOfItsCallAndNotTheValueOfTheCaller(t *testing.T) {
	s := newStage(t, "task t {\n  dir = \"web\"\n  in dir {\n    run f\n  }\n}\nfunction f {\n  dir = \"own\"\n  print dir\n  run act\n}\n")
	if err := os.Mkdir(filepath.Join(s.folder, "web"), 0o700); err != nil {
		t.Fatal(err)
	}
	c := s.start("t")
	s.next().end(3, "")
	output := s.expect(c, 3)
	expectText(t, output, "folder: web")
	if strings.Contains(output, "dir is own") {
		t.Errorf("the error names a value that is not the folder:\n%s", output)
	}
}
