//go:build docstest

package main

import (
	"time"

	"github.com/is-equal/dale/internal/engine/schedule"
)

// The examples of the website run tasks in parallel, also on a computer with less than one core.
func init() {
	newMachine = func(func() time.Time) schedule.Machine {
		return schedule.Fixed{Cores: 8, Total: 16 << 30, Free: 8 << 30}
	}
}
