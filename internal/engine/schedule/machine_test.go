package schedule

import (
	"fmt"
	"runtime"
	"testing"
	"testing/fstest"
	"time"
)

func file(text string) *fstest.MapFile { return &fstest.MapFile{Data: []byte(text)} }

func TestContainerLimitsWinOverTheMachine(t *testing.T) {
	root := fstest.MapFS{
		"proc/meminfo":                    file("MemTotal: 16000000 kB\nMemAvailable: 8000000 kB\n"),
		"proc/self/cgroup":                file("0::/ci/job\n"),
		"sys/fs/cgroup/ci/job/memory.max": file("max\n"),
		"sys/fs/cgroup/ci/memory.max":     file("2000000000\n"),
		"sys/fs/cgroup/ci/memory.current": file("1500000000\n"),
		"sys/fs/cgroup/ci/memory.stat":    file("anon 5\ninactive_file 500000000\n"),
		"sys/fs/cgroup/ci/job/cpu.max":    file("200000 100000\n"),
		"sys/fs/cgroup/ci/job/cpu.stat":   file("usage_usec 1000000\n"),
	}
	clock := time.Unix(100, 0)
	l := &linuxMachine{root: root, cpus: 8, now: func() time.Time { return clock }}
	if _, err := l.Read(); err != nil {
		t.Fatal(err)
	}
	clock = clock.Add(time.Second)
	root["sys/fs/cgroup/ci/job/cpu.stat"] = file("usage_usec 2500000\n")
	m, err := l.Read()
	if err != nil {
		t.Fatal(err)
	}
	if m.Total != 2000000000 || m.Free != 1000000000 || m.Cores != 2 || m.BusyCPU != 1.5 {
		t.Fatalf("got %+v", m)
	}
}

func TestPressureStartsAbove10AndEndsOnlyWhenTheLongAverageIsLowToo(t *testing.T) {
	root := fstest.MapFS{"proc/meminfo": file("MemTotal: 1000 kB\nMemAvailable: 500 kB\n")}
	clock := time.Unix(100, 0)
	l := &linuxMachine{root: root, cpus: 1, now: func() time.Time { return clock }}
	read := func(seconds int, stalledSeconds float64) bool {
		clock = time.Unix(100+int64(seconds), 0)
		root["proc/pressure/memory"] = file(fmt.Sprintf("some avg10=0.00 avg60=0 avg300=0 total=%.0f\n", stalledSeconds*1e6))
		m, err := l.Read()
		if err != nil {
			t.Fatal(err)
		}
		return m.Pressure
	}
	read(0, 0)
	if !read(5, 4) {
		t.Fatal("80% of 5 s stalled is no pressure")
	}
	if !read(30, 4) {
		t.Fatal("pressure ended while the 30 s average is above 5")
	}
	if read(36, 4) {
		t.Fatal("pressure did not end")
	}
}

func TestAWarningOfTheSystemHoldsFor10Seconds(t *testing.T) {
	var r recent
	at := func(seconds int, alarm bool) bool { return r.seen(time.Unix(int64(seconds), 0), alarm) }
	if at(1, false) || !at(2, true) || !at(11, false) || at(12, false) {
		t.Fatal("wrong pressure after a warning")
	}
}

func TestAComputerThatCannotBeReadStillGivesItsCores(t *testing.T) {
	root := fstest.MapFS{"sys/fs/cgroup/cpu.max": file("200000 100000\n")}
	l := &linuxMachine{root: root, cpus: 8, now: time.Now}
	if m, err := l.Read(); err == nil || m.Cores != 2 || m.Now.IsZero() {
		t.Fatalf("got %+v, %v", m, err)
	}
}

func TestThisComputerCanBeRead(t *testing.T) {
	machine := NewMachine(time.Now)
	m, err := machine.Read()
	// The systems count the CPU in steps of up to 16 ms, and macOS can repeat a count for a second.
	for start := time.Now(); err == nil && m.BusyCPU == 0 && time.Since(start) < 10*time.Second; {
		for work := time.Now(); time.Since(work) < 200*time.Millisecond; {
		}
		m, err = machine.Read()
	}
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("%s: %+v", runtime.GOOS, m)
	if m.Total <= 0 || m.Free <= 0 || m.Free > m.Total || m.BusyCPU <= 0 || m.BusyCPU > m.Cores*1.5 {
		t.Fatalf("%s: %+v", runtime.GOOS, m)
	}
}
