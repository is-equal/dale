//go:build !windows

package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// addTree makes two folders that share some names with the project folder.
func (s *stage) addTree() {
	s.t.Helper()
	for name, text := range map[string]string{
		"root.txt": "root", "both.txt": "both of root",
		"web/in.txt": "in web", "web/both.txt": "both of web", "web/a b.txt": "space", "web/site/deep.txt": "deep",
		"api/in.txt": "in api", "web/api/in.txt": "in web/api", "web/a b/in.txt": "in a b",
	} {
		file := filepath.Join(s.folder, name)
		if err := os.MkdirAll(filepath.Dir(file), 0o700); err != nil {
			s.t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte(text+"\n"), 0o600); err != nil {
			s.t.Fatal(err)
		}
	}
	for _, name := range []string{"web/tool", "api/only"} {
		if err := os.WriteFile(filepath.Join(s.folder, name), []byte("#!/bin/sh\necho tool\n"), 0o700); err != nil {
			s.t.Fatal(err)
		}
	}
	if err := os.Symlink("web", filepath.Join(s.folder, "link")); err != nil {
		s.t.Fatal(err)
	}
}

const (
	shellTools = `yn() { if "$@"; then echo yes; else echo no; fi; }
root=$PWD
show() (cat both.txt)
show_api() (cd api; cat in.txt)
calls() (show; show_api)
`
	daleTools = `function show {
  x = file "both.txt" read
  print x
}
function shows-in {
  run /bin/cat in.txt
}
function show-api {
  in "api" run shows-in
}
function calls {
  run show
  run show-api
}
function names {
  param path: text
  run /bin/cat ${path}
}
function words {
  run /bin/cat ${@args...}
}
function breaks {
  run /usr/bin/false
}
function gives {
  x = file "both.txt" read
  return x
}
function needs-site {
  if not folder "site" exists {
    fail "no site"
  }
}
function cleans {
  on exit {
    run show
  }
  print "first"
}
function starts-tool {
  run ./tool
  run /bin/pwd
}
`
)

// Each pair does the same in dale and in a shell. ROOT is the project folder.
func TestAPathInsideAnInStartsWhereItDoesAfterACd(t *testing.T) {
	for name, one := range map[string]struct{ dale, shell string }{
		"a file":                     {`in "web" { has = file "in.txt" exists | print has }`, `(cd web; yn test -f in.txt)`},
		"a file of the root":         {`in "web" { has = file "root.txt" exists | print has }`, `(cd web; yn test -f root.txt)`},
		"the path from the root":     {`in "web" { has = file "web/in.txt" exists | print has }`, `(cd web; yn test -f web/in.txt)`},
		"a folder":                   {`in "web" { has = folder "site" exists | print has }`, `(cd web; yn test -d site)`},
		"with ..":                    {`in "web" { x = file "../root.txt" read | print x }`, `(cd web; cat ../root.txt)`},
		"with .. of a link":          {`in "link" { x = file "../root.txt" read | print x }`, `(cd -P link; cat ../root.txt)`},
		"with not":                   {`in "web" { if not file "in.txt" exists { | print "no" | } else { | print "yes" | } }`, `(cd web; if ! [ -f in.txt ]; then echo no; else echo yes; fi)`},
		"in an else if":              {`in "web" { if file "root.txt" exists { | print "1" | } else if file "in.txt" exists { | print "2" | } }`, `(cd web; if [ -f root.txt ]; then echo 1; elif [ -f in.txt ]; then echo 2; fi)`},
		"in a value if":              {`in "web" { x = "1" if file "in.txt" exists else "2" | print x }`, `(cd web; if [ -f in.txt ]; then echo 1; else echo 2; fi)`},
		"read":                       {`in "web" { x = file "both.txt" read | print x }`, `(cd web; cat both.txt)`},
		"stdin file":                 {`in "web" { run /bin/cat { | stdin file "both.txt" | } }`, `(cd web; cat < both.txt)`},
		"stdin file of a short in":   {`in "web" run /bin/cat { | stdin file "both.txt" | }`, `(cd web; cat < both.txt)`},
		"below a short in":           {`in "web" run /bin/cat in.txt { | x = file "both.txt" read | print x | }`, `(cd web; cat in.txt); cat both.txt`},
		"glob":                       {`in "web" { for f in folder "." glob "*.txt" { | print f | } }`, `(cd web; for f in *.txt; do echo "$f"; done)`},
		"glob of a folder":           {`in "web" { for f in folder "site" glob "*" { | run /bin/cat ${f} | } }`, `(cd web; for f in site/*; do cat "$f"; done)`},
		"glob with ..":               {`in "web" { for f in folder "../api" glob "*" { | run /bin/cat ${f} | } }`, `(cd web; for f in ../api/*; do cat "$f"; done)`},
		"the root of the disk":       {`in "web" { x = file "ROOT/both.txt" read | print x }`, `(cd web; cat "$root/both.txt")`},
		"@root":                      {`in "web" { x = file "${@root}/both.txt" read | print x }`, `(cd web; cat "$root/both.txt")`},
		"a value from outside":       {`p = "both.txt" | in "web" { x = file p read | print x }`, `p=both.txt; (cd web; cat "$p")`},
		"a value from inside":        {`p = "" | in "web" { p = "both.txt" } | x = file p read | print x`, `p=; cd web; p=both.txt; cd ..; cat "$p"`},
		"a list from outside":        {`l = folder "." glob "*.txt" | in "web" { for f in l { | has = file f exists | print has | } }`, `l=$(ls *.txt); (cd web; for f in $l; do yn test -f "$f"; done)`},
		"after the block":            {`in "web" { print "x" } | x = file "both.txt" read | print x`, `(cd web; echo x); cat both.txt`},
		"two blocks":                 {`in "web" { x = file "in.txt" read | print x } | in "api" { x = file "in.txt" read | print x }`, `(cd web; cat in.txt); (cd api; cat in.txt)`},
		"in a for":                   {`for d in ["web", "api"] { | in d { x = file "in.txt" read | print x } | }`, `for d in web api; do (cd $d; cat in.txt); done`},
		"a folder from a program":    {`d = run /bin/echo web | in d { x = file "in.txt" read | print x }`, `d=$(echo web); (cd $d; cat in.txt)`},
		"a folder from outside":      {`in "ROOT/web" { x = file "in.txt" read | print x }`, `(cd "$root/web"; cat in.txt)`},
		"an on exit in the block":    {`in "web" { on exit { | x = file "both.txt" read | print x | } | print "first" }`, `(cd web; echo first; cat both.txt)`},
		"an on exit above the block": {`on exit { | x = file "both.txt" read | print x | } | in "web" { print "first" }`, `(cd web; echo first); cat both.txt`},
		"an on error in the block":   {`in "web" { run /usr/bin/false { | on error { | x = file "both.txt" read | print x | } | } }`, `(cd web; false || cat both.txt)`},
		"a function":                 {`in "web" { run show }`, `(cd web; show)`},
		"a function outside":         {`in "web" { print "x" } | run show`, `(cd web; echo x); show`},
		"a function with its own in": {`in "web" { run show-api } | x = file "both.txt" read | print x`, `(cd web; show_api); cat both.txt`},
		"after a function":           {`in "web" { run show-api | x = file "in.txt" read | print x }`, `(cd web; show_api; cat in.txt)`},
		"a function in a function":   {`in "web" { run calls }`, `(cd web; calls)`},
		"the same function twice":    {`run show | in "web" { run show } | run show`, `show; (cd web; show); show`},
		"the value of a function":    {`in "web" { x = run gives | print x }`, `(cd web; x=$(cat both.txt); echo "$x")`},
		"a check of a function":      {`in "web" { check needs-site { | timeout 5s | } | print "ready" }`, `(cd web; until test -d site; do :; done; echo ready)`},
		"an on exit in a function":   {`in "web" { run cleans } | print "last"`, `(cd web; echo first; cat both.txt); echo last`},
		"the block of a function":    {`in "web" { run show { | x = file "in.txt" read | print x | } }`, `(cd web; show && cat in.txt)`},
		"an in in the block of run":  {`run /bin/echo { | in "web" { x = file "in.txt" read | print x } | }`, `echo; (cd web; cat in.txt)`},
		"a program in a function":    {`in "web" { run starts-tool }`, `(cd web; ./tool; pwd -P)`},
		"a folder with a space":      {`in "web" { in "a b" { x = file "in.txt" read | print x | run /bin/pwd } }`, `(cd web; (cd "a b"; cat in.txt; pwd -P))`},

		"a function on one line":           {`in "web" run show | run show`, `(cd web; show); show`},
		"with a value":                     {`n = "both" | in "web" run names path="${n}.txt"`, `n=both; (cd web; cat "$n.txt")`},
		"with the words after --":          {`in "web" run words -- in.txt both.txt`, `(cd web; cat in.txt both.txt)`},
		"its value on one line":            {`x = in "web" run gives | print x`, `x=$(cd web; cat both.txt); echo "$x"`},
		"its block on one line":            {`in "web" run show { | x = file "both.txt" read | print x | }`, `(cd web; show) && cat both.txt`},
		"its on error on one line":         {`in "web" run breaks { | on error { | x = file "both.txt" read | print x | } | }`, `(cd web; false) || cat both.txt`},
		"its timeout on one line":          {`in "web" run show { | timeout 10s | }`, `(cd web; show)`},
		"with its own in on one line":      {`in "web" run show-api`, `(cd web; show_api)`},
		"on one line in another in":        {`in "web" { in "api" run shows-in }`, `(cd web; (cd api; cat in.txt))`},
		"the value of a program, one line": {`x = in "web" run /bin/cat both.txt | print x`, `x=$(cd web; cat both.txt); echo "$x"`},
		"a program with a path":            {`in "web" { if program ./tool exists { | run ./tool | } }`, `(cd web; if [ -x ./tool ]; then ./tool; fi)`},
		"a nested in":                      {`in "web" { in "api" { x = file "in.txt" read | print x | run /bin/pwd } | x = file "in.txt" read | print x }`, `(cd web; (cd api; cat in.txt; pwd -P); cat in.txt)`},
		"a nested in on one line":          {`in "web" { in "api" run /bin/cat in.txt | run /bin/cat in.txt }`, `(cd web; (cd api; cat in.txt); cat in.txt)`},
		"a nested in with ..":              {`in "web" { in "../api" { run /bin/cat in.txt } }`, `(cd web; (cd ../api; cat in.txt))`},
		"a nested full path":               {`in "web" { in "ROOT/api" { run /bin/cat in.txt } }`, `(cd web; (cd "$root/api"; cat in.txt))`},
		"back to the root":                 {`in "web" { in "${@root}" { x = file "both.txt" read | print x } }`, `(cd web; (cd "$root"; cat both.txt))`},
		"an on exit of a nested in":        {`in "web" { in "api" { on exit { | run /bin/pwd | } | print "first" } }`, `(cd web; (cd api; echo first; pwd -P))`},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			steps := strings.NewReplacer(`" { | `, "\" {\n", " | ", "\n", `" { `, "\" {\n", "in d { ", "in d {\n", " }", "\n}").Replace(one.dale)
			s := newStage(t, "")
			s.addTree()
			s.rewrite(strings.ReplaceAll("task t {\n"+steps+"\n}\n"+daleTools, "ROOT", s.folder))
			shell := exec.CommandContext(t.Context(), "/bin/sh", "-c", shellTools+one.shell)
			shell.Dir = s.folder
			want, err := shell.Output()
			if err != nil {
				t.Fatal(err)
			}
			out, errs := s.outputs(0, "t")
			if out != string(want) {
				t.Errorf("dale gives\n%s\nand the shell\n%s\n%s", out, want, errs)
			}
		})
	}
}

// A program such as make trusts PWD, and rm -rf "$(PWD)/dist" would delete the dist of another folder.
func TestTheVariablePWDIsTheFolderWhereTheProgramStarts(t *testing.T) {
	s := newStage(t, `task a {
  at = run /usr/bin/env
  print "from root"
  print at
  in "web" {
    at = run /usr/bin/env
    print "from in"
  print at
    run f
  }
  at = in "link" run /usr/bin/env
  print "from link"
  print at
}
function f {
  at = in "site" run /usr/bin/env
  print "from nested"
  print at
}
`, "PWD=/somewhere/else")
	s.addTree()
	output, _ := s.perform(0, nil, "a")
	for name, folder := range map[string]string{"root": "/app", "in": "/app/web", "nested": "/app/web/site", "link": "/app/link"} {
		_, after, _ := strings.Cut(output, "from "+name+"\n")
		after, _, _ = strings.Cut(after, "from ")
		line := ""
		for one := range strings.Lines(after) {
			if strings.HasPrefix(one, "PWD=") {
				line = strings.TrimSpace(one)
			}
		}
		if !strings.HasSuffix(line, folder) {
			t.Errorf("%s: %q does not end in %s", name, line, folder)
		}
	}
}

func TestPWDIsTheCleanPathOfTheFolder(t *testing.T) {
	s := newStage(t, "task a {\nCALLS}\n")
	s.addTree()
	if err := os.Symlink("web/site", filepath.Join(s.folder, "deep")); err != nil {
		t.Fatal(err)
	}
	for in, want := range map[string]string{
		`in "web/"`: "/app/web", `in "."`: "/app", `in "./web"`: "/app/web", `in "web/../api"`: "/app/api", `in "web//site"`: "/app/web/site",
		`in "deep/.."`: "/app/web", // where the program really starts
	} {
		s.rewrite("task a {\n  at = " + in + " run /usr/bin/env\n  print at\n}\n")
		output, _ := s.perform(0, nil, "a")
		got := ""
		for line := range strings.Lines(output) {
			if strings.HasPrefix(line, "PWD=") {
				got = strings.TrimSpace(line)
			}
		}
		if !strings.HasSuffix(got, want) {
			t.Errorf("%s: %q does not end in %s", in, got, want)
		}
	}
}
