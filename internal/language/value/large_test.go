package value

import (
	"strings"
	"testing"
)

func compiled(tb testing.TB, source, letters string) *Pattern {
	tb.Helper()
	p, err := CompilePattern(NewText(source), letters)
	if err != nil {
		tb.Fatal(err)
	}
	return p
}

// The text is in memory already, so its pieces need a fixed number of new pieces of memory and not some for each line.
func TestTheLinesOfALargeTextTakeTheirMemoryTogether(t *testing.T) {
	for name, text := range map[string]Value{
		"from outside": NewText(strings.Repeat("one line\n", 10000)),
		"a secret":     NewSecret("TOKEN", strings.Repeat("one line\n", 10000)),
	} {
		t.Run(name, func(t *testing.T) {
			if got := testing.AllocsPerRun(1, func() { Lines(text) }); got > 100 {
				t.Errorf("10,000 lines take %v pieces of memory", got)
			}
		})
	}
}

// A text can give millions of items of one letter, as with extract /./g.
func BenchmarkLargeText(b *testing.B) {
	line := "info: the cart was opened, by ação......\n"
	for name, one := range map[string]struct {
		text string
		do   func(text Value) (Value, error)
	}{
		"lines":                 {line, func(text Value) (Value, error) { return Lines(text), nil }},
		"lines of one letter":   {"x\n", func(text Value) (Value, error) { return Lines(text), nil }},
		"extract":               {line, func(text Value) (Value, error) { return Extract(text, compiled(b, "cart [a-z]+", "g")) }},
		"extract of one letter": {"x\n", func(text Value) (Value, error) { return Extract(text, compiled(b, "x", "g")) }},
	} {
		b.Run(name, func(b *testing.B) {
			text := NewText(strings.Repeat(one.text, 1<<20/len(one.text)))
			b.SetBytes(1 << 20)
			b.ReportAllocs()
			for b.Loop() {
				if _, err := one.do(text); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}
