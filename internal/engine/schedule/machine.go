package schedule

import "time"

// Machine reads the computer. A reader keeps samples, so use the same one for all reads.
// With an error, the time and the cores of the snapshot are still right.
type Machine interface{ Read() (Snapshot, error) }

// Fixed is a computer that a test chooses, so that its result does not depend on the real one.
type Fixed Snapshot

func (f Fixed) Read() (Snapshot, error) {
	m := Snapshot(f)
	m.Now = time.Now()
	return m, nil
}

// recent stays true until calm has passed since the last alarm.
type recent struct{ last time.Time }

const calm = 10 * time.Second

func (r *recent) seen(now time.Time, alarm bool) bool {
	if alarm {
		r.last = now
	}
	return !r.last.IsZero() && now.Sub(r.last) < calm
}
