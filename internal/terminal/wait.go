package terminal

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/is-equal/dale/internal/engine/schedule"
)

const (
	elsewhereText = "in another terminal"

	mib = 1 << 20
	gib = 1 << 30
)

// waitText says what a task waits for. named puts the task in front, for a call with more tasks.
func waitText(t Task, now time.Time, named bool) string {
	if t.Wait.Reason.Kind == schedule.WaitFirstRun && t.Wait.Lock.Name == "" {
		return "waiting: first run of " + t.Name + ", starting a few at a time"
	}
	text := reasonText(t.Wait.Reason)
	if t.Wait.Lock.Name != "" {
		text = lockText(t.Wait.Lock, now.Sub(t.Wait.Since))
	}
	if named {
		return t.Name + " " + text
	}
	return text
}

func lockText(l LockWait, waited time.Duration) string {
	var parts []string
	if l.Holder != "" {
		parts = append(parts, l.Holder+" is using it")
	}
	if waited >= time.Second {
		parts = append(parts, elapsed(waited))
	}
	if l.Elsewhere {
		parts = append(parts, elsewhereText)
	}
	return withParts("waiting for lock "+l.Name, parts)
}

func reasonText(r schedule.Reason) string {
	switch r.Kind {
	case schedule.WaitMemory:
		taken := memoryUp(r.Kept) + " for the system"
		if r.Missing > 0 {
			taken += ", " + memoryUp(r.Missing) + " for running tasks"
		}
		parts := []string{"needs " + memoryUp(r.Needed), memoryDown(r.Free) + " free (" + taken + ")"}
		return withParts("waiting for memory", append(parts, elsewhereParts(r.Holder, bytesText(r.Holder.Memory))...))
	case schedule.WaitPressure:
		parts := []string{"the system has little left"}
		return withParts("waiting for memory", append(parts, holderParts(r.Holder, bytesText(r.Holder.Memory))...))
	case schedule.WaitCPU:
		if r.Cores == 0 { // no measure decides, only the number of tasks
			return "waiting for cpu: dale runs one task for each core"
		}
		parts := []string{"needs " + number(up(r.CPU)) + " of " + number(down(r.Cores)) + " cores", number(up(r.Busy)) + " are taken"}
		return withParts("waiting for cpu", append(parts, elsewhereParts(r.Holder, number(r.Holder.CPU))...))
	case schedule.WaitTurn:
		return "waiting: " + r.Holder.Task + " goes first, because it waits longer"
	}
	return "waiting"
}

// elsewhereParts leaves out a task of this dale, because the screen already shows what runs here.
func elsewhereParts(h schedule.Holder, using string) []string {
	if !h.Elsewhere {
		return nil
	}
	return holderParts(h, using)
}

func holderParts(h schedule.Holder, using string) []string {
	if h.Task == "" {
		return nil
	}
	parts := []string{h.Task + " is using " + using}
	if h.Elsewhere {
		parts = append(parts, elsewhereText)
	}
	return parts
}

func lowMemoryText(t Task) string {
	return fmt.Sprintf("low memory: %s starts anyway, needs about %s, %s free; if it gets slow, close other programs",
		t.Name, memoryUp(t.Low.Needed), memoryDown(t.Low.Free))
}

func withParts(text string, parts []string) string {
	if len(parts) == 0 {
		return text
	}
	return text + ": " + strings.Join(parts, ", ")
}

// up and down keep one digit after the point. What a task needs goes up and what is free goes down, so
// the numbers that a person adds never say that a waiting task fits.
func up(f float64) float64   { return math.Ceil(f*10-1e-6) / 10 }
func down(f float64) float64 { return math.Floor(f*10+1e-6) / 10 }

func memoryUp(n int64) string {
	if n < gib {
		return fmt.Sprintf("%d MB", (n+mib-1)/mib)
	}
	return number(up(float64(n)/gib)) + " GB"
}

func memoryDown(n int64) string {
	if n < gib {
		return fmt.Sprintf("%d MB", n/mib)
	}
	return number(down(float64(n)/gib)) + " GB"
}

func bytesText(n int64) string {
	if n < gib {
		return fmt.Sprintf("%d MB", n/mib)
	}
	return number(float64(n)/gib) + " GB"
}

// number keeps one digit after the point only if it says something: 3.1, 4.
func number(f float64) string {
	return strconv.FormatFloat(math.Round(f*10)/10, 'f', -1, 64)
}
