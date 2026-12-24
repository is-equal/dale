//go:build !docstest

package main

import (
	"time"

	"github.com/is-equal/dale/internal/engine/schedule"
)

func newMachine(now func() time.Time) schedule.Machine { return schedule.NewMachine(now) }
