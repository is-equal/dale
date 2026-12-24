package process

import (
	"strings"
	"testing"
)

func TestBatchArgumentThatCannotBeKeptIsRefused(t *testing.T) {
	for _, arg := range []string{"a\nb", "a\rb", "a\x00b", strings.Repeat("a", 9000)} {
		if _, err := batchLine("cmd.exe", "x.cmd", []string{arg}); err == nil {
			t.Errorf("%.10q was not refused", arg)
		}
	}
}

func FuzzNoSignOfCmdIsOutsideTheQuotes(f *testing.F) {
	for _, arg := range []string{`"&calc.exe`, `%PATH%`, `a b\`, `\"|x`, "^<>", ""} {
		f.Add(arg)
	}
	f.Fuzz(func(t *testing.T, arg string) {
		line, err := batchLine("cmd.exe", "x.cmd", []string{arg})
		if err != nil {
			return
		}
		_, rest, _ := strings.Cut(line, `x.cmd"`)
		quoted := false
		for _, c := range strings.TrimSuffix(rest, `"`) {
			if c == '"' {
				quoted = !quoted
			}
			if !quoted && strings.ContainsRune("&|<>^()%!", c) {
				t.Fatalf("%q puts %q outside the quotes: %s", arg, c, rest)
			}
		}
		if quoted {
			t.Fatalf("%q leaves a quote open: %s", arg, rest)
		}
	})
}
