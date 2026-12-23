package proc

import (
	"crypto/rand"
	"strconv"
	"strings"
)

// markName is the variable that finds a program that left the tree. Its value is one part for each
// dale around the program, from the outside in: "<run>.<number>/<run>.<number>". An outer dale so
// still finds the programs of an inner one.
const markName = "DALE_RUN"

func newRun() string { return rand.Text() }

func withMark(env []string, run string, number int) []string {
	mark := run + "." + strconv.Itoa(number)
	marked := make([]string, 0, len(env)+1)
	for _, line := range env {
		outer, ok := strings.CutPrefix(line, markName+"=")
		if !ok {
			marked = append(marked, line)
			continue
		}
		if outer != "" {
			mark = outer + "/" + mark
		}
	}
	return append(marked, markName+"="+mark)
}

// numberIn gives the number of the program that this run started, or false if the mark is of another
// run.
func numberIn(mark, run string) (int, bool) {
	for part := range strings.SplitSeq(mark, "/") {
		text, ok := strings.CutPrefix(part, run+".")
		if !ok {
			continue
		}
		if n, err := strconv.Atoi(text); err == nil {
			return n, true
		}
	}
	return 0, false
}
