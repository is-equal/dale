package run_test

import (
	"os"
	"testing"

	"github.com/is-equal/dale/internal/engine/process"
)

// A program that a test starts needs a copy of this test binary as its guardian. Without this, the copy runs all the tests
// again, and each run starts more copies without an end.
func TestMain(m *testing.M) {
	if len(os.Args) > 1 && os.Args[1] == process.GuardianArg {
		os.Exit(process.GuardianMain())
	}
	os.Exit(m.Run())
}
