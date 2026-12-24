package terminal_test

import (
	"encoding/json"
	"flag"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/is-equal/dale/internal/engine/eval"
	"github.com/is-equal/dale/internal/engine/plan"
	"github.com/is-equal/dale/internal/engine/process"
	"github.com/is-equal/dale/internal/engine/run"
	"github.com/is-equal/dale/internal/engine/schedule"
	"github.com/is-equal/dale/internal/language/check"
	"github.com/is-equal/dale/internal/language/syntax"
	"github.com/is-equal/dale/internal/system"
	"github.com/is-equal/dale/internal/terminal"
)

const (
	gib = 1 << 30

	simulatorFile = "../../website/src/simulator.json"
	simulatorStep = 500 * time.Millisecond
	fixedJobs     = 4 // of make -j4
)

var writeSimulator = flag.Bool("write-simulator", false, "write the data of the simulator of the website")

// The project and the computer are invented. Do not change them to make dale look better.
var (
	simulatorSize  = schedule.MachineSize{Cores: 8, Memory: 16 * gib}
	simulatorTasks = []simulatorTask{
		{"lint", 0.7, 1, 4}, {"types", 1, 1, 6}, {"test-api", 2, 2, 10},
		{"test-web", 1.6, 1, 8}, {"build", 2.4, 2, 12}, {"docs", 0.6, 1, 5},
	}
)

// simulatorTask takes its Memory, in GB, at its start and gives it back at its end.
type simulatorTask struct {
	Name    string  `json:"name"`
	Memory  float64 `json:"memory"`
	Cores   int     `json:"cores"`
	Seconds int     `json:"seconds"`
}

// simulator is the file of the website. Memory is in GB.
type simulator struct {
	Memory float64         `json:"memory"`
	Cores  float64         `json:"cores"`
	Kept   float64         `json:"kept"` // what dale leaves for the system
	Step   float64         `json:"step"` // seconds between two frames
	Tasks  []simulatorTask `json:"tasks"`
	Cases  []simulatorCase `json:"cases"`
}

type simulatorCase struct {
	Free float64       `json:"free"`
	Dale simulatorSide `json:"dale"`
	Make simulatorSide `json:"make"`
}

// simulatorSide has either Seconds, or Stopped and Short.
type simulatorSide struct {
	Seconds float64 `json:"seconds,omitempty"`
	// Stopped tells that the tasks do not fit in the last frame. There is no end and no time, because what
	// happens then depends on the system.
	Stopped bool             `json:"stopped,omitempty"`
	Short   float64          `json:"short,omitempty"` // the memory that is missing in the last frame
	Frames  []simulatorFrame `json:"frames"`
}

type simulatorFrame struct {
	Free   float64  `json:"free"`             // below 0 if the tasks do not fit
	State  string   `json:"state"`            // one letter for each task: Waiting, Running or Done
	Screen []string `json:"screen,omitempty"` // of dale, in 120 columns
	Narrow []string `json:"narrow,omitempty"` // of dale, in 40 columns
	// Opening is of dale, in 60 columns. Only the first case has it, for the terminal at the top of the home page.
	Opening []string `json:"opening,omitempty"`
}

func TestSimulatorOfTheWebsiteShowsWhatDaleDoes(t *testing.T) {
	data := simulator{
		Memory: inGB(simulatorSize.Memory), Cores: simulatorSize.Cores, Kept: terminal.Up(float64(keptForSystem()) / gib),
		Step: simulatorStep.Seconds(), Tasks: simulatorTasks,
	}
	for _, free := range []float64{11, 8, 5} {
		one := simulatorCase{Free: free, Dale: sideOfDale(t, inBytes(free)), Make: sideOfMake(inBytes(free))}
		t.Logf("%v GB free: dale %s, make -j4 %s", free, one.Dale.result(), one.Make.result())
		data.Cases = append(data.Cases, one)
	}
	first := data.Cases[0]
	for i, frame := range runSimulated(t, inBytes(first.Free), 60).Frames {
		first.Dale.Frames[i].Opening = frame.Screen
	}
	// Without an indent, but with one value in each line, the file stays small and a diff is easy to read.
	text, err := json.MarshalIndent(data, "", "")
	if err != nil {
		t.Fatal(err)
	}
	want := string(text) + "\n"
	if *writeSimulator {
		if err := os.WriteFile(simulatorFile, []byte(want), 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	got, err := os.ReadFile(simulatorFile)
	// Git can change the line ends on Windows.
	if err != nil || strings.ReplaceAll(string(got), "\r\n", "\n") != want {
		t.Errorf("website/src/simulator.json is not what dale does now (read error: %v). At the root of the project, run: go run ./cmd/dale simulator", err)
	}
}

func inBytes(gb float64) int64 { return int64(math.Round(gb*10)) * gib / 10 }
func inGB(n int64) float64     { return math.Round(float64(n)/gib*10) / 10 }

// keptForSystem asks for a task that never fits, because only the reason of a wait has this number.
func keptForSystem() int64 {
	m := schedule.Snapshot{Total: simulatorSize.Memory, Free: gib, Cores: simulatorSize.Cores}
	other := schedule.Claim{ID: 1, Memory: 2 * gib, MemoryNow: 2 * gib, CPU: 1, CPUNow: 1, Known: true}
	tooLarge := schedule.Request{ID: 2, Memory: m.Total, CPU: 1, Known: true}
	return schedule.Decide(m, []schedule.Claim{other}, []schedule.Request{tooLarge}, schedule.Policy{})[0].Reason.Kept
}

// add stops the side if the tasks of the frame do not fit.
func (s *simulatorSide) add(f simulatorFrame) {
	s.Frames = append(s.Frames, f)
	if f.Free < 0 {
		s.Stopped, s.Short = true, -f.Free
	} else if isOver(f.State) {
		s.Seconds = float64(len(s.Frames)-1) * simulatorStep.Seconds()
	}
}

func (s *simulatorSide) result() string {
	if s.Stopped {
		return "stops, because the tasks do not fit"
	}
	return time.Duration(s.Seconds * float64(time.Second)).String()
}

func isOver(state string) bool { return strings.Trim(state, "D") == "" }

// freeAfter gives what the running tasks leave of the free memory.
func freeAfter(free int64, state string) int64 {
	for i, task := range simulatorTasks {
		if state[i] == 'R' {
			free -= inBytes(task.Memory)
		}
	}
	return free
}

// sideOfMake starts the tasks in the order of the file, up to a fixed number.
func sideOfMake(free int64) simulatorSide {
	var side simulatorSide
	state := []byte(strings.Repeat("W", len(simulatorTasks)))
	starts := make([]time.Duration, len(simulatorTasks))
	for at := time.Duration(0); side.Seconds == 0 && !side.Stopped; at += simulatorStep {
		active := 0
		for i, task := range simulatorTasks {
			if state[i] == 'R' && at-starts[i] >= time.Duration(task.Seconds)*time.Second {
				state[i] = 'D'
			}
			if state[i] == 'R' {
				active++
			}
		}
		for i := range state {
			if state[i] == 'W' && active < fixedJobs {
				state[i], starts[i] = 'R', at
				active++
			}
		}
		side.add(simulatorFrame{Free: inGB(freeAfter(free, string(state))), State: string(state)})
	}
	return side
}

func sideOfDale(t *testing.T, free int64) simulatorSide {
	t.Helper()
	side, narrow := runSimulated(t, free, 120), runSimulated(t, free, 40)
	for i := range side.Frames {
		side.Frames[i].Narrow = narrow.Frames[i].Screen
	}
	return side
}

// runSimulated runs the real plan, gate, history and screen of dale. Only the clock, the computer and the
// programs are not real.
func runSimulated(t *testing.T, free int64, cols int) simulatorSide {
	t.Helper()
	var side simulatorSide
	synctest.Test(t, func(t *testing.T) {
		computer := &simulatedComputer{free: free, state: []byte(strings.Repeat("W", len(simulatorTasks)))}
		planned, history := simulatedPlan(t), historyOfThreeRuns(t)
		screen, seen := terminal.OpenVirtual(t, cols)
		gate := &run.Gate{Machine: computer, Now: time.Now}
		defer gate.Close()
		ended := make(chan int, 1)
		go func() {
			ended <- run.Run(run.Options{Plan: planned, Screen: screen, Programs: computer, Gate: gate, History: history, Now: time.Now})
			screen.Close()
		}()
		time.Sleep(100 * time.Millisecond) // more than all that lasts adds
		for side.Seconds == 0 && !side.Stopped {
			synctest.Wait()
			state := computer.states()
			side.add(simulatorFrame{Free: inGB(freeAfter(free, state)), State: state, Screen: seen()})
			time.Sleep(simulatorStep)
		}
		if code := <-ended; code != 0 {
			t.Errorf("dale gives the code %d", code)
		}
	})
	return side
}

// simulatedPlan gives each task a program that LookPath finds. Nothing runs it.
func simulatedPlan(t *testing.T) *plan.Plan {
	t.Helper()
	folder := t.TempDir()
	for _, name := range []string{"work", "work.exe"} {
		if err := os.WriteFile(filepath.Join(folder, name), nil, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	names, tasks := "", ""
	for _, task := range simulatorTasks {
		names += "    " + task.Name + "\n"
		tasks += "task " + task.Name + " {\n  run work " + task.Name + "\n}\n"
	}
	file, problems := syntax.Parse("tasks.dale", "task check {\n  needs parallel {\n"+names+"  }\n}\n"+tasks)
	if len(problems) > 0 {
		t.Fatal(problems)
	}
	project, problems := check.Check(file)
	if len(problems) > 0 {
		t.Fatal(problems)
	}
	world := &eval.World{Project: project, Root: t.TempDir(), System: system.Detect(), Now: time.Now}
	planned, err := plan.Build(world, system.NewEnv(runtime.GOOS, []string{"PATH=" + folder}), plan.Goal{Task: project.Task("check")})
	if err != nil {
		t.Fatal(err)
	}
	return planned
}

func historyOfThreeRuns(t *testing.T) *schedule.History {
	t.Helper()
	store, err := schedule.OpenStore(t.TempDir(), nil)
	if err != nil {
		t.Fatal(err)
	}
	history := store.History(schedule.Project{}, simulatorSize, time.Now)
	for i, task := range simulatorTasks {
		ran := schedule.PastRun{Memory: inBytes(task.Memory), CPUTime: time.Duration(task.Cores) * lasts(i), Duration: lasts(i)}
		for range 3 {
			if err := history.Record(schedule.TaskKey{Task: task.Name}, ran); err != nil {
				t.Fatal(err)
			}
		}
	}
	if err := history.Write(); err != nil {
		t.Fatal(err)
	}
	return history
}

// lasts is a few milliseconds above the time of the task, and the powers of two make each sum different. So no
// two tasks end together or when the gate looks again, and the order of the goroutines changes nothing.
func lasts(task int) time.Duration {
	return time.Duration(simulatorTasks[task].Seconds)*time.Second + time.Millisecond<<task
}

// simulatedComputer has the memory, the cores and the programs of one run.
type simulatedComputer struct {
	free int64

	mu    sync.Mutex
	state []byte // of each task, as in simulatorFrame
}

func (c *simulatedComputer) set(task int, state byte) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.state[task] = state
}

func (c *simulatedComputer) states() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return string(c.state)
}

func (c *simulatedComputer) Read() (schedule.Snapshot, error) {
	state := c.states()
	m := schedule.Snapshot{Now: time.Now(), Total: simulatorSize.Memory, Free: freeAfter(c.free, state), Cores: simulatorSize.Cores}
	for i, task := range simulatorTasks {
		if state[i] == 'R' {
			m.BusyCPU += float64(task.Cores)
		}
	}
	return m, nil
}

func (c *simulatedComputer) Start(command process.Command, _ process.UnitID) (process.Running, error) {
	task := slices.IndexFunc(simulatorTasks, func(s simulatorTask) bool { return s.Name == command.Args[0] })
	c.set(task, 'R')
	return &simulatedProgram{computer: c, task: task, start: time.Now()}, nil
}

func (c *simulatedComputer) End(process.UnitID, time.Duration) error { return nil }
func (c *simulatedComputer) Forced() <-chan struct{}                 { return nil }

type simulatedProgram struct {
	computer *simulatedComputer
	task     int
	start    time.Time
}

func (p *simulatedProgram) Sample() process.Usage {
	task := simulatorTasks[p.task]
	memory := uint64(inBytes(task.Memory))
	return process.Usage{Memory: memory, Peak: memory, CPU: time.Duration(task.Cores) * time.Since(p.start)}
}

func (p *simulatedProgram) Wait() (process.Exit, process.Usage) {
	time.Sleep(lasts(p.task))
	p.computer.set(p.task, 'D')
	return process.Exit{}, p.Sample()
}

func (p *simulatedProgram) Stop(time.Duration) {}
