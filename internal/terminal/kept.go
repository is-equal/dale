package terminal

import (
	"bufio"
	"bytes"
	"errors"
	"io"
	"io/fs"
	"os"
	"slices"
)

// maxKept is what stays in memory of an output that dale shows later. The rest goes to a temporary
// file, because the first error of a build is often at the start. The sum of all the outputs has no
// limit of its own, because each one belongs to a task that runs, and its program takes more memory
// than this.
const maxKept = 256 << 10

// gapBit marks a gapLine. It is next to the bit of the stream.
const gapBit = 2

// kept is the output of a program or of a task, without labels and with its secrets already hidden.
type kept struct {
	onlyEnd bool // only last reads it, so most lines can go away
	whole   bool // no line can go away. If the file fails, stuck is true and the owner shows the lines
	stuck   bool

	// text has one byte for the kind, the text and a line end for each line, also in the file. A value
	// for each line takes many times the size of a short one.
	text  []byte
	total int // lines, also the ones that are gone
	file  *os.File
	begin int // bytes of the first write to the file
	saved int64

	failed error  // of the file. The lines between head and text are gone
	head   []byte // the beginning, after the file failed
}

func (k *kept) add(c chunk) {
	kind := byte(c.stream)
	if c.gap {
		kind |= gapBit
	}
	k.text = append(k.text, kind)
	k.text = append(k.text, c.text...)
	k.text = append(k.text, '\n')
	k.total++
	if len(k.text) > maxKept {
		k.shrink()
	}
}

func (k *kept) shrink() {
	if k.onlyEnd {
		k.drop(startOfLast(k.text, shownAgain))
		if len(k.text) <= maxKept/2 {
			return
		}
	}
	if k.failed != nil {
		// Half, because one line at a time would move the whole text for each line.
		k.drop(bytes.LastIndexByte(k.text[:len(k.text)/2], '\n') + 1)
		return
	}
	err := k.spill()
	if err != nil && k.whole {
		k.stuck = true
		return
	}
	if err != nil {
		k.giveUp(err)
	}
}

// drop takes the first bytes out.
func (k *kept) drop(n int) { k.text = append(k.text[:0], k.text[n:]...) }

func startOfLast(text []byte, lines int) int {
	start := len(text)
	for range lines + 1 {
		start = bytes.LastIndexByte(text[:max(start, 0)], '\n')
	}
	return start + 1
}

func (k *kept) spill() error {
	if k.file == nil {
		// The file is only for this user. Without a name, the system deletes it also if dale is killed.
		file, err := os.CreateTemp("", "dale-output-")
		if err != nil {
			return err
		}
		k.file = file
		_ = os.Remove(file.Name()) // Windows deletes it only after close
	}
	if _, err := k.file.Write(k.text); err != nil {
		// A full disk can take a part of the text, which is also still in memory.
		_ = k.file.Truncate(k.saved)
		return err
	}
	k.saved += int64(len(k.text))
	if k.begin == 0 {
		k.begin = len(k.text)
	}
	k.text = k.text[:0]
	return nil
}

// giveUp keeps the beginning in memory and deletes the file, because the program can need the room on the disk.
func (k *kept) giveUp(err error) {
	k.failed = err
	if k.begin == 0 {
		k.head, k.text = k.text, nil
	} else {
		head := make([]byte, k.begin)
		if _, err := k.file.ReadAt(head, 0); err == nil {
			k.head = head
		}
	}
	k.close()
}

func (k *kept) empty() bool { return k.total == 0 }

// each gives the lines in small parts, because a file can be bigger than the memory. A part is valid only during
// the call.
func (k *kept) each(show func([]chunk)) {
	_ = readLines(bytes.NewReader(k.head), show)
	if k.file != nil {
		_, err := k.file.Seek(0, io.SeekStart)
		if err == nil {
			err = readLines(k.file, show)
		}
		k.failed = err
	}
	if k.failed != nil {
		show([]chunk{{stream: Stderr, text: missingText(k.failed)}})
	}
	_ = readLines(bytes.NewReader(k.text), show)
}

func missingText(err error) shown {
	if file, ok := errors.AsType[*fs.PathError](err); ok {
		err = file.Err
	}
	// Without the path, the reason of the system has nothing from outside.
	return "(lines are missing here, because the temporary file of dale failed: " + shown(err.Error()) + ")"
}

func (k *kept) last(n int) []chunk {
	var end []chunk
	k.each(func(lines []chunk) { end = lastOf(append(end, lines...), n) })
	return end
}

func lastOf(lines []chunk, n int) []chunk { return slices.Clone(lines[max(0, len(lines)-n):]) }

func readLines(from io.Reader, show func([]chunk)) error {
	text := bufio.NewReader(from)
	var part []chunk
	size := 0
	for {
		line, err := text.ReadString('\n')
		if err != nil {
			if len(part) > 0 {
				show(part)
			}
			if err == io.EOF {
				return nil
			}
			return err
		}
		part = append(part, chunk{stream: Stream(line[0] &^ gapBit), gap: line[0]&gapBit != 0, text: shown(line[1 : len(line)-1])})
		if size += len(line); size > maxQueue {
			show(part)
			part, size = part[:0], 0
		}
	}
}

func (k *kept) close() {
	if k.file == nil {
		return
	}
	k.file.Close()
	_ = os.Remove(k.file.Name())
	k.file = nil
}
