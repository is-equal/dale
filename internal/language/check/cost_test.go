package check

import (
	"runtime"
	"strconv"
	"strings"
	"testing"

	"github.com/is-equal/dale/internal/language/syntax"
)

// maxGrowth is how many times more a file of twice the size can cost. A straight line gives 2.
const maxGrowth = 2.3

func TestAFileWithTwiceTheTasksCostsAboutTwiceTheMemory(t *testing.T) {
	expectStraightLine(t, projectWith(50), projectWith(100))
}

func TestATaskWithTwiceTheNamesAndBlocksCostsAboutTwiceTheMemory(t *testing.T) {
	expectStraightLine(t, taskWith(100), taskWith(200))
}

func expectStraightLine(t *testing.T, small, twice string) {
	t.Helper()
	half, whole := costOf(t, small), costOf(t, twice)
	for name, pair := range map[string][2]uint64{
		"allocations": {half.allocations, whole.allocations}, "bytes": {half.bytes, whole.bytes},
	} {
		growth := float64(pair[1]) / float64(pair[0])
		t.Logf("%s: %d and %d, %.2f times", name, pair[0], pair[1], growth)
		if growth > maxGrowth {
			t.Errorf("twice the size takes %.2f times the %s, and the limit is %.1f", growth, name, maxGrowth)
		}
	}
}

// taskWith gives a file with one task, where the names and each kind of block grow together.
func taskWith(names int) string {
	var file strings.Builder
	file.WriteString("task build {\n")
	for i := range names {
		file.WriteString(strings.ReplaceAll(`  name_N = "a"
  if name_N is "b" {
    name_N = "c"
  } else if name_N is "d" {
    print name_N
  }
  for item_N in ["a", name_N] {
    print item_N
  }
  run echo ${name_N} {
    on error {
      fail "No echo of ${name_N}"
    }
  }
`, "N", strconv.Itoa(i)))
	}
	file.WriteString("}\n")
	return file.String()
}

// projectWith gives a file where all grows with the tasks: the names of the top, the functions, the calls
// between tasks and the comments. Each task needs the one before, so the graph has one long path.
func projectWith(tasks int) string {
	var file strings.Builder
	for i := range tasks {
		n := strconv.Itoa(i)
		file.WriteString("env VARIABLE_" + n + ": text = \"a\"\nvalue_" + n + " = \"text ${VARIABLE_" + n + "}\"\n")
	}
	for i := range tasks {
		n := strconv.Itoa(i)
		needs := ""
		if i > 0 {
			needs = "  needs task-" + strconv.Itoa(i-1) + " area=${area}\n"
		}
		file.WriteString(`
# One of the tasks.
task task-` + n + ` {
  help "Builds one area"
  param area: text = "web"
` + needs + `  tag = run git describe --tags
  names = [area, value_` + n + `]
  if tag is not "" and area is not "api" {
    for name in names {
      run step-` + n + ` name=${name} -- --tag "${tag}"
    }
  } else {
    run docker push "registry/${area}:${tag}" {
      on error {
        fail "No push of ${area}"
      }
    }
  }
}

function step-` + n + ` {
  param name: text
  run npm run build ${name} ${@args...}
}
`)
	}
	return file.String()
}

type cost struct{ allocations, bytes uint64 }

func costOf(t *testing.T, source string) cost {
	t.Helper()
	read := func() {
		file, problems := syntax.Parse("tasks.dale", source)
		if len(problems) > 0 {
			t.Fatal(problems[0])
		}
		if _, problems = Check(file); len(problems) > 0 {
			t.Fatal(problems[0])
		}
	}
	read() // the first one also compiles what later ones use again
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	read()
	runtime.ReadMemStats(&after)
	return cost{after.Mallocs - before.Mallocs, after.TotalAlloc - before.TotalAlloc}
}
