package proc

import "golang.org/x/sys/unix"

// forkWatch hears of each fork and each exec at once. A program that starts another one and ends breaks the line
// from parent to child, if dale did not see it in the middle. The environment does not help for the
// programs of Apple.
type forkWatch struct {
	queue   int
	watcher *watcher
	ended   chan struct{}
}

// quitIdent is the event of dale itself that ends the wait.
const quitIdent = 1

func watchForks(w *watcher) (*forkWatch, error) {
	queue, err := unix.Kqueue()
	if err != nil {
		return nil, err
	}
	unix.CloseOnExec(queue)
	f := &forkWatch{queue: queue, watcher: w, ended: make(chan struct{})}
	quit := unix.Kevent_t{Ident: quitIdent, Filter: unix.EVFILT_USER, Flags: unix.EV_ADD | unix.EV_CLEAR}
	if _, err := unix.Kevent(queue, []unix.Kevent_t{quit}, nil, nil); err != nil {
		unix.Close(queue)
		return nil, err
	}
	go f.listen()
	return f, nil
}

func (f *forkWatch) listen() {
	defer close(f.ended)
	events := make([]unix.Kevent_t, 64)
	for {
		n, err := unix.Kevent(f.queue, nil, events, nil)
		if err != nil && err != unix.EINTR {
			return
		}
		for _, e := range events[:max(n, 0)] {
			if e.Filter == unix.EVFILT_USER {
				return
			}
			f.watcher.changed(int(e.Ident))
		}
	}
}

// add runs under the lock of the watcher. The program can fork before dale listens, so it looks at
// the children too.
func (f *forkWatch) add(pid int) {
	event := unix.Kevent_t{Ident: uint64(pid), Filter: unix.EVFILT_PROC, Flags: unix.EV_ADD | unix.EV_CLEAR, Fflags: unix.NOTE_FORK | unix.NOTE_EXEC}
	if _, err := unix.Kevent(f.queue, []unix.Kevent_t{event}, nil, nil); err != nil {
		return
	}
	f.watcher.joinChildren(pid)
}

// changed reads the whole table if the program already ended, because its children then have another
// parent.
func (w *watcher) changed(pid int) {
	p, err := identify(pid)
	w.mu.Lock()
	if t := w.members[p.id]; err == nil && t != nil {
		w.update(p, t)
	}
	w.joinChildren(pid)
	w.mu.Unlock()
	if err != nil || unix.Kill(pid, 0) == unix.ESRCH {
		_ = w.refresh()
	}
}

func (w *watcher) joinChildren(pid int) {
	for _, child := range childrenOf(pid) {
		p, err := identify(child)
		if err != nil || w.members[p.id] != nil {
			continue
		}
		if t := w.treeOfParent(p); t != nil {
			w.join(p, t)
		}
	}
}

func (f *forkWatch) close() {
	quit := unix.Kevent_t{Ident: quitIdent, Filter: unix.EVFILT_USER, Fflags: unix.NOTE_TRIGGER}
	if _, err := unix.Kevent(f.queue, []unix.Kevent_t{quit}, nil, nil); err == nil {
		<-f.ended
	}
	unix.Close(f.queue)
}
