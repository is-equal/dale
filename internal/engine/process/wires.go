package process

import (
	"io"
	"os"
	"slices"
	"sync"
	"time"
)

// drainTime is how long dale still reads after a program ends, because a process that it left behind
// can hold the output open for ever.
const (
	drainTime = time.Second
	drainStep = 50 * time.Millisecond
)

// Sink is where an output of a program goes. A nil Sink throws the output away.
type Sink struct {
	file  *os.File
	write func([]byte)
	path  string
}

// Direct gives the program the file itself, for example the terminal.
func Direct(f *os.File) *Sink { return &Sink{file: f} }

// Collect gives the bytes to a function, which must not keep them. It does not run at the same time
// as itself, and it does not run after Wait returned. The program waits if it is slow.
func Collect(write func([]byte)) *Sink { return &Sink{write: write} }

// ReplaceFile saves the output in a file, only if the program ends with code 0.
func ReplaceFile(path string) *Sink { return &Sink{path: path} }

// wires are the input and the outputs of one program.
type wires struct {
	child   [3]*os.File
	direct  bool
	owned   []*os.File // the ends of the program that dale opened
	input   io.Reader
	feed    *os.File
	streams []*stream
	newFile *replacement
	isCut   bool // dale stopped to read before the end of an output
}

func connect(c Command, keyboardFile *os.File, keyboard bool) (*wires, error) {
	w := &wires{}
	if err := w.connectAll(c, keyboardFile, keyboard); err != nil {
		w.abort()
		return nil, err
	}
	return w, nil
}

func (w *wires) connectAll(c Command, keyboardFile *os.File, keyboard bool) error {
	var err error
	if keyboard {
		w.child[0] = keyboardFile
	} else if w.child[0], err = w.connectInput(c.Stdin); err != nil {
		return err
	}
	if w.child[1], err = w.connectOutput(c.Stdout); err != nil {
		return err
	}
	if c.Stderr == c.Stdout {
		w.child[2] = w.child[1]
		return nil
	}
	w.child[2], err = w.connectOutput(c.Stderr)
	return err
}

func (w *wires) connectInput(from io.Reader) (*os.File, error) {
	if from == nil {
		return w.own(os.Open(os.DevNull))
	}
	if f, ok := from.(*os.File); ok {
		return f, nil
	}
	read, write, err := os.Pipe()
	if err != nil {
		return nil, err
	}
	w.input, w.feed = from, write
	return w.own(read, nil)
}

func (w *wires) connectOutput(s *Sink) (*os.File, error) {
	switch {
	case s == nil:
		return w.own(os.OpenFile(os.DevNull, os.O_WRONLY, 0))
	case s.file != nil:
		w.direct = true
		return s.file, nil
	case s.path != "":
		newFile, err := replace(s.path)
		if err != nil {
			return nil, err
		}
		w.newFile = newFile
		return newFile.file, nil
	}
	read, write, err := os.Pipe()
	if err != nil {
		return nil, err
	}
	w.streams = append(w.streams, &stream{from: read, write: s.write, end: make(chan struct{})})
	return w.own(write, nil)
}

func (w *wires) own(f *os.File, err error) (*os.File, error) {
	if err == nil {
		w.owned = append(w.owned, f)
	}
	return f, err
}

func (w *wires) closeOwned() {
	for _, f := range w.owned {
		f.Close()
	}
}

func (w *wires) abort() {
	w.closeOwned()
	for _, s := range w.streams {
		s.from.Close()
	}
	if w.feed != nil {
		w.feed.Close()
	}
	if w.newFile != nil {
		w.newFile.discard()
	}
}

func (w *wires) started() {
	w.closeOwned()
	for _, s := range w.streams {
		go s.copy()
	}
	if w.feed == nil {
		return
	}
	go func() {
		// A program can close its input before the end. That is not an error.
		_, _ = io.Copy(w.feed, w.input)
		w.feed.Close()
	}()
}

// finish reads the rest of the output and saves or throws away the new file.
func (w *wires) finish(success bool) error {
	left := drainTime
	for _, s := range w.streams {
		left = s.drain(left)
	}
	w.isCut = slices.ContainsFunc(w.streams, (*stream).isOff)
	if w.newFile == nil {
		return nil
	}
	if !success {
		w.newFile.discard()
		return nil
	}
	return w.newFile.save()
}

// stream reads one pipe until its end, also after dale stops to care, because a program that is left
// behind dies if its output closes.
type stream struct {
	from  *os.File
	write func([]byte)
	end   chan struct{}

	mu  sync.Mutex
	off bool
}

func (s *stream) copy() {
	defer close(s.end)
	defer s.from.Close()
	buf := make([]byte, 32*1024)
	for {
		n, err := s.from.Read(buf)
		if n > 0 {
			s.deliver(buf[:n])
		}
		if err != nil {
			return
		}
	}
}

func (s *stream) deliver(b []byte) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.off {
		s.write(b)
	}
}

func (s *stream) isOff() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.off
}

// drain waits for the end of the output for the time left, and gives back what remains of it. The
// lock keeps the time of a slow write out, so a blocked screen loses no text.
func (s *stream) drain(left time.Duration) time.Duration {
	for {
		select {
		case <-s.end:
			return left
		case <-time.After(min(left, drainStep)):
		}
		left = max(0, left-drainStep)
		s.mu.Lock()
		s.off = left == 0
		s.mu.Unlock()
		if left == 0 {
			return 0
		}
	}
}
