package terminal

import (
	"bufio"
	"io"
	"os"
	"slices"
	"strings"
)

// maxKept is what stays in memory of an output that dale shows only after a failure. The rest goes
// to a temporary file, because the first error of a build is often at the start.
const maxKept = 1 << 20

// kept is the output of a program, with its secrets already hidden.
type kept struct {
	lines []chunk
	size  int
	total int // lines, also the ones that are gone
	file  *os.File
	cut   bool // the file could not be written, so the first lines are gone
}

func (k *kept) add(c chunk) {
	k.lines = append(k.lines, c)
	k.size += len(c.text) + 1
	k.total++
	if k.size > maxKept {
		k.spill()
	}
}

func (k *kept) spill() {
	if k.file == nil && !k.cut {
		// The file is only for this user. Without a name, the system deletes it also if dale is killed.
		if file, err := os.CreateTemp("", "dale-output-"); err == nil {
			k.file = file
			_ = os.Remove(file.Name()) // Windows deletes it only after close
		}
	}
	if k.file != nil {
		var text strings.Builder
		for _, line := range k.lines {
			text.WriteByte(byte(line.stream))
			text.WriteString(line.text + "\n")
		}
		if _, err := k.file.WriteString(text.String()); err == nil {
			k.lines, k.size = nil, 0
			return
		}
		k.close()
	}
	k.cut = true
	for k.size > maxKept && len(k.lines) > 1 {
		k.size -= len(k.lines[0].text) + 1
		k.lines = k.lines[1:]
	}
}

func (k *kept) empty() bool { return k.file == nil && len(k.lines) == 0 }

// each gives the lines in parts, because a file can be bigger than the memory.
func (k *kept) each(show func([]chunk)) {
	if k.file != nil {
		if _, err := k.file.Seek(0, io.SeekStart); err != nil {
			k.cut = true
		} else {
			k.read(show)
		}
	}
	show(k.lines)
}

func (k *kept) last(n int) []chunk {
	var end []chunk
	k.each(func(lines []chunk) { end = lastOf(append(end, lines...), n) })
	return end
}

func lastOf(lines []chunk, n int) []chunk { return slices.Clone(lines[max(0, len(lines)-n):]) }

func (k *kept) read(show func([]chunk)) {
	from := bufio.NewReader(k.file)
	var part []chunk
	size := 0
	for {
		line, err := from.ReadString('\n')
		if err != nil {
			break
		}
		part = append(part, chunk{stream: Stream(line[0]), text: line[1 : len(line)-1]})
		if size += len(line); size > maxKept {
			show(part)
			part, size = nil, 0
		}
	}
	show(part)
}

func (k *kept) close() {
	if k.file == nil {
		return
	}
	k.file.Close()
	_ = os.Remove(k.file.Name())
	k.file = nil
}
