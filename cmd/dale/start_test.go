package main

import (
	"regexp"
	"runtime"
	"strconv"
	"testing"
)

// maxStart is how many allocations the packages of dale and its libraries can make before main. They make 550 on
// macOS, half of them for these tests, and each dale, guardian and copy pays for them. The room is for a new version of
// a library.
const maxStart = 700

// packageStart is a line of GODEBUG=inittrace=1. Only a package outside of the standard library has a dot in the first
// part of its path. The others are left out, because they change with the system and with the packages of the test.
var packageStart = regexp.MustCompile(`(?m)^init (\w+\.\w+/\S+) .* (\d+) allocs$`)

func TestTheStartOfDaleMakesFewAllocations(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("golang.org/x/sys/windows prepares each function of the system there, so the count is another one")
	}
	output, _ := newStage(t, "", "GODEBUG=inittrace=1").perform(0, nil, "--version")
	count := 0
	lines := packageStart.FindAllStringSubmatch(output, -1)
	for _, line := range lines {
		n, _ := strconv.Atoi(line[2])
		count += n
	}
	t.Logf("%d allocations in %d packages", count, len(lines))
	if len(lines) == 0 || count > maxStart {
		t.Errorf("%d allocations in %d packages, and the limit is %d:\n%s", count, len(lines), maxStart, output)
	}
}
