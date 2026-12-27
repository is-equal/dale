package terminal

import (
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/charmbracelet/x/ansi"
)

func TestSecretIsHiddenWhereverTheProgramCutsIt(t *testing.T) {
	const text = "url https://s3cret-tok3n@git, s3cret, s3cret-tok3n\n"
	for cut := range len(text) {
		r := startPlain("push")
		r.Hide("s3cret-tok3n")
		o := r.Program(Program{Task: "push", Name: outside("git"), Kind: Named})
		o.Write(Stdout, []byte(text[:cut]))
		o.Write(Stdout, []byte(text[cut:]))
		o.Close(true)
		r.Close()
		expectInOrder(t, r.out.String(), "url https://***@git, s3cret, ***")
		expectInOrder(t, r.err.String(), "url https://***@git, s3cret, ***")
	}
}

func TestSecretWithCodesInsideIsHiddenWhereverTheProgramCutsIt(t *testing.T) {
	const text = "a SECRET\x1b[KVALUE b \x1b[1mSEC\x1b[31mRETVALUE\x1b[m c\n"
	for cut := range len(text) {
		r := startPlain("push")
		r.Hide("SECRETVALUE")
		o := r.Program(Program{Task: "push", Name: outside("git"), Kind: Named})
		o.Write(Stdout, []byte(text[:cut]))
		o.Write(Stdout, []byte(text[cut:]))
		o.Close(true)
		r.Close()
		expectInOrder(t, ansi.Strip(r.out.String()), "a *** b *** c")
		expectNone(t, r.out.String()+r.err.String(), "SEC", "VALUE")
	}
}

func TestSecretWithASignInsideIsHiddenInTheOutputOfAProgram(t *testing.T) {
	for _, sign := range []string{"\x9b", "\u009b", "\x1b", "\u202e", "\u200b", "\a", "\x00"} {
		text := "é \x1b[1mbold\x1b[m Zq7x" + sign + "Kp2wVn9mRt4y end"
		for cut := range len(text) {
			r := startPlain("push")
			r.Hide("Zq7xKp2wVn9mRt4y")
			o := r.Program(Program{Task: "push", Name: outside("git"), Kind: Named})
			o.Write(Stdout, []byte(text[:cut]))
			o.Write(Stdout, []byte(text[cut:]+"\n"+text))
			o.Close(true)
			r.Close()
			expectInOrder(t, r.out.String(), "é \x1b[1mbold\x1b[m *** end", "*** end")
			expectNone(t, r.out.String()+r.err.String(), "Zq7x", "p2wVn")
		}
	}
}

func TestSecretWithASignInALineWithoutAnEndIsHidden(t *testing.T) {
	for _, start := range []string{"Zq7x\x9b", "Zq7x\x9bK", "Zq7x\x9bKp2w"} {
		r := startPlain("push")
		r.Hide("Zq7xKp2wVn9mRt4y")
		o := r.Program(Program{Task: "push", Name: outside("cat"), Kind: Named})
		o.Write(Stdout, []byte(strings.Repeat("x", maxPartial-5)+start))
		o.Write(Stdout, []byte(strings.TrimPrefix("Zq7x\x9bKp2wVn9mRt4y\n", start)))
		o.Close(false)
		expectNone(t, r.out.String(), "Zq7x", "Vn9m")
	}
}

func TestUnfinishedSecretWithASignNeverShowsInTheLiveArea(t *testing.T) {
	r := startLive(t, 80, "push")
	r.Hide("Zq7xKp2wVn9mRt4y")
	r.Update(running("push", Named))
	o := r.Program(Program{Task: "push", Name: outside("git"), Kind: Named})
	o.Write(Stdout, []byte("token Zq7x\x9bKp2wVn9m"))
	expectInOrder(t, r.after(time.Second), "push | token")
	expectNone(t, r.term.bytes(), "Zq7x", "p2wVn")
}

func TestEachLineOfASecretIsHidden(t *testing.T) {
	r := startPlain("push")
	r.Hide("BEGIN KEY\nMIIEvQ==\nEND KEY\n")
	o := r.Program(Program{Task: "push", Name: outside("cat"), Kind: Named})
	o.Write(Stdout, []byte("BEGIN KEY\r\nMIIEvQ==\r\nEND KEY"))
	o.Close(true)
	r.PrintText(Stdout, "", outside("key MIIEvQ=="))
	r.Error(outside(`error: key is "BEGIN KEY\nMIIEvQ==\nEND KEY"`))
	r.Close()
	expectNone(t, r.out.String()+r.err.String(), "KEY", "MII")
}

func TestSecretInALineWithoutAnEndIsHidden(t *testing.T) {
	r := startPlain("push")
	r.Hide("SECRETVALUE")
	o := r.Program(Program{Task: "push", Name: outside("cat"), Kind: Named})
	o.Write(Stdout, []byte(strings.Repeat("x", maxPartial-5)+"SECRET\x1b["))
	o.Write(Stdout, []byte("KVALUE\n"))
	o.Close(false)
	expectNone(t, r.out.String(), "SECRET", "VALUE")
}

func TestUnfinishedSecretNeverShowsInTheLiveArea(t *testing.T) {
	r := startLive(t, 80, "push")
	r.Hide("s3cret-tok3n")
	r.Update(running("push", Named))
	o := r.Program(Program{Task: "push", Name: outside("git"), Kind: Named})
	o.Write(Stdout, []byte("token s3cret-tok"))
	expectInOrder(t, r.after(time.Second), "push | token")
	expectNone(t, r.term.bytes(), "s3cret")
}

func TestMaskHidesOverlappingSecretsAndEachLineOfAnySize(t *testing.T) {
	for _, c := range []struct{ secret, text, want string }{
		{"abcdef\ndefghi", "xabcdefghiy abcde", "x***y abcde"},
		{"dev\n\n  \nab", "dev abc, d", "*** ***c, d"},
		{"*", "a*b ***", "a***b ***"},
		{"ab\nabcd\nabcdefg", "abcdef abcdefg", "***ef ***"},
	} {
		s := &secrets{}
		s.add([]string{c.secret})
		if got := s.maskOutside(c.text); got != c.want {
			t.Errorf("%q gives %q, want %q", c.text, got, c.want)
		}
	}
}

func TestMessagesOfDaleHideSecrets(t *testing.T) {
	r := startPlain("push")
	r.Hide("s3cret-tok3n")
	r.Note(outside("note s3cret-tok3n"))
	r.Error(outside("error: s3cret-tok3n"))
	r.PrintText(Stdout, "", outside("s3cret-\x1b[2Ktok3n"))
	r.Update(Task{Name: "push", Params: []Param{{"token", valued("s3cret-tok3n")}}, State: Done})
	r.Close()
	expectNone(t, r.out.String()+r.err.String(), "tok3n")
}

func TestAValueWithASecretAndASignInsideIsMaskedAndOnlyAnotherOneShowsItsSigns(t *testing.T) {
	s := &secrets{}
	s.add([]string{"s3cret-tok3n", "own\u202esign"})
	for value, want := range map[string]string{
		"s3cret\u202e-tok3n": `***`, "s3cret-\x9btok3n": `***`, "s3cret\x9b31m-tok3n": `***`, "s3cret\a-tok3n": `***`,
		"s3cret\u009b31m-tok3n": `***`, "own\u202esign": `***`, "o\awn\u202esign": `***`,
		`"s3cret\u202e-tok3n"`: `"***"`,
		"prod\u202e\x9b31m\a":  `"prod\u202e\x9b31m\a"`, `C:\build\app`: `C:\build\app`,
	} {
		if got := string(s.show(valued(value))); got != want {
			t.Errorf("%q gives %s, want %s", value, got, want)
		}
	}
}

func TestLineKeepsColorsAndDropsCodesThatMoveTheCursor(t *testing.T) {
	for text, want := range map[string]string{
		"10%\r50%\r100%":                  "10%\r50%\r100%",
		"\x1b[31mred":                     "\x1b[31mred\x1b[m",
		"a\x1b[2J\x1b[3A\x1b[Kb\x07\x08":  "ab",
		"title\x1b]0;x\x07 end":           "title end",
		"latin \xe9":                      "latin \uFFFD",
		"open \x1b]8;;https://a.b no end": "open ",
	} {
		if got := cleanLine(outside(text)).Raw(); got != want {
			t.Errorf("%q gives %q, want %q", text, got, want)
		}
	}
}

func FuzzLineHasNoCodeThatMovesTheCursor(f *testing.F) {
	for _, seed := range []string{"a\x1b[2Jb", "\x1b[\x1b[31m", "\x9b1A", "\x1b]8;;\x1b[2J\x07", "\x1bP\x1b[3m", "漢\r\xff"} {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, text string) {
		line := cleanLine(outside(strings.ReplaceAll(text, "\n", ""))).Raw()
		if !utf8.ValidString(line) {
			t.Fatalf("%q is not UTF-8", line)
		}
		var state byte
		for rest := line; len(rest) > 0; {
			seq, _, n, next := ansi.DecodeSequence(rest, state, nil)
			rest, state = rest[n:], next
			if seq != "\t" && seq != "\r" && hasControl(seq) && !colorCode.MatchString(seq) && !linkCode.MatchString(seq) {
				t.Fatalf("%q keeps the code %q", text, seq)
			}
		}
	})
}

// through gives what appears of the output of a program that writes it in parts of this size.
func through(secret, text string, size int) string {
	r := startPlain()
	r.Hide(secret)
	o := r.Program(Program{Name: outside("cat"), Kind: Serving, Label: "cat"})
	for rest := []byte(text); len(rest) > 0; {
		n := min(size, len(rest))
		o.Write(Stdout, rest[:n])
		rest = rest[n:]
	}
	o.Close(false)
	var seen strings.Builder
	for line := range strings.Lines(r.out.String()) {
		_, line, _ = strings.Cut(line, " | ")
		seen.WriteString(ansi.Strip(line))
	}
	return seen.String()
}

func TestOnlyACutLineHidesTheStartOfASecretAtItsEnd(t *testing.T) {
	for _, c := range []struct {
		text  string
		isCut bool
		want  string
	}{
		{"it is s3cr", true, "it is ***\n"},
		{"it is s3cr\r", true, "it is ***\n"},
		{"it is s3\x1b[31mcr", true, "it is ***\n"},
		{"s3cr3t-t0ken and s3cr", true, "*** and ***\n"},
		{"it is s3cr3t-t0ken", true, "it is ***\n"},
		{"42 passed", true, "42 passed\n"},
		{"Downloading", true, "Downloading\n"},
		{"s3cr\n", true, "s3cr\n"},
		{"it has 5 items", false, "it has 5 items\n"},
	} {
		r := startPlain()
		r.Hide("s3cr3t-t0ken")
		o := r.Program(Program{Task: "a", Name: outside("act"), Kind: Hidden})
		o.Write(Stdout, []byte(c.text))
		if c.isCut {
			o.Cut()
		}
		o.Close(true)
		if got := ansi.Strip(r.out.String()); strings.ReplaceAll(got, "\r", "") != c.want {
			t.Errorf("%q, cut %t, gives %q, want %q", c.text, c.isCut, got, c.want)
		}
	}
}

func FuzzSecretNeverPasses(f *testing.F) {
	f.Add("token abcabcd end", "abcd", uint8(3))
	f.Add("aaaaaaa", "aaaa", uint8(1))
	f.Add("ab\x1b[Kcd\x1b[1mab\x1b[mcd", "abcd", uint8(4))
	f.Add("token= 000 end", " 000", uint8(4))
	f.Add("a\x1b[31m1\x1b[m \x9b1m1 \\x1b[1m", "1", uint8(2))
	f.Add("10%\r20%\r1\r0%", "10", uint8(5))
	f.Add("a\"b \\\" \\u202e", "\"\n\\", uint8(1))
	f.Fuzz(func(t *testing.T, text, secret string, size uint8) {
		var parts []string
		for line := range strings.SplitSeq(secret, "\n") {
			if line = strings.TrimSpace(line); line != "" && !strings.Contains(line, "*") {
				parts = append(parts, line)
			}
		}
		// The rule of a JSON object or list has its own test.
		if len(parts) == 0 || strings.ContainsAny(secret, "{[") {
			return
		}
		seen := through(secret, text, int(size)+1)
		for _, part := range parts {
			if strings.Contains(seen, part) && !strings.ContainsFunc(part, isSign) {
				t.Fatalf("%q with the secret %q gives %q", text, secret, seen)
			}
		}
	})
}
