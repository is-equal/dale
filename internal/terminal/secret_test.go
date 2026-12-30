package terminal

import (
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math/rand/v2"
	"net/url"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/is-equal/dale/internal/diagnostic"
	"github.com/is-equal/dale/internal/engine/schedule"
	"github.com/is-equal/dale/internal/language/jsondoc"
)

// outside and valued are for the tests whose rule is not about the origin of a text.
func outside(text string) diagnostic.Text { return diagnostic.Outside(text) }

func valued(text string) diagnostic.Text { return diagnostic.Value(text) }

// everyWord makes a screen write each kind of its texts, with one value from outside in all of them.
func everyWord(t *testing.T, start func(tasks ...string) (Screen, func() string), hide func(Screen), value string) string {
	from := diagnostic.Outside(value)
	mark := diagnostic.FromFile("${PIN}")
	names := []string{"deploy", "deploy-2", "wait1", "e2e"}
	r, seen := start(names...)
	hide(r)

	one := running(names[0], Direct)
	one.Title = diagnostic.FromFile(names[0])
	one.Item = Item{Text: diagnostic.Value(value), Number: 1, Total: 12}
	r.Update(one)
	r.PrintText(Stdout, "", diagnostic.Say("v=<mark> <value> *", mark, from))
	r.NoFiles("", diagnostic.Say("src/<value>", from))

	two := parallel(running(names[1], Named))
	two.Title = diagnostic.Say("deploy env=<value> (2)", diagnostic.Value(value))
	r.Update(two)
	o := r.Program(Program{Task: names[1], Name: diagnostic.FromFile("one.sh"), Kind: Named})
	o.Write(Stdout, []byte(value+"\n"))
	o.Close(true)
	place := diagnostic.Place{File: "tasks.dale", Line: 12, Column: 3, Width: 3}
	failed := diagnostic.Make(diagnostic.CommandFailed, place, from, diagnostic.Count(1)).
		WithCause(diagnostic.Say("<mark> is <value>\ncalled from <task>, at tasks.dale:1:11", mark, diagnostic.Quote(value), diagnostic.FromFile("e2e"))).
		WithQuestion(diagnostic.Say("Question: Sends <value>", from)).WithNext(diagnostic.Say("run \"dale <task>\"", diagnostic.FromFile("e2e")))
	source := diagnostic.Source{Text: strings.Repeat("\n", 11) + "  run ./one.sh 1 e } *", Hide: func(d diagnostic.Problem) diagnostic.Problem { return d }}
	r.TaskError(names[1], source.Show(failed))
	two.State, two.End = Failed, noon.Add(time.Second)
	r.Update(two)

	three := Task{Name: names[2], Title: diagnostic.FromFile(names[2]), Parallel: true, OthersContinue: true}
	three.Wait = Wait{Since: noon, Reason: schedule.Reason{Kind: schedule.WaitCPU, CPU: 1, Busy: 7, Cores: 8}}
	r.Update(three)
	three.Wait, three.State, three.Start = Wait{}, Running, noon
	three.Low = schedule.Reason{Kind: schedule.LowMemory, Needed: 9 << 30, Free: 4 << 30}
	three.Step = Step{Kind: Named, Start: noon, FailedTries: 3, LastTry: Failure{Command: from, Reason: diagnostic.Say("exit code <code>", diagnostic.Count(1))}}
	r.Update(three)
	three.State, three.End, three.Waited, three.WaitedFor = Done, noon.Add(2*time.Second), 11*time.Second, diagnostic.Say("memory")
	three.Params = []Param{{"tag", diagnostic.Value(value)}, {"key", mark}}
	three.Ignored = []Failure{three.Step.LastTry}
	three.SkippedSteps.Add("PIN", diagnostic.Say("x<value>", from), diagnostic.FromFile("main"))
	r.Update(three)
	r.Note(diagnostic.Say("1 warning, <value>", from))
	r.Error(diagnostic.New(diagnostic.SystemRefused, place, value, "read", "x").WithCause(diagnostic.Reason(syscall.EACCES)).Shown())
	r.Update(Task{Name: names[3], Title: diagnostic.FromFile(names[3]), State: Skipped})
	r.Close()
	return seen()
}

func plainScreen(tasks ...string) (Screen, func() string) {
	r := startPlain(tasks...)
	return r, func() string { return "stdout:\n" + r.out.String() + "stderr:\n" + r.err.String() }
}

func liveScreen(t *testing.T) func(...string) (Screen, func() string) {
	return func(tasks ...string) (Screen, func() string) {
		r := startLive(t, 100, tasks...)
		r.clock.pass(time.Second)
		return r, func() string { return r.term.bytes() }
	}
}

// The value of one run is the secret, and the one of the other is *** itself. If the rest is the same, dale changed
// none of its own words.
func FuzzNoWordOfDaleChangesWithASecret(f *testing.F) {
	for _, seed := range []string{"1", "e", "}", "*", "2", "12", "dep", "${P", ":", `"`, `\`, "n", "\\n", "err", "-", "m", "[31", "8;", "…", "é", "**", "|"} {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, secret string) {
		s := &secrets{}
		s.add([]string{secret})
		// Only a value that is one piece by itself becomes one ***.
		if len([]rune(secret)) > 3 || s.maskOutside(secret) != maskText || strings.TrimSpace(secret) != secret || strings.ContainsFunc(secret, isSign) {
			return
		}
		for name, start := range map[string]func(...string) (Screen, func() string){
			"plain": plainScreen, "live": liveScreen(t),
		} {
			got := everyWord(t, start, func(r Screen) { r.Hide(secret) }, secret)
			want := everyWord(t, start, func(Screen) {}, maskText)
			if got != want {
				t.Fatalf("%s: with the secret %q there is\n%s\nand without it\n%s", name, secret, got, want)
			}
		}
	})
}

// Only the value is hidden, because a person sees which word of dale is missing.
func TestASecretThatIsOnlyInPartAValueIsHiddenInTheValue(t *testing.T) {
	for _, c := range []struct {
		secret, want string
		text         diagnostic.Text
	}{
		{"Bearer abcd", "Bearer ***", diagnostic.Say("Bearer <value>", outside("abcd"))},
		{"abcd: end", "***: end", diagnostic.Say("<value>: end", outside("abcd"))},
		{"first second", "act *** ***", diagnostic.Say("act <one> <other>", outside("first"), outside("second"))},
		{"code 1", "exit code 1", diagnostic.Say("exit code <code>", diagnostic.Count(1))},
	} {
		r := startPlain("a")
		r.Hide(c.secret)
		r.Note(c.text)
		r.PrintText(Stderr, "", c.text)
		if got := r.err.String(); got != c.want+"\n"+c.want+"\n" {
			t.Errorf("the secret %q gives %q, want %q twice", c.secret, got, c.want)
		}
	}
}

// A task can keep the code of a color in a name and write "${red}text".
func TestTheCodeOfAValueColorsTheTextOfTheFileThatFollows(t *testing.T) {
	for _, c := range []struct{ code, want string }{
		{"\x1b[31m", "\x1b[31mstep 1\x1b[m\n"},
		{"\x1b[2J", "step 1\n"},
	} {
		r := startPlain("a")
		r.Hide("1")
		r.PrintText(Stdout, "", diagnostic.Say("<code>step 1", outside(c.code)))
		if got := r.out.String(); got != c.want {
			t.Errorf("%q gives %q, want %q", c.code, got, c.want)
		}
	}
}

func TestAnOutputHidesEachPieceOfAnySize(t *testing.T) {
	for _, c := range []struct{ secret, text, want string }{
		{"1", "10 of 21\n", "***0 of 2***\n"},
		{"}", "braces { }\n", "braces { ***\n"},
		{"*", "a * b ** c\n", "a *** b *** c\n"},
		{`{"port":80,"on":true,"key":"va\u006cue"}`, `{"port":80,"on":true,"key":"value","raw":"va\u006cue"}` + "\n", `{"port":***,"on":true,"key":"***","raw":"***"}` + "\n"},
		{"1", "\x1b[31mred 1\x1b[m \x1b]8;;http://a/1\x1b\\link\x1b]8;;\x1b\\\n", "red *** link\n"},
	} {
		if got := through(c.secret, c.text, 7); got != c.want {
			t.Errorf("the secret %q gives %q, want %q", c.secret, got, c.want)
		}
	}
}

func TestACodeKeepsItsNumbersAndALinkHidesItsAddress(t *testing.T) {
	s := &secrets{}
	s.add([]string{"1\n8\n;"})
	const color, link = "\x1b[31;1m", "\x1b]8;;http://a/"
	if got, want := s.maskOutside(color+"1"+link+"1;\x1b\\"), color+maskText+link+maskText+"\x1b\\"; got != want {
		t.Errorf("there is %q, want %q", got, want)
	}
}

// Each line came from the program that it names, which got the secret in its environment. No two of them escape the
// same signs.
func TestASecretIsHiddenInTheEscapesOfARealProgram(t *testing.T) {
	const secret = `Tr0ub4$or&3@hq*x~Z! k/R+9="a'b\c<é>`
	for program, written := range map[string]string{
		"curl --data-urlencode":       `Tr0ub4%24or%263%40hq%2ax~Z%21+k%2fR%2b9%3d%22a%27b%5cc%3c%c3%a9%3e`,
		"QueryEscape of Go":           `Tr0ub4%24or%263%40hq%2Ax~Z%21+k%2FR%2B9%3D%22a%27b%5Cc%3C%C3%A9%3E`,
		"PathEscape of Go":            `Tr0ub4$or&3@hq%2Ax~Z%21%20k%2FR+9=%22a%27b%5Cc%3C%C3%A9%3E`,
		"UserPassword of Go":          `Tr0ub4$or&3%40hq%2Ax~Z%21%20k%2FR+9=%22a%27b%5Cc%3C%C3%A9%3E`,
		"the fragment of a URL of Go": `Tr0ub4$or&3@hq*x~Z!%20k/R+9=%22a%27b%5Cc%3C%C3%A9%3E`,
		"JSON of Go":                  `Tr0ub4$or\u00263@hq*x~Z! k/R+9=\"a'b\\c\u003cé\u003e`,
		"html/template of Go":         `Tr0ub4$or&amp;3@hq*x~Z! k/R&#43;9=&#34;a&#39;b\c&lt;é&gt;`,
		"html/template, in a tag":     `Tr0ub4$or&amp;3@hq*x~Z!&#32;k/R&#43;9&#61;&#34;a&#39;b\c&lt;é&gt;`,
		"html/template, in a script":  `Tr0ub4$or\u00263@hq*x~Z! k\/R\u002b9=\u0022a\u0027b\\c\u003cé\u003e`,
		"encodeURIComponent of Node":  `Tr0ub4%24or%263%40hq*x~Z!%20k%2FR%2B9%3D%22a'b%5Cc%3C%C3%A9%3E`,
		"encodeURI of Node":           `Tr0ub4$or&3@hq*x~Z!%20k/R+9=%22a'b%5Cc%3C%C3%A9%3E`,
		"URLSearchParams of Node":     `Tr0ub4%24or%263%40hq*x%7EZ%21+k%2FR%2B9%3D%22a%27b%5Cc%3C%C3%A9%3E`,
		"the password of a Node URL":  `Tr0ub4$or&3%40hq*x~Z!%20k%2FR+9%3D%22a'b%5Cc%3C%C3%A9%3E`,
		"json of Python":              `Tr0ub4$or&3@hq*x~Z! k/R+9=\"a'b\\c<\u00e9>`,
		"html of Python":              `Tr0ub4$or&amp;3@hq*x~Z! k/R+9=&quot;a&#x27;b\c&lt;é&gt;`,
		"saxutils of Python":          `Tr0ub4$or&amp;3@hq*x~Z! k/R+9="a'b\c&lt;é&gt;`,
		"@html of jq":                 `Tr0ub4$or&amp;3@hq*x~Z! k/R+9=&quot;a&apos;b\c&lt;é&gt;`,
		"a URL of Go in a JSON of Go": `Tr0ub4$or\u00263%40hq%2Ax~Z%21%20k%2FR+9=%22a%27b%5Cc%3C%C3%A9%3E`,
		"a JSON inside a JSON":        `Tr0ub4$or&3@hq*x~Z! k/R+9=\\\"a'b\\\\c<é>`,
		"a query inside a URL":        `Tr0ub4%2524or%25263%2540hq%252Ax~Z%2521%2Bk%252FR%252B9%253D%2522a%2527b%255Cc%253C%25C3%25A9%253E`,
	} {
		document, _ := json.Marshal([]string{secret})
		for _, value := range []string{secret, string(document)} {
			for _, size := range []int{1, 1000} {
				if got := through(value, "a "+written+" b\n", size); got != "a *** b\n" {
					t.Errorf("%s gives %q", program, got)
				}
			}
		}
	}
}

// A dale inside a task writes a value in this form, and %q of Go does too. The escapes of a JSON have no \a and no \x1b.
func TestASecretWithAQuoteAndASignIsHiddenInTheQuotesOfAProgram(t *testing.T) {
	for _, secret := range []string{"s3\"cr\aet", "s3\\cr\x1b[31met", "s3\"cr\x9bet"} {
		if got := through(secret, "v is "+strconv.Quote(secret)+"\n", 1000); got != "v is \"***\"\n" {
			t.Errorf("the secret %q gives %q", secret, got)
		}
	}
}

// A program that writes to the terminal keeps its colors, and a message has none.
func TestAMessageShowsNoCodeOfASecret(t *testing.T) {
	const secret = "s3cr\x1b[31met"
	s := &secrets{}
	s.add([]string{secret})
	for want, text := range map[string]diagnostic.Text{
		`v is "k***k"`:         diagnostic.Say("v is <value>", diagnostic.Quote("k"+secret+"k")),
		`v is "***\x1b[31mk"`:  diagnostic.Say("v is <value>", diagnostic.Quote(secret+"\x1b[31mk")),
		`v is "k ***"`:         diagnostic.Say("v is <value>", valued("k "+secret)),
		`v is k***k, and more`: diagnostic.Say("v is <value>, and more", outside("k"+secret+"k")),
	} {
		if got := string(s.show(text)); got != want {
			t.Errorf("there is %s, want %s", got, want)
		}
	}
	if got := string(s.output("k" + secret + "k")); got != "k***\x1b[31mk\x1b[m" {
		t.Errorf("the output of a program gives %q", got)
	}
}

func TestAnEscapeThatDidNotEndShowsNoStartOfASecretInTheLiveArea(t *testing.T) {
	s := &secrets{}
	s.add([]string{`s3cret/"é&x`})
	for _, whole := range []string{`s3cret%2F%22%C3%A9%26x`, `s3cret\/\"\u00e9\u0026x`, `s3cret&#47;&quot;&eacute;&amp;x`} {
		for size := 1; size < len(whole); size++ {
			if masked, _ := s.maskOpen("a " + whole[:size]); masked != "a " {
				t.Errorf("%q shows %q", whole[:size], masked)
			}
		}
	}
}

// inLines breaks a text as base64, openssl, xxd and the libraries of MIME do, each one with its own width.
func inLines(text string, width int) []string {
	var lines []string
	for part := range slices.Chunk([]byte(text), width) {
		lines = append(lines, string(part))
	}
	return lines
}

func TestASecretInBase64OrHexIsHiddenAtAnyWidthOfTheLines(t *testing.T) {
	const secret = "s3cret/+\"key\" 0f 9b ~ \u00e9 of-seventy-letters_that Never+Repeats:itself?"
	document, _ := json.Marshal(map[string]any{"port": 80, "key": secret})
	for _, before := range []string{"", "u", "u:", "user:"} {
		all := []byte(before + secret + " end")
		for name, c := range map[string]struct {
			text string
			bits int
		}{
			"base64": {base64.StdEncoding.EncodeToString(all), 6}, "base64 of a URL": {base64.URLEncoding.EncodeToString(all), 6},
			"hex": {hex.EncodeToString(all), 4}, "upper hex": {strings.ToUpper(hex.EncodeToString(all)), 4},
		} {
			first, last := (len(before)*8+c.bits-1)/c.bits, (len(before)+len(secret))*8/c.bits
			for width := 10; width < 200; width++ {
				lines := inLines(c.text, width)
				for _, value := range []string{secret, string(document), "first\n" + secret + "\nlast"} {
					seen := strings.Split(through(value, strings.Join(lines, "\n")+"\n", 1000), "\n")
					for i, line := range lines {
						// The letters of the secret that are in this line, if they have 4 bytes in each of their places.
						from, to := max(first-i*width, 0), min(last-i*width, len(line))
						if to-from < 10 {
							continue
						}
						if strings.Contains(seen[i], line[from:from+6]) || strings.Contains(seen[i], line[to-6:to]) {
							t.Fatalf("%s after %q, in lines of %d: %q shows %q", name, before, width, line, seen[i])
						}
					}
				}
			}
		}
	}
}

func TestASmallSecretInBase64OrHexIsHiddenOnlyAsAWholeWord(t *testing.T) {
	for _, c := range []struct{ secret, text, want string }{
		{"1", "MQ== MQ MQo= 31 MR", "*** *** *** *** MR"},
		{"1", "aMQ= 0031 a31b", "aMQ= 003*** a3***b"},
		{"key", "a2V5 6b6579 dTprZXk=", "*** *** dTprZXk="},
		{"keys", "dTprZXlz", "dT***"},
	} {
		if got := through(c.secret, c.text+"\n", 1000); got != c.want+"\n" {
			t.Errorf("the secret %q gives %q, want %q", c.secret, got, c.want)
		}
	}
}

// The first letter alone has no whole byte.
func TestAnEncodedSecretThatDidNotEndShowsAtMostItsFirstLetterInTheLiveArea(t *testing.T) {
	s := &secrets{}
	s.add([]string{"s3cret-tok3n"})
	for _, whole := range []string{"czNjcmV0LXRvazNu", "7333637265742d746f6b336e"} {
		for size := 1; size <= len(whole); size++ {
			if masked, _ := s.maskOpen("a " + whole[:size]); len(masked) > len("a *") && masked != "a ***" {
				t.Errorf("%q shows %q", whole[:size], masked)
			}
		}
	}
}

// Only what is secret goes away, and the codes stay.
func TestTheTextBesideAnEscapedSecretStays(t *testing.T) {
	for _, c := range []struct{ secret, line, want string }{
		{"a/b", `{"x":"\n\"a\/b\"\n"}`, `{"x":"\n\"***\"\n"}`},
		{"a/b", "q=%20a%2Fb%20&r=100%", "q=%20***%20&r=100%"},
		{"a/b", "\x1b[1m%20a%2F\x1b[2mb\x1b[m%20", "\x1b[1m%20***\x1b[2m\x1b[m%20"},
		{"/", "%2F%2f %20", "*** %20"},
		{"b c", "a+b+c+d", "a+***+d"},
	} {
		s := &secrets{}
		s.add([]string{c.secret})
		if got := s.maskOutside(c.line); got != c.want {
			t.Errorf("%q gives %q, want %q", c.line, got, c.want)
		}
	}
}

// formsOf writes a text in each form that dale promises to hide, with other code than dale.
func formsOf(text string) []string {
	quoted, _ := json.Marshal(text)
	query, raw := url.QueryEscape(text), []byte(text)
	upper := strings.ToUpper(hex.EncodeToString(raw))
	return []string{
		text, string(quoted[1 : len(quoted)-1]), query, strings.ReplaceAll(query, "+", "%20"), url.PathEscape(text), hex.EncodeToString(raw), upper,
		base64.StdEncoding.EncodeToString(raw), base64.RawStdEncoding.EncodeToString(raw),
		base64.URLEncoding.EncodeToString(raw), base64.RawURLEncoding.EncodeToString(raw),
	}
}

func FuzzNoFormOfAPieceOfASecretPasses(f *testing.F) {
	for i, seed := range []string{"s3cret-tok3n", "p@ss word+/=", "ação", "1", `a"b\c`, "xy", "{\"a\":1}", "=", "AB/cd+ef&"} {
		f.Add(seed, "user:", uint8(i), uint8(i*37))
	}
	f.Fuzz(func(t *testing.T, text, before string, form, size uint8) {
		text = strings.TrimSpace(strings.ToValidUTF8(text, ""))
		if text == "" || strings.ContainsFunc(text, isSign) || strings.Contains(text, "\t") {
			return
		}
		if _, err := jsondoc.ParseValue([]byte(text)); err == nil {
			return
		}
		document, _ := json.Marshal(map[string]any{"name": []any{text, 1}})
		written := formsOf(text)
		one := written[int(form)%len(written)]
		inside := base64.StdEncoding.EncodeToString([]byte(before + text))
		for _, secret := range []string{text, string(document)} {
			if seen := through(secret, "~~ "+one+" ~~\n", int(size)+1); strings.Contains(seen, one) && strings.Trim(one, "*~ ") != "" {
				t.Fatalf("the secret %q shows %q in %q", secret, one, seen)
			}
			if seen := through(secret, inside+"\n", int(size)+1); len(text) >= 4 && !strings.HasSuffix(seen, maskText+"\n") {
				t.Fatalf("the secret %q shows %q in %q", secret, inside, seen)
			}
		}
	})
}

// A secret with 16 times the pieces makes each line search a little more, and not 16 times.
func TestTheCostOfALineDoesNotFollowTheNumberOfPieces(t *testing.T) {
	random := rand.New(rand.NewPCG(1, 2))
	word := func() string { return strconv.FormatUint(random.Uint64(), 36) }
	var output strings.Builder
	for range 5000 {
		output.WriteString("line " + word() + " of a log\n")
	}
	mask := func(count int) func() {
		lines := make([]string, count)
		for i := range lines {
			lines[i] = word()
		}
		s := &secrets{}
		s.add([]string{strings.Join(lines, "\n")})
		s.all()
		return func() {
			for line := range strings.Lines(output.String()) {
				s.output(strings.TrimSuffix(line, "\n"))
			}
		}
	}
	if small, large := fastest(t, mask(500), mask(8000), 5); large > 5*small {
		t.Errorf("with 500 lines in the secret the output takes %v, and with 8000 it takes %v", small, large)
	}
}

// fastest gives the shortest processor time of each work. It counts no time of the clock, because other programs that
// take the processors make the clock time of one work many times longer. The two take turns, because other programs can
// slow down several turns in a row, and then only one of the works looks slow. While the large one takes more than this
// many times the small one, it goes on for more turns, because more turns bring each time only nearer to the real one.
// It stops after a while, because one turn of a work of the square can take a minute.
func fastest(t *testing.T, small, large func(), times time.Duration) (smallTime, largeTime time.Duration) {
	t.Helper()
	const fewest, enough, while = 5, 15, 30 * time.Second
	took := func(work func()) time.Duration {
		began := cpuTime(t)
		work()
		return cpuTime(t) - began
	}
	began := time.Now()
	smallTime, largeTime = took(small), took(large)
	for turn := 1; (turn < fewest || largeTime > times*smallTime && turn < enough) && time.Since(began) < while; turn++ {
		smallTime, largeTime = min(smallTime, took(small)), min(largeTime, took(large))
	}
	return smallTime, largeTime
}

// Each form that dale keeps of a secret costs at least its size.
func TestALargeSecretCostsAFewTimesItsSize(t *testing.T) {
	const size = 1 << 20
	random := rand.New(rand.NewPCG(1, 2))
	var secret strings.Builder
	for secret.Len() < size {
		secret.WriteString(strconv.FormatUint(random.Uint64(), 36))
	}
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	s := &secrets{}
	s.add([]string{secret.String()})
	s.all()
	runtime.ReadMemStats(&after)
	if times := (after.TotalAlloc - before.TotalAlloc) / size; times > 20 {
		t.Errorf("dale asks for %d times the size of the secret", times)
	}
}

// Letter by letter, the work is the square of the size, and this line takes minutes.
func TestALongSecretThatRepeatsItselfDoesNotStopDale(t *testing.T) {
	s := &secrets{}
	line := strings.Repeat("a", 100_000)
	s.add([]string{line})
	began := time.Now()
	if got := s.maskOutside(line); got != maskText {
		t.Errorf("the line gives %d bytes", len(got))
	}
	if took := time.Since(began); took > 20*time.Second {
		t.Errorf("a line takes %v", took)
	}
}

// A program can write codes that never end. If each one looks for its end in the rest of the line, the work is the
// square of the size.
func TestALineWithFourTimesTheCodesCostsAboutFourTimesTheWork(t *testing.T) {
	s := &secrets{}
	s.add([]string{"s3cret-tok3n"})
	for _, code := range []string{`\x1b]`, `\x1bX`, `\x9d`, `\x1b[`, "\x1b]", "\x1b]8;", "\x1b[", "\u009d", "\x9d", "%25", "%", `\\`, `\u`, "&amp;", "&a", "+", "a", "73", "czNj"} {
		mask := func(size int) func() {
			line := strings.Repeat(code, size/len(code))
			return func() { s.output(line) }
		}
		// The work of the square is 16 times. Both lines are longer than 13,797 bytes, because below that size the
		// package regexp reads keptCode with its backtracker, which is about two times faster for each byte.
		if small, large := fastest(t, mask(16_000), mask(64_000), 10); large > 10*small {
			t.Errorf("%q: a line of 16 KB takes %v, and one of 64 KB takes %v", code, small, large)
		}
	}
}

func TestALongLineOfAnErrorIsCutAndSaysItsSize(t *testing.T) {
	for name, write := range map[string]func(*plainRun, diagnostic.Text){
		"an error": func(r *plainRun, text diagnostic.Text) { r.Error(text) },
		"an error of a task": func(r *plainRun, text diagnostic.Text) {
			r.Update(parallel(running("push", Hidden)))
			r.TaskError("push", text)
		},
	} {
		r := startPlain("push", "test")
		r.Hide("s3cret-tok3n")
		d := diagnostic.New(diagnostic.CommandFailed, diagnostic.Place{}, "act", "1").
			WithCause(diagnostic.Outside("all is " + strings.Repeat("x", MaxLine-12) + "s3cret-tok3n" + strings.Repeat("y", 500_000) + "\nfolder: here"))
		write(r, d.Shown())
		r.Close()
		text := r.err.String()
		if len(text) > MaxLine+500 {
			t.Errorf("%s has %d bytes", name, len(text))
		}
		expectInOrder(t, text, "error: act failed with exit code 1", "Cause: all is xxx", "(cut, it has 502007 characters)", "folder: here")
		expectNone(t, text, "s3c")
	}
}

func TestALongLineIsCutByItsCharactersWhateverTheirWidthIs(t *testing.T) {
	for name, sign := range map[string]string{"no width": "\u0301", "one column": "x", "two columns": "日"} {
		r := startPlain("push")
		r.Error(outside("a" + strings.Repeat(sign, MaxLine-1)))
		r.Error(outside("b" + strings.Repeat(sign, 3*MaxLine)))
		text := r.err.String()
		whole, cut := "a"+strings.Repeat(sign, MaxLine-1)+"\n", "b"+strings.Repeat(sign, MaxLine-2)+"… (cut, it has 6001 characters)\n"
		if text != whole+"\n"+cut {
			t.Errorf("%s: there are %d characters, want %d", name, utf8.RuneCountInString(text), utf8.RuneCountInString(whole+"\n"+cut))
		}
	}
}

func TestALongValueInAQuestionIsCutAndTheWordsAroundItStay(t *testing.T) {
	r := startPlain("clean")
	r.dev.in, r.dev.asks = strings.NewReader("n\n"), true
	r.Hide("s3cret-tok3n")
	names := diagnostic.Outside("vol-1 " + strings.Repeat("x", MaxLine-12) + "s3cret-tok3n" + strings.Repeat("y", 500_000))
	if _, err := r.Ask(t.Context(), diagnostic.Say("Deletes <names> of production\nContinue? ", names)); err != nil {
		t.Fatal(err)
	}
	text := r.err.String()
	if len(text) > MaxLine+500 {
		t.Errorf("the question has %d bytes", len(text))
	}
	expectInOrder(t, text, "Deletes vol-1 xxx", "(cut, it has 501997 characters) of production\nContinue? ")
	expectNone(t, text, "s3c")
}

var errFull = errors.New("no space left on device")

func TestTheFirstFailureOfTheStandardOutputIsRemembered(t *testing.T) {
	plain, live := startPlain("a"), startLive(t, 80, "a")
	plain.dev.err = &fails{errFull}
	for name, c := range map[string]struct {
		screen Screen
		dev    *device
		turn   func()
	}{"plain": {plain, &plain.dev, plain.turn}, "live": {live, &live.dev, live.turn}} {
		out := &fails{}
		c.dev.out, c.dev.outTerminal = out, false
		print := func(err error) {
			out.err = err
			c.screen.PrintText(Stdout, "", outside("line"))
			c.screen.PrintText(Stderr, "", outside("line"))
			c.turn()
		}
		print(nil)
		if err := c.screen.OutputError(); err != nil {
			t.Errorf("%s: there is the failure %v before a write to the standard output fails", name, err)
		}
		print(errFull)
		print(errors.New("a later failure"))
		c.screen.Close()
		if err := c.screen.OutputError(); !errors.Is(err, errFull) {
			t.Errorf("%s: the failure is %v", name, err)
		}
		select {
		case <-c.screen.OutputLost():
		default:
			t.Errorf("%s: nobody can know that the output is lost", name)
		}
	}
}

type fails struct{ err error }

func (f *fails) Write(b []byte) (int, error) { return len(b), f.err }

func TestTextBeforeACarriageReturnIsLostOnlyOnATerminal(t *testing.T) {
	const bar = "10%\r\x1b[K\x1b[32m100%\x1b[m\r\r\n"
	for _, isTerminal := range []bool{false, true} {
		for _, kind := range []StepKind{Hidden, Named, Serving} {
			r := startPlain("a", "b")
			r.dev.outTerminal, r.dev.errTerminal = isTerminal, isTerminal
			o := r.Program(Program{Task: "a", Name: outside("act"), Kind: kind})
			o.Write(Stdout, []byte("IMPORTANT\rx\n"+bar))
			o.Close(true)
			r.PrintText(Stdout, "", outside("value\rshort"))
			text := r.out.String()
			if isTerminal {
				expectInOrder(t, text, "x\n", "\x1b[32m100%\x1b[m\n", "short\n")
				expectNone(t, text, "IMPORTANT", "10%", "value", "\r")
			} else {
				for _, want := range []string{"IMPORTANT\rx\n", "10%\r\x1b[32m100%\x1b[m", "value\rshort\n"} {
					if !strings.Contains(text, want) {
						t.Errorf("kind %d: no %q in %q", kind, want, text)
					}
				}
			}
		}
	}
}

func TestTheRepeatedEndOfAProgressBarKeepsItsIndentation(t *testing.T) {
	r := startLive(t, 80, "a", "b")
	r.Update(parallel(running("a", Named)))
	o := r.Program(Program{Task: "a", Name: outside("act"), Kind: Named})
	o.Write(Stdout, []byte("10%\r99%\n"))
	o.Close(true)
	r.Close()
	if !slices.Contains(strings.Split(r.term.text(), "\n"), "  99%") {
		t.Errorf("there is:\n%s", r.term.text())
	}
}

func BenchmarkSecretWith20000LinesAndOutputWith20000Lines(b *testing.B) {
	var secret, output strings.Builder
	for i := range 20_000 {
		fmt.Fprintf(&secret, "line %d of a long secret\n", i)
		fmt.Fprintf(&output, "%d: a common line of the output of a program\n", i)
	}
	for b.Loop() {
		through(secret.String(), output.String(), 32<<10)
	}
}
