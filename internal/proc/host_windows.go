package proc

import (
	"os"
	"path/filepath"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// GuardianArg and GuardianMain are for the other systems. Windows closes the jobs of a dale that
// dies, and with them all the programs.
const GuardianArg = "__dale-guardian"

func GuardianMain() int { return 0 }

// jobList is PROC_THREAD_ATTRIBUTE_JOB_LIST, which golang.org/x/sys does not have. With it the
// program is in the job before its first line runs.
const jobList = 0x0002000d

type host struct {
	run    string
	number int
}

func openHost(Options) (*host, error) { return &host{run: newRun()}, nil }

func (h *host) close() []Survivor { return nil }

// tree is a program and all that it started, in one job.
type tree struct {
	job      *job
	process  windows.Handle
	pid      uint32
	name     string
	ownGroup bool
}

func (h *host) start(c Command, files [3]*os.File, keyboard bool) (*tree, error) {
	application, line, err := commandLine(c)
	if err != nil {
		return nil, err
	}
	j, err := newJob()
	if err != nil {
		return nil, err
	}
	h.number++
	env, err := environmentBlock(withMark(c.Env, h.run, h.number))
	if err != nil {
		j.close()
		return nil, err
	}
	info, err := createProcess(j, application, line, c.Dir, env, files, keyboard)
	if err != nil {
		j.close()
		return nil, err
	}
	windows.CloseHandle(info.Thread)
	return &tree{job: j, process: info.Process, pid: info.ProcessId, name: filepath.Base(c.Path), ownGroup: !keyboard}, nil
}

func commandLine(c Command) (application, line string, err error) {
	if !isBatch(c.Path) {
		return c.Path, windows.ComposeCommandLine(append([]string{c.Path}, c.Args...)), nil
	}
	folder, err := windows.GetSystemDirectory()
	if err != nil {
		return "", "", err
	}
	cmdExe := filepath.Join(folder, "cmd.exe")
	line, err = batchLine(cmdExe, c.Path, c.Args)
	return cmdExe, line, err
}

func environmentBlock(env []string) ([]uint16, error) {
	var block []uint16
	for _, variable := range env {
		text, err := windows.UTF16FromString(variable)
		if err != nil {
			return nil, err
		}
		block = append(block, text...)
	}
	return append(block, 0), nil
}

func createProcess(j *job, application, line, dir string, env []uint16, files [3]*os.File, keyboard bool) (*windows.ProcessInformation, error) {
	application16, err := windows.UTF16PtrFromString(application)
	if err != nil {
		return nil, err
	}
	line16, err := windows.UTF16PtrFromString(line)
	if err != nil {
		return nil, err
	}
	var dir16 *uint16
	if dir != "" {
		if dir16, err = windows.UTF16PtrFromString(dir); err != nil {
			return nil, err
		}
	}
	handles, err := inheritable(files)
	defer closeHandles(handles)
	if err != nil {
		return nil, err
	}
	attributes, err := windows.NewProcThreadAttributeList(2)
	if err != nil {
		return nil, err
	}
	defer attributes.Delete()
	// Only these handles, so that a program does not hold the pipe of another one open.
	err = attributes.Update(windows.PROC_THREAD_ATTRIBUTE_HANDLE_LIST, unsafe.Pointer(&handles[0]), uintptr(len(handles))*unsafe.Sizeof(handles[0]))
	if err != nil {
		return nil, err
	}
	if err := attributes.Update(jobList, unsafe.Pointer(&j.handle), unsafe.Sizeof(j.handle)); err != nil {
		return nil, err
	}

	startup := &windows.StartupInfoEx{ProcThreadAttributeList: attributes.List()}
	startup.Cb = uint32(unsafe.Sizeof(*startup))
	startup.Flags = windows.STARTF_USESTDHANDLES
	startup.StdInput, startup.StdOutput, startup.StdErr = handles[0], handles[1], handles[2]
	flags := uint32(windows.EXTENDED_STARTUPINFO_PRESENT | windows.CREATE_UNICODE_ENVIRONMENT)
	if !keyboard {
		flags |= windows.CREATE_NEW_PROCESS_GROUP
	}
	info := new(windows.ProcessInformation)
	err = windows.CreateProcess(application16, line16, nil, nil, true, flags, &env[0], dir16, &startup.StartupInfo, info)
	return info, err
}

func inheritable(files [3]*os.File) ([]windows.Handle, error) {
	self := windows.CurrentProcess()
	var handles []windows.Handle
	for _, f := range files {
		var h windows.Handle
		err := windows.DuplicateHandle(self, windows.Handle(f.Fd()), self, &h, 0, true, windows.DUPLICATE_SAME_ACCESS)
		if err != nil {
			return handles, err
		}
		handles = append(handles, h)
	}
	return handles, nil
}

func closeHandles(handles []windows.Handle) {
	for _, h := range handles {
		windows.CloseHandle(h)
	}
}

// wait does not trust the handle alone. Windows can keep a program that ended for minutes, for
// example an emulated one that was killed while it started. It already has its exit code then.
func (t *tree) wait() ending {
	var code uint32
	var seen time.Time
	for {
		event, err := windows.WaitForSingleObject(t.process, 500)
		if err != nil || windows.GetExitCodeProcess(t.process, &code) != nil {
			return ending{code: 1}
		}
		if event == windows.WAIT_OBJECT_0 {
			break
		}
		if code == stillActive {
			continue
		}
		if seen.IsZero() {
			seen = time.Now()
		}
		if time.Since(seen) > killLimit {
			break
		}
	}
	return ending{code: int(code), ctrlC: code == uint32(windows.STATUS_CONTROL_C_EXIT)}
}

func (t *tree) alive() bool { return t.job.alive() }

// ask cannot reach a program with the keyboard alone, because it shares the group of dale. It also
// fails without a console, for example in a service.
func (t *tree) ask() bool {
	t.job.hold()
	return t.ownGroup && t.alive() && windows.GenerateConsoleCtrlEvent(windows.CTRL_BREAK_EVENT, t.pid) == nil
}

// askToEnd has no signal on Windows.
func (t *tree) askToEnd() bool { return false }

const (
	stillActive = 259 // STILL_ACTIVE
	killLimit   = 2 * time.Second
)

func (t *tree) kill() []Survivor {
	t.job.terminate()
	for begin := time.Now(); t.alive(); time.Sleep(2 * time.Millisecond) {
		if time.Since(begin) < killLimit {
			continue
		}
		if t.job.active() == 0 {
			return nil
		}
		return []Survivor{{PID: int(t.pid), Name: t.name}}
	}
	return nil
}

func (t *tree) sample() Usage { return t.job.usage() }

func (t *tree) forget() {
	t.job.close()
	windows.CloseHandle(t.process)
}
