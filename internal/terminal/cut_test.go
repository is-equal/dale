package terminal

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
)

// Another end than this one shows a line that is too long, or loses the mark of the cut.
func FuzzACutThatReadsOnlyTheStartGivesTheSameText(f *testing.F) {
	for _, unit := range []string{"a", "ção ", "日本", "👩‍👧", "e\u0301", "\xff", "\u009d", "\x9b1", "\x1b[31mred\x1b[0m ", "\u200b"} {
		for _, width := range []uint16{0, 1, maxReason, 2000} {
			f.Add("a", unit, uint16(500), width)
		}
	}
	l := newLook(&secrets{}, false, false, 80)
	f.Fuzz(func(t *testing.T, before, unit string, count, width uint16) {
		text := before + strings.Repeat(unit, int(count%5000))
		if len(text) > 1<<16 {
			return
		}
		if !strings.Contains(text, "\x1b") {
			text = plainText(text) // as show does with each value
		}
		if got, want := string(l.cut(shown(text), int(width))), ansi.Truncate(text, int(width), "…"); got != want {
			t.Errorf("%q %d times, cut at %d, gives %q, want %q", unit, count, width, got, want)
		}
	})
}

func BenchmarkACutOfALargeValue(b *testing.B) {
	l := newLook(&secrets{}, false, false, 80)
	text := shown(strings.Repeat("a", 1<<20))
	for b.Loop() {
		l.cut(text, maxReason)
	}
}
