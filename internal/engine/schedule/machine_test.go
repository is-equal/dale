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
	first, err := l.Read()
	if err != nil {
		t.Fatal(err)
	}
	clock = clock.Add(time.Second)
	root["sys/fs/cgroup/ci/job/cpu.stat"] = file("usage_usec 2500000\n")
	m, err := l.Read()
	if err != nil {
		t.Fatal(err)
	}
	if m.Total != 2000000000 || m.Free != 1000000000 || m.Cores != 2 || m.CPUTime-first.CPUTime != 1500*time.Millisecond {
		t.Fatalf("got %+v after %+v", m, first)
	}
}

func TestTheCPUOfLinuxHasTheTimeAndTheThreadsThatRunBesideDale(t *testing.T) {
	root := fstest.MapFS{
		"proc/meminfo": file("MemTotal: 1000 kB\nMemAvailable: 500 kB\n"),
		"proc/stat":    file("cpu  100 0 50 9000 70 0 0 0 0 0\ncpu0 100 0 50 9000 70 0 0 0 0 0\nprocs_running 4\n"),
	}
	l := &linuxMachine{root: root, cpus: 8, now: time.Now}
	first, err := l.Read()
	if err != nil || first.Demand != 3 {
		t.Fatalf("got %+v, %v", first, err)
	}
	root["proc/stat"] = file("cpu  300 0 150 9900 90 0 0 0 0 0\ncpu0 300 0 150 9900 90 0 0 0 0 0\nprocs_running 1\n")
	m, err := l.Read()
	if err != nil || m.Demand != 0 || m.CPUTime-first.CPUTime != 3*time.Second {
		t.Fatalf("got %+v after %+v, %v", m, first, err)
	}
}

func TestOnlyTheCPUsThatDaleCanUseCountInACpuset(t *testing.T) {
	root := fstest.MapFS{"proc/meminfo": file("MemTotal: 1000 kB\nMemAvailable: 500 kB\n")}
	stat := func(outside, inside int) *fstest.MapFile {
		line := "cpu%s %d 0 0 0 0 0 0 0 0 0\n"
		return file(fmt.Sprintf(line, " ", 3*outside+inside) + fmt.Sprintf(line, "0", outside) + fmt.Sprintf(line, "1", outside) +
			fmt.Sprintf(line, "2", inside) + fmt.Sprintf(line, "3", outside) + "procs_running 9\n")
	}
	l := &linuxMachine{root: root, cpus: 1, canUse: func(cpu int) bool { return cpu == 2 }, now: time.Now}
	root["proc/stat"] = stat(1000, 100)
	first, err := l.Read()
	if err != nil || first.Demand != 0 {
		t.Fatalf("got %+v, %v, and the threads of the other CPUs count", first, err)
	}
	root["proc/stat"] = stat(2000, 150)
	m, err := l.Read()
	if err != nil || m.CPUTime-first.CPUTime != 500*time.Millisecond {
		t.Fatalf("got %+v after %+v, %v", m, first, err)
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
	first, err := machine.Read()
	m, busy := first, 0.0
	// The systems count the CPU in steps of up to 16 ms, and macOS can repeat a count for a second. On a busy computer the
	// first new count then has the work of that second too, which looks like too many cores until more time passes.
	possible := func() bool { return busy > 0 && busy <= m.Cores*1.5 }
	for start := time.Now(); err == nil && !possible() && time.Since(start) < 10*time.Second; {
		for work := time.Now(); time.Since(work) < 200*time.Millisecond; {
		}
		m, err = machine.Read()
		busy = float64(m.CPUTime-first.CPUTime) / float64(m.Now.Sub(first.Now))
	}
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("%s: %+v, %.1f cores in use", runtime.GOOS, m, busy)
	if m.Total <= 0 || m.Free <= 0 || m.Free > m.Total || !possible() || m.Demand < 0 {
		t.Fatalf("%s: %+v, %.1f cores in use", runtime.GOOS, m, busy)
	}
}
