package schedule_test

import (
	"os"
	"syscall"
	"testing"

	"github.com/is-equal/dale/internal/engine/schedule"
)

// The flag refuses a chmod to its own owner, as another owner does. Without root, a test cannot make a folder of another
// user.
func TestAFolderWithTheRightModeNeedsNoChange(t *testing.T) {
	dir := t.TempDir()
	if err := os.Chmod(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	open(t, dir)
	if info, err := os.Stat(dir); err != nil || info.Mode().Perm() != 0o700 {
		t.Fatalf("a folder that others can read stays so: %v, %v", info.Mode(), err)
	}

	const immutable = 0x2 // UF_IMMUTABLE, sys/stat.h
	if err := syscall.Chflags(dir, immutable); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = syscall.Chflags(dir, 0) })
	if _, err := schedule.OpenStore(dir, nil); err != nil {
		t.Error(err)
	}
}
