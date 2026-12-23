package sched

import (
	"encoding/binary"
	"fmt"
	"os"
	"runtime"
	"time"

	"golang.org/x/sys/unix"
)

type darwinMachine struct {
	now      func() time.Time
	pressure recent
}

func NewMachine(now func() time.Time) Machine { return &darwinMachine{now: now} }

// Read leaves BusyCPU at 0, because macOS gives the CPU of the machine only through cgo.
func (d *darwinMachine) Read() (Snapshot, error) {
	total, err := unix.SysctlUint64("hw.memsize")
	if err != nil {
		return Snapshot{}, fmt.Errorf("read hw.memsize: %w", err)
	}
	// Free pages alone look like a full computer: the system can drop file and purgeable pages.
	var pages uint64
	for _, name := range []string{"vm.page_free_count", "vm.page_pageable_external_count", "vm.page_purgeable_count"} {
		n, err := counter(name)
		if err != nil {
			return Snapshot{}, err
		}
		pages += n
	}
	level, err := unix.SysctlUint32("kern.memorystatus_vm_pressure_level")
	if err != nil {
		return Snapshot{}, fmt.Errorf("read the memory pressure: %w", err)
	}
	now := d.now()
	return Snapshot{
		Now:      now,
		Total:    int64(total),
		Free:     int64(min(pages*uint64(os.Getpagesize()), total)),
		Cores:    float64(runtime.NumCPU()),
		Pressure: d.pressure.seen(now, level != 1), // 1 is normal
	}, nil
}

// counter reads a number of 4 or 8 bytes: the page counts do not all have one size.
func counter(name string) (uint64, error) {
	raw, err := unix.SysctlRaw(name)
	switch {
	case err != nil:
		return 0, fmt.Errorf("read %s: %w", name, err)
	case len(raw) == 4:
		return uint64(binary.LittleEndian.Uint32(raw)), nil
	case len(raw) == 8:
		return binary.LittleEndian.Uint64(raw), nil
	}
	return 0, fmt.Errorf("read %s: %d bytes", name, len(raw))
}
