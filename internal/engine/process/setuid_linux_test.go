package process

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"testing"

	"golang.org/x/sys/unix"
)

func init() {
	// Not the program id, because the one of BusyBox gives the rights back itself.
	children["user"] = func(string, []string) int { fmt.Println(os.Geteuid()); return 0 }
	terminalDales["setuid"] = func(folder string) int {
		p := New(Options{})
		c := child(folder, "user")
		c.Path = filepath.Join(folder, "program")
		c.Stdout, c.Stderr = Direct(os.Stdout), Direct(os.Stderr)
		r, err := p.Start(c, 1)
		if err != nil {
			return 1
		}
		exit, _ := r.Wait()
		if p.Close() != nil {
			return 1
		}
		return exit.Code
	}
}

// A program such as sudo gets the rights of its owner only if the copy of dale does not take them away.
func TestSetuidProgramGetsTheUserOfItsFile(t *testing.T) {
	if os.Getuid() != 0 {
		t.Skip("only root can make a setuid file of root for another user")
	}
	self, err := os.ReadFile(os.Args[0])
	if err != nil {
		t.Fatal(err)
	}
	// t.TempDir is closed to the other user.
	folder, err := os.MkdirTemp("", "dale-setuid")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(folder) })
	if err := os.Chmod(folder, 0o755); err != nil {
		t.Fatal(err)
	}
	var disk unix.Statfs_t
	if err := unix.Statfs(folder, &disk); err != nil || disk.Flags&unix.ST_NOSUID != 0 {
		t.Skip("the disk of the test ignores setuid")
	}
	for _, name := range []string{"dale", "program"} {
		if err := os.WriteFile(filepath.Join(folder, name), self, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Chmod(filepath.Join(folder, "program"), 0o755|os.ModeSetuid); err != nil {
		t.Fatal(err)
	}
	const nobody = 65534
	dale := exec.Command(filepath.Join(folder, "dale"), daleArg, "setuid", folder)
	dale.Dir = folder
	dale.SysProcAttr = &syscall.SysProcAttr{Credential: &syscall.Credential{Uid: nobody, Gid: nobody}}
	if out, err := dale.CombinedOutput(); err != nil || string(out) != "0\n" {
		t.Errorf("got the user %q and %v, want 0", out, err)
	}
}
