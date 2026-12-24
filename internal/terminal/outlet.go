package terminal

import (
	"bytes"
	"io"
	"os"
	"time"
)

// lastWrites is how long each write can take after a signal.
const lastWrites = time.Second

// outlet is an output of dale that a signal can free. A write to a pipe that nobody reads, as in a
// stopped "dale | less", never ends, and Go has no deadline for an output that dale did not open.
// The caller makes one write at a time.
type outlet struct {
	file    io.Writer
	hurry   <-chan struct{} // closed at the first signal
	texts   chan []byte
	results chan error
	gone    bool
}

func newOutlet(file io.Writer, hurry <-chan struct{}) *outlet {
	return &outlet{file: file, hurry: hurry}
}

// Write copies the bytes, because an abandoned write still reads them after it gives back.
func (o *outlet) Write(b []byte) (int, error) { return o.send(bytes.Clone(b)) }

func (o *outlet) WriteString(s string) (int, error) { return o.send([]byte(s)) }

func (o *outlet) send(b []byte) (int, error) {
	if o.gone {
		return 0, os.ErrDeadlineExceeded
	}
	if o.texts == nil {
		o.texts, o.results = make(chan []byte), make(chan error, 1)
		go o.write()
	}
	o.texts <- b
	select {
	case err := <-o.results:
		return written(b, err)
	case <-o.hurry:
	}
	select {
	case err := <-o.results:
		return written(b, err)
	case <-time.After(lastWrites):
		o.gone = true
		return 0, os.ErrDeadlineExceeded
	}
}

func (o *outlet) write() {
	for b := range o.texts {
		_, err := o.file.Write(b)
		o.results <- err
	}
}

func written(b []byte, err error) (int, error) {
	if err != nil {
		return 0, err
	}
	return len(b), nil
}
