package proc

import (
	"os"
	"os/exec"
	"syscall"
	"testing"
	"time"
	"unsafe"

	"golang.org/x/sys/unix"
)

// leaveSession keeps the environment. macOS can lose a program without it, if the one that started it
// ends before dale sees it.
func leaveSession(cmd *exec.Cmd) { cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true} }

func openTerminal(t *testing.T) (ours, theirs *os.File) {
	t.Helper()
	ours, err := os.OpenFile("/dev/ptmx", os.O_RDWR, 0)
	if err != nil {
		t.Fatal(err)
	}
	fd := int(ours.Fd())
	var name [128]byte
	_, _, errno := unix.Syscall(unix.SYS_IOCTL, uintptr(fd), unix.TIOCPTYGNAME, uintptr(unsafe.Pointer(&name)))
	if errno != 0 {
		t.Fatal(errno)
	}
	for _, request := range []uint{unix.TIOCPTYGRANT, unix.TIOCPTYUNLK} {
		if err := unix.IoctlSetInt(fd, request, 0); err != nil {
			t.Fatal(err)
		}
	}
	theirs, err = os.OpenFile(unix.ByteSliceToString(name[:]), os.O_RDWR|unix.O_NOCTTY, 0)
	if err != nil {
		t.Fatal(err)
	}
	return ours, theirs
}

// macOS hides the environment of its own programs, so the mark does not find this one.
func TestDaemonOfAppleStopsWithTheTask(t *testing.T) {
	const script = `use POSIX; exit if fork; setsid(); open F, ">", "$ARGV[0]/$$"; close F; exec "/bin/sleep", "60"`
	folder := t.TempDir()
	p := programs(t, Options{})
	for started := range 20 {
		mustStart(t, p, Command{Path: "/usr/bin/perl", Args: []string{"-e", script, folder}}).Wait()
		waitChildren(t, folder, started+1)
		if err := p.End(1, 100*time.Millisecond); err != nil {
			t.Fatal(err)
		}
		checkNoneLives(t, folder)
	}
}
