package sched

import "time"

// Machine reads the computer. A reader keeps samples, so use the same one for all reads.
// With an error, the time and the cores of the snapshot are still right.
type Machine interface{ Read() (Snapshot, error) }

// recent stays true until calm has passed since the last alarm.
type recent struct{ last time.Time }

const calm = 10 * time.Second

func (r *recent) seen(now time.Time, alarm bool) bool {
	if alarm {
		r.last = now
	}
	return !r.last.IsZero() && now.Sub(r.last) < calm
}
