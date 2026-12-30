//go:build unix

package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/sys/unix"
)

// closed makes a folder with the file f and the folder sub, and then takes the permission away.
func (s *stage) closed(name string, mode os.FileMode) {
	s.t.Helper()
	if os.Geteuid() == 0 {
		s.t.Skip("root can enter every folder")
	}
	folder := filepath.Join(s.folder, name)
	if err := os.MkdirAll(filepath.Join(folder, "sub"), 0o700); err != nil {
		s.t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(folder, "f"), nil, 0o600); err != nil {
		s.t.Fatal(err)
	}
	if err := os.Chmod(folder, mode); err != nil {
		s.t.Fatal(err)
	}
	s.t.Cleanup(func() { _ = os.Chmod(folder, 0o700) })
}

func TestAClosedFolderOfAnInStopsTheTaskAlsoWithAnOnError(t *testing.T) {
	s := newStage(t, "task t {\n  in \"closed/sub\" run act {\n    on error {\n      print \"went on\"\n    }\n  }\n}\n")
	s.closed("closed", 0)
	output, _ := s.perform(2, nil, "t")
	expectText(t, output, "closed/sub cannot be read")
	expectText(t, output, "permission denied")
	if strings.Contains(output, "went on") {
		t.Errorf("the task went on:\n%s", output)
	}
}

func TestAMissingProgramDoesNotHideTheEmptyPathOfItsFolder(t *testing.T) {
	output, _ := newStage(t, "task t {\n  param p: text = \"\"\n  in p {\n    run ./missing\n  }\n}\n").perform(2, nil, "t")
	expectText(t, output, "the path is empty")
}

func TestAFolderThatAStepDeletedIsNotTheFaultOfTheNextProgram(t *testing.T) {
	s := newStage(t, "task t {\n  in \"web\" {\n    run /bin/rmdir ../web\n    run /bin/pwd\n  }\n}\n")
	if err := os.Mkdir(filepath.Join(s.folder, "web"), 0o700); err != nil {
		t.Fatal(err)
	}
	output, _ := s.perform(2, nil, "t")
	expectText(t, output, "tasks.dale:4:5  error: the folder web does not exist\n")
}

func TestACallFromAFolderThatIsGoneSaysSo(t *testing.T) {
	s := newStage(t, "task t {\n}\n")
	s.from("p")
	program, words := s.throughShell("/bin/rmdir ../p;", "t")
	c := exec.Command(program, words...)
	c.Dir, c.Env = s.folder, s.env
	output, _ := c.CombinedOutput()
	expectText(t, string(output), "error: this folder does not exist any more\n")
}

func TestACallBelowAClosedFolderNamesTheFolderInADaleError(t *testing.T) {
	s := newStage(t, "task t {\n}\n")
	root, err := filepath.EvalSymlinks(s.folder) // on macOS, the temporary folder is behind a link
	if err != nil {
		t.Fatal(err)
	}
	if os.Geteuid() == 0 {
		t.Skip("root can enter every folder")
	}
	closed := filepath.Join(root, "p")
	s.from("p/q/r")
	t.Cleanup(func() { _ = os.Chmod(closed, 0o700) })
	// The shell is already in the folder, because nobody can go into it after the chmod.
	program, words := s.throughShell("/bin/chmod 000 ../..;", "t")
	c := exec.Command(program, words...)
	c.Dir, c.Env = s.folder, s.env
	bytes, _ := c.CombinedOutput()
	output := string(bytes)
	expectText(t, output, "error: "+filepath.ToSlash(closed)+" cannot be entered\n")
	expectText(t, output, "Cause: dale needs it to find the real path of the folder where it runs")
	if strings.Contains(output, "lstat") {
		t.Errorf("the error of Go is in the output:\n%s", output)
	}
}

func TestTheErrorOfAProjectFolderThatIsGoneNamesIt(t *testing.T) {
	s := newStage(t, "task above {\n}\n")
	s.from("p")
	s.rewrite("task t {\n  run /bin/rm tasks.dale\n  run /bin/rmdir ../p\n  run /bin/pwd\n}\n")
	output, _ := s.perform(2, nil, "t")
	expectText(t, output, "tasks.dale:4:3  error: the folder of the project does not exist\n")
}

func TestTheSuggestedPathOfAFileWithAStrangeNameWorks(t *testing.T) {
	s := newStage(t, "task t {\n  in \"web\" {\n    x = file \"q\\\"\\$x.txt\" read\n    print x\n  }\n}\n")
	if err := os.Mkdir(filepath.Join(s.folder, "web"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(s.folder, "q\"$x.txt"), []byte("found"), 0o600); err != nil {
		t.Fatal(err)
	}
	output, _ := s.perform(2, nil, "t")
	expectText(t, output, `did you mean: "../q\"\$x.txt"`)
}

// The plan knows a written path, and only the run knows one that a program gives.
func TestTheFileOfStdinIsJudgedByItsKindInThePlanAndInTheRun(t *testing.T) {
	for name, one := range map[string]struct {
		code int
		want string
	}{
		"folder":    {2, "folder is a folder"},
		"closed/f":  {2, "permission denied"},
		"named":     {2, "named cannot be read"},
		"nammed":    {2, "nammed does not exist\n  did you mean: named"},
		"/dev/null": {0, ""},
	} {
		for where, file := range map[string]string{
			"plan": "task t {\n  print \"began\"\n  run act read {\n    stdin file \"" + name + "\"\n  }\n}\n",
			"run":  "task t {\n  p = run act path\n  run act read {\n    stdin file p\n  }\n}\n",
		} {
			t.Run(where+" "+name, func(t *testing.T) {
				s := newStage(t, file)
				s.closed("closed", 0)
				if err := os.Mkdir(filepath.Join(s.folder, "folder"), 0o700); err != nil {
					t.Fatal(err)
				}
				if err := unix.Mkfifo(filepath.Join(s.folder, "named"), 0o600); err != nil {
					t.Fatal(err)
				}
				c := s.start("t")
				if where == "run" {
					s.next().end(0, name)
				}
				if one.code == 0 {
					s.next().end(0, "")
				}
				output := s.expect(c, one.code)
				expectText(t, output, one.want)
				if one.code != 0 && strings.Contains(output, "began") {
					t.Errorf("the plan took the file:\n%s", output)
				}
			})
		}
	}
}

func TestAGlobSaysWhichFolderIsClosed(t *testing.T) {
	for _, one := range []struct {
		mode                  os.FileMode
		folder, pattern, want string
	}{
		{0, "a", "**/f", "a/closed cannot be read"},
		{0o444, "a", "closed/*", "a/closed cannot be read"},
		{0, "a/closed/sub", "*", "a/closed/sub cannot be read"},
	} {
		s := newStage(t, "task t {\n  for f in folder \""+one.folder+"\" glob \""+one.pattern+"\" {\n    print f\n  }\n}\n")
		s.closed("a/closed", one.mode)
		output, _ := s.perform(2, nil, "t")
		expectText(t, output, one.want)
		expectText(t, output, "permission denied")
	}
}

func TestTheClosedFolderOfAGlobIsNotTheSecretOfItsPattern(t *testing.T) {
	s := newStage(t, "task t {\n  env NAME: secret\n  for f in folder \".\" glob \"${NAME}/*\" {\n    print f\n  }\n}\n", "NAME=xyz")
	s.closed("xyz", 0)
	output, _ := s.perform(2, nil, "t")
	expectText(t, output, "${NAME}/* cannot be read")
	if strings.Contains(output, "xyz") {
		t.Errorf("the secret is in the output:\n%s", output)
	}
}

// The screen finds only the whole secret, so a text that dale makes shorter must not have a part of one. The value here has
// the text of the secret and not its mark.
func TestAShortFormOfAPathShowsNoPartOfASecret(t *testing.T) {
	for name, one := range map[string]struct {
		secret, step, want string
		code               int
	}{
		"the name of a program that fails": {"s3cr/t0k-en99", "run ./bin/${given}", "error: ./bin/*** failed with exit code 3\n", 3},
		"a program that gets a null byte":  {"s3cr/t0k-en99", "x = file \"null.txt\" read\n  run ./bin/${given} ${x}", "./bin/***", 2},
		"a search that finds nothing":      {"s3cr//t0k-en99", "for f in folder \".\" glob \"${given}/*\" {\n    print f\n  }", " ./***/*: no files\n", 0},
		"a search in the folder above":     {"s3cr/../t0k-en99", "for f in folder \".\" glob \"${given}/*\" {\n    print f\n  }", " ./***/*: no files\n", 0},
	} {
		t.Run(name, func(t *testing.T) {
			s := newStage(t, "task a {\n  param given: text\n  env TOKEN: secret\n  if TOKEN is \"x\" {\n    print \"x\"\n  }\n  "+one.step+"\n}\n", "TOKEN="+one.secret)
			program := filepath.Join(s.folder, "bin", "s3cr", "t0k-en99")
			if err := os.MkdirAll(filepath.Dir(program), 0o700); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(program, []byte("#!/bin/sh\nexit 3\n"), 0o700); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(s.folder, "null.txt"), []byte("a\x00b"), 0o600); err != nil {
				t.Fatal(err)
			}
			output, _ := s.perform(one.code, nil, "a", "--given="+one.secret)
			expectText(t, output, one.want)
			if strings.Contains(output, "t0k") {
				t.Errorf("a part of the secret is in the output:\n%s", output)
			}
		})
	}
}

func TestAClosedFolderInASearchShowsNoPartOfASecret(t *testing.T) {
	s := newStage(t, `
task a {
  param given: text
  env TOKEN: secret
  if TOKEN is "x" {
    print "x"
  }
  for f in folder "." glob "${given}/*" {
    print f
  }
}
`, "TOKEN=s3cr/t0k-en99")
	s.closed("s3cr", 0)
	output, _ := s.perform(2, nil, "a", "--given=s3cr/t0k-en99")
	expectText(t, output, "permission denied")
	if strings.Contains(output, "s3cr") {
		t.Errorf("a part of the secret is in the output:\n%s", output)
	}
}
