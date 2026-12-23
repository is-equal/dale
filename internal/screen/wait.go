package screen

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/is-equal/dale/internal/sched"
)

const elsewhereText = "in another terminal"

// waitText says what a task waits for. named puts the task in front, for a call with more tasks.
func waitText(t Task, now time.Time, named bool) string {
	if t.Wait.Reason.Kind == sched.WaitFirstRun && t.Wait.Lock.Name == "" {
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

func reasonText(r sched.Reason) string {
	switch r.Kind {
	case sched.WaitMemory:
		parts := []string{"needs about " + bytesText(r.Needed), bytesText(r.Free) + " free"}
		return withParts("waiting for memory", append(parts, holderParts(r.Holder, bytesText(r.Holder.Memory))...))
	case sched.WaitPressure:
		parts := []string{"the system has little left"}
		return withParts("waiting for memory", append(parts, holderParts(r.Holder, bytesText(r.Holder.Memory))...))
	case sched.WaitCPU:
		return withParts("waiting for cpu", holderParts(r.Holder, number(r.Holder.CPU)+" of "+number(r.Cores)+" cores"))
	case sched.WaitTurn:
		return "waiting: " + r.Holder.Task + " goes first, because it waits longer"
	}
	return "waiting"
}

func holderParts(h sched.Holder, using string) []string {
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
	return fmt.Sprintf("low memory: %s needs about %s, %s free, and dale leaves %s for other programs",
		t.Name, bytesText(t.Low.Needed), bytesText(t.Low.Free), bytesText(t.Low.Margin))
}

func withParts(text string, parts []string) string {
	if len(parts) == 0 {
		return text
	}
	return text + ": " + strings.Join(parts, ", ")
}

func bytesText(n int64) string {
	const mib, gib = 1 << 20, 1 << 30
	if n < gib {
		return fmt.Sprintf("%d MB", n/mib)
	}
	return number(float64(n)/gib) + " GB"
}

// number keeps one digit after the point only if it says something: 3.1, 4.
func number(f float64) string {
	return strconv.FormatFloat(math.Round(f*10)/10, 'f', -1, 64)
}
