//go:build sitetest

package main

import (
	"time"

	"github.com/is-equal/dale/internal/sched"
)

// The examples of the site run tasks in parallel, also on a computer with less than one core.
func init() {
	newMachine = func(func() time.Time) sched.Machine {
		return sched.Fixed{Cores: 8, Total: 16 << 30, Free: 8 << 30}
	}
}
