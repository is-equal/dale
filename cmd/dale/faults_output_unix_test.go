//go:build unix

package main

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// throughShell starts dale from sh, which can do to its own process what Go cannot do to another one.
func (s *stage) throughShell(line string, args ...string) (program string, words []string) {
	return "/bin/sh", append([]string{"-c", line + ` "$0" "$@"`, s.program}, args...)
}

// fullDisks are the ways to have a disk without space, and none of them fills a real one.
var fullDisks = []struct {
	name, line, why string
	open            func(folder string) (*os.File, error)
}{
	{"a limit of the size of a file", "ulimit -f 64; exec", "file too large", func(folder string) (*os.File, error) {
		return os.Create(filepath.Join(folder, "out"))
	}},
	{"a device that is always full", "exec", "no space left on device", func(string) (*os.File, error) {
		return os.OpenFile("/dev/full", os.O_WRONLY, 0)
	}},
}

// long does not fit in the limit. Its first lines do, so the failure comes in the middle.
var long = strings.Repeat("a line of a report\n", 20_000)

func TestAFullDiskIsAnErrorInEachWayToWrite(t *testing.T) {
	for _, disk := range fullDisks {
		for way, file := range map[string]string{
			"print":                       "task a {\n" + cleans + "  content = file \"report\" read\n  print content\n  run act endless\n}\n",
			"the output of a program":     "task a {\n" + cleans + "  content = run act writes\n  print content\n  run act endless\n}\n",
			"the lines of a parallel one": "task a {\n  needs parallel {\n    b\n    c\n  }\n}\ntask b {\n" + cleans + "  run act writes\n  run act endless\n}\ntask c {\n  run act endless\n}\n",
		} {
			t.Run(disk.name+"/"+way, func(t *testing.T) {
				t.Parallel()
				s := newStage(t, file)
				if err := os.WriteFile(filepath.Join(s.folder, "report"), []byte(long), 0o600); err != nil {
					t.Fatal(err)
				}
				out, err := disk.open(s.folder)
				if err != nil {
					t.Skip(err)
				}
				program, words := s.throughShell(disk.line, "a")
				s.program = program
				c := s.startInto(out, words...)
				order := s.answer(c, map[string]func(*running){"writes": gives(0, long), "cleans": gives(0, ""), "cleans more": gives(0, "")})
				output := s.expect(c, 1)
				if strings.Count(output, "error: the standard output cannot be written\n  Cause: "+disk.why+"\n") != 1 {
					t.Errorf("dale does not say it once:\n%s", output)
				}
				if !slices.Contains(order, "cleans more") {
					t.Errorf("the on exit did not run to its end: %q\n%s", order, output)
				}
			})
		}
	}
}

func TestAClosedOutputChangesNoProgramAndNoCode(t *testing.T) {
	const file = `
task works {
  got = run act first
  print got
  run act last
}

task breaks {
  print "text"
  run act broken
  run act never
}

task both {
  needs parallel {
    works
    breaks
  }
  run act never
}
`
	for _, closed := range []string{">&-", "<&- >&- 2>&-"} {
		for task, one := range map[string]struct {
			code int
			want []string
		}{"works": {0, []string{"first", "last"}}, "breaks": {3, []string{"broken"}}, "both": {3, []string{"broken", "first", "last"}}} {
			t.Run(task+" "+closed, func(t *testing.T) {
				t.Parallel()
				s := newStage(t, file)
				program, words := s.throughShell("exec "+closed, task)
				s.program = program
				c := s.start(words...)
				order := s.answer(c, map[string]func(*running){"first": gives(0, "text\n"), "last": gives(0, "text\n"), "broken": gives(3, "text\n"), "never": gives(0, "")})
				s.expect(c, one.code)
				slices.Sort(order) // two of the tasks run at the same time
				expectOrder(t, order, one.want...)
			})
		}
	}
}
