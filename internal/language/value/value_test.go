package value

import (
	"errors"
	"fmt"
	"math"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/is-equal/dale/internal/diagnostic"
)

func text(s string) Value { return NewText(s) }

func number(n int64) Value { return NewNumber(n) }

func revealed(v Value) []string {
	var all []string
	for _, item := range v.Items() {
		all = append(all, item.Reveal())
	}
	return all
}

func errorID(err error) diagnostic.ID {
	if e, ok := errors.AsType[*Error](err); ok {
		return e.ID
	}
	return ""
}

func pattern(t *testing.T, source, letters string) *Pattern {
	t.Helper()
	p, err := CompilePattern(text(source), letters)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func TestLinesSplitAtBothLineBreaksAndTheLastBreakAddsNoItem(t *testing.T) {
	for in, want := range map[string][]string{
		"":             nil,
		"a":            {"a"},
		"a\nb\n":       {"a", "b"},
		"a\r\nb\r\n":   {"a", "b"},
		"a\n\nb":       {"a", "", "b"},
		"\n":           {""},
		"a\rb":         {"a\rb"},
		"one\r\ntwo\r": {"one", "two\r"},
	} {
		if got := revealed(Lines(text(in))); !slices.Equal(got, want) {
			t.Errorf("lines of %q = %q, want %q", in, got, want)
		}
	}
}

func TestTextActions(t *testing.T) {
	split := func(s string) Value {
		v, err := Split(text(s), text(","))
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
	for _, c := range []struct {
		got  Value
		want string
	}{
		{split("a,,b"), "[a, , b]"},
		{split(""), "[]"},
		{Upper(text("a\u00e7\u00e3o 1")), "A\u00c7\u00c3O 1"},
		{Lower(text("A\u00c7\u00c3O 1")), "a\u00e7\u00e3o 1"},
		{Trim(text(" \t\r\n New York \n")), "New York"},
	} {
		if c.got.String() != c.want {
			t.Errorf("got %q, want %q", c.got.String(), c.want)
		}
	}
}

func TestAnEmptySearchIsAnError(t *testing.T) {
	for name, action := range map[string]func() (Value, error){
		"contains": func() (Value, error) { return Contains(text("a"), text("")) },
		"split":    func() (Value, error) { return Split(text("a"), text("")) },
		"find":     func() (Value, error) { return Find(text("a"), text("")) },
		"replace":  func() (Value, error) { return Replace(text("a"), text(""), text("b")) },
	} {
		if _, err := action(); errorID(err) != diagnostic.EmptySearch {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestFindGivesWholeLines(t *testing.T) {
	in := text("an error here\r\nfine\r\nError")
	got, err := Find(in, text("error"))
	if err != nil || !slices.Equal(revealed(got), []string{"an error here"}) {
		t.Errorf("find = %v, %v", got, err)
	}
	got = FindPattern(in, pattern(t, "^error$|here$", "i"))
	if !slices.Equal(revealed(got), []string{"an error here", "Error"}) {
		t.Errorf("find pattern = %v", got)
	}
}

func TestExtractGivesTheMatchOrThePieceInParentheses(t *testing.T) {
	for _, c := range []struct{ source, letters, in, want string }{
		{"[0-9]+", "", "go 12 and 13", "12"},
		{"go ([0-9]+)", "", "go 12", "12"},
		{"(?:go|v) ([0-9]+)", "", "v 7", "7"},
		{"GO", "i", "go", "go"},
		{"a.b", "s", "a\nb", "a\nb"},
		{"^x(.*)$", "m", "a\r\nxyz\r\nb", "yz"},
		{"a\\/b", "", "a/b", "a/b"},
	} {
		got, err := Extract(text(c.in), pattern(t, c.source, c.letters))
		if err != nil || got.Reveal() != c.want {
			t.Errorf("extract /%s/%s from %q = %q, %v", c.source, c.letters, c.in, got.Reveal(), err)
		}
	}
}

func TestExtractWithGGivesAListThatCanBeEmpty(t *testing.T) {
	got, err := Extract(text("1 and 22"), pattern(t, "[0-9]+", "g"))
	if err != nil || !slices.Equal(revealed(got), []string{"1", "22"}) {
		t.Errorf("got %v, %v", got, err)
	}
	got, err = Extract(text("none"), pattern(t, "[0-9]+", "g"))
	if err != nil || got.Kind() != List || len(got.Items()) != 0 {
		t.Errorf("got %v, %v", got, err)
	}
}

func TestExtractFailsWhenNothingMatchesOrThereAreTwoGroups(t *testing.T) {
	if _, err := Extract(text("a"), pattern(t, "b", "")); errorID(err) != diagnostic.NothingExtracted {
		t.Error(err)
	}
	if _, err := Extract(text("ab"), pattern(t, "(a)(b)", "")); errorID(err) != diagnostic.TwoGroups {
		t.Error(err)
	}
}

func TestReplaceChangesAllForATextAndOneForAPatternWithoutG(t *testing.T) {
	got, err := Replace(text("a a"), text("a"), text("b"))
	if err != nil || got.Reveal() != "b b" {
		t.Errorf("text: %q, %v", got.Reveal(), err)
	}
	for _, c := range []struct{ source, letters, in, with, want string }{
		{"a", "", "a a", "b", "b a"},
		{"a", "g", "a a", "b", "b b"},
		{"(a)", "", "a", "$1", "$1"},
		{"o$", "gm", "uno\r\ndos o\r\n", "0", "un0\r\ndos 0\r\n"},
		{"$", "gm", "a\r\nb", ";", "a;\r\nb;"},
		{"a.", "gm", "a\r\nab", "-", "a\r\n-"},
		{"a\\nb", "m", "a\r\nb!", "-", "-!"},
		{"\\nb", "m", "a\r\nb", "-", "a\r-"},
	} {
		got, err := ReplacePattern(text(c.in), pattern(t, c.source, c.letters), text(c.with))
		if err != nil || got.Reveal() != c.want {
			t.Errorf("replace /%s/%s in %q = %q, %v, want %q", c.source, c.letters, c.in, got.Reveal(), err, c.want)
		}
	}
}

func TestReplacingNothingIsAnError(t *testing.T) {
	if _, err := Replace(text("a"), text("x"), text("b")); errorID(err) != diagnostic.NothingReplaced {
		t.Error(err)
	}
	if _, err := ReplacePattern(text("a"), pattern(t, "x", "g"), text("b")); errorID(err) != diagnostic.NothingReplaced {
		t.Error(err)
	}
}

func TestAPatternRefusesOtherLettersAndAnInvalidForm(t *testing.T) {
	for _, c := range []struct {
		source, letters string
		id              diagnostic.ID
	}{
		{"a", "x", diagnostic.PatternLetter},
		{"a", "gg", diagnostic.PatternLetter},
		{"", "", diagnostic.EmptyPattern},
		{"(", "", diagnostic.BadPattern},
		{"(?=a)", "", diagnostic.BadPattern},
	} {
		if _, err := CompilePattern(text(c.source), c.letters); errorID(err) != c.id {
			t.Errorf("/%s/%s: %v", c.source, c.letters, err)
		}
	}
}

func TestAValueInsideAPatternIsPlainText(t *testing.T) {
	p, err := CompilePattern(Concat(text("^"), Quote(text("a.b")), text("$")), "")
	if err != nil {
		t.Fatal(err)
	}
	if !Matches(text("a.b"), p).Bool() || Matches(text("axb"), p).Bool() {
		t.Error("the dot of the value matched another sign")
	}
	p, err = CompilePattern(Concat(text("["), Quote(text("a-z")), text("]")), "")
	if err != nil {
		t.Fatal(err)
	}
	if !Matches(text("-"), p).Bool() || Matches(text("m"), p).Bool() {
		t.Error("the value became a range")
	}
}

func TestFloorDropsTheDecimalsAndRefusesOtherTexts(t *testing.T) {
	for in, want := range map[string]int64{"3": 3, "3.9": 3, " 0042.5\n": 42} {
		if got, err := Floor(text(in)); err != nil || got.Number() != want {
			t.Errorf("floor %q = %v, %v", in, got, err)
		}
	}
	for _, in := range []string{"", "3,7", "-1", ".5", "3.", "1e3", "v1"} {
		if _, err := Floor(text(in)); errorID(err) != diagnostic.NotNumber {
			t.Errorf("floor %q: %v", in, err)
		}
	}
	if _, err := Floor(text("99999999999999999999.1")); errorID(err) != diagnostic.TooBig {
		t.Error(err)
	}
}

func TestPadFillsToTheSizeInCharacters(t *testing.T) {
	for _, c := range []struct {
		in   Value
		side Side
		want string
	}{
		{number(42), Left, "0042"},
		{text("é"), Right, "é000"},
		{text("12345"), Left, "12345"},
	} {
		if got, err := Pad(c.in, c.side, number(4), text("0")); err != nil || got.Reveal() != c.want {
			t.Errorf("pad %v = %q, %v", c.in, got.Reveal(), err)
		}
	}
	if _, err := Pad(text("a"), Left, number(4), text("00")); errorID(err) != diagnostic.OneCharacter {
		t.Error(err)
	}
	if _, err := Pad(text("a"), Left, number(math.MaxInt64), text("0")); errorID(err) != diagnostic.TooBig {
		t.Error(err)
	}
}

func TestAListNeverSeesTheItemsOfItsCopy(t *testing.T) {
	for size := range 40 {
		a := NewList()
		for range size {
			a = Add(a, text("both"))
		}
		b := a
		longerA := Add(Add(a, text("a")), text("a"))
		longerB := Add(Add(b, text("b")), text("b"))
		both := slices.Repeat([]string{"both"}, size)
		if len(a.Items()) != size || !slices.Equal(revealed(longerA), append(both, "a", "a")) || !slices.Equal(revealed(longerB), append(both, "b", "b")) {
			t.Fatalf("with %d items: %v, %v and %v", size, a, longerA, longerB)
		}
	}
}

// Each task goes over many lists, so that two of them meet at the same one.
func TestTwoTasksCanAddToTheSameListAtTheSameTime(t *testing.T) {
	shared := make([]Value, 10_000)
	for i := range shared {
		shared[i] = Add(Add(Add(NewList(), text("a")), text("b")), text("c"))
	}
	var tasks sync.WaitGroup
	start := make(chan struct{})
	for task := range int64(4) {
		tasks.Go(func() {
			<-start
			for _, list := range shared {
				if items := Add(list, number(task)).Items(); len(items) != 4 || items[3].Number() != task {
					t.Errorf("task %d has %v", task, items)
					return
				}
			}
		})
	}
	close(start)
	tasks.Wait()
}

// A copy of the whole list at each add asks for 80 KB here.
func TestToAddEachItemOfAForCostsAFewTimesTheSizeOfTheList(t *testing.T) {
	const size = 10_000
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	list, item := NewList(), text("a")
	for range size {
		list = Add(list, item)
	}
	runtime.ReadMemStats(&after)
	if each := (after.TotalAlloc - before.TotalAlloc) / size; each > 1000 {
		t.Errorf("each item asks for %d bytes", each)
	}
}

func TestListActions(t *testing.T) {
	list := NewList(text("b"), text("a"), text("B"))
	if got := Join(list, text(", ")).Reveal(); got != "b, a, B" {
		t.Errorf("join = %q", got)
	}
	if got := Join(NewList(), text(",")).Reveal(); got != "" {
		t.Errorf("join of nothing = %q", got)
	}
	if got, err := Item(list, number(1)); err != nil || got.Reveal() != "a" {
		t.Errorf("item = %v, %v", got, err)
	}
	if _, err := Item(list, number(3)); errorID(err) != diagnostic.NoItem {
		t.Error(err)
	}
	if got := Size(list).Number(); got != 3 {
		t.Errorf("size = %d", got)
	}
	if !ListContains(list, text("a")).Bool() || ListContains(list, text("A")).Bool() {
		t.Error("contains must compare the whole item, with its capital letters")
	}
	if got, err := Sort(list); err != nil || !slices.Equal(revealed(got), []string{"B", "a", "b"}) {
		t.Errorf("sort = %v, %v", got, err)
	}
	if got, _ := Sort(NewList(number(10), number(9))); !slices.Equal(revealed(got), []string{"9", "10"}) {
		t.Errorf("numbers sort by size: %v", got)
	}
	if _, err := Sort(NewList(NewBool(true))); errorID(err) != diagnostic.NoSort {
		t.Error(err)
	}
}

func TestIsComparesTheContentOfEachType(t *testing.T) {
	secret := NewSecret("TOKEN", hidden)
	list := func(items ...Value) Value { return NewList(items...) }
	for _, c := range []struct {
		a, b Value
		want bool
	}{
		{text("a"), text("a"), true},
		{text("a"), text("A"), false},
		{number(2), number(2), true},
		{number(2), number(3), false},
		{NewBool(true), NewBool(true), true},
		{NewBool(true), NewBool(false), false},
		{NewOption("dev"), NewOption("dev"), true},
		{NewOption("dev"), NewOption("prod"), false},
		{secret, text(hidden), true},
		{secret, text("x"), false},
		{Value{}, Value{}, true},
		{Value{}, text(""), false},
		{Value{}, list(), false},

		{list(), list(), true},
		{list(text("a")), list(), false},
		{list(text("a")), list(text("zzz")), false},
		{list(text("a"), text("b")), list(text("a"), text("b")), true},
		{list(text("a"), text("b")), list(text("b"), text("a")), false},
		{list(text("a"), text("b")), list(text("a")), false},
		{list(text("ab")), list(text("a"), text("b")), false},
		{list(text("")), list(), false},
		{list(number(1)), list(number(2)), false},
		{list(secret), list(text(hidden)), true},
		{list(secret), list(text("x")), false},
		{list(), text(""), false},
	} {
		if Equal(c.a, c.b) != c.want || Equal(c.b, c.a) != c.want {
			t.Errorf("%v is %v: want %v", c.a, c.b, c.want)
		}
	}
}

func TestRangeCountsBothEndsAndCanBeEmpty(t *testing.T) {
	collect := func(from, to int64) []int64 {
		var all []int64
		for v := range Range(number(from), number(to)) {
			all = append(all, v.Number())
			if len(all) == 5 {
				break
			}
		}
		return all
	}
	if got := collect(1, 3); !slices.Equal(got, []int64{1, 2, 3}) {
		t.Errorf("1 to 3 = %v", got)
	}
	if got := collect(2, 1); got != nil {
		t.Errorf("2 to 1 = %v", got)
	}
	if got := collect(math.MaxInt64, math.MaxInt64); !slices.Equal(got, []int64{math.MaxInt64}) {
		t.Errorf("at the limit = %v", got)
	}
}

func TestMathStaysBetweenZeroAndTheLimitOf64Bits(t *testing.T) {
	for _, c := range []struct {
		a    int64
		op   Op
		b    int64
		want int64
		id   diagnostic.ID
	}{
		{2, Plus, 3, 5, ""},
		{math.MaxInt64, Plus, 1, 0, diagnostic.TooBig},
		{3, Minus, 3, 0, ""},
		{3, Minus, 5, 0, diagnostic.BelowZero},
		{math.MaxInt64, Times, 2, 0, diagnostic.TooBig},
		{math.MaxInt64, Times, 0, 0, ""},
		{7, Divide, 2, 3, ""},
		{7, Divide, 0, 0, diagnostic.DivideZero},
		{7, Remainder, 2, 1, ""},
		{7, Remainder, 0, 0, diagnostic.DivideZero},
		{2, Power, 10, 1024, ""},
		{2, Power, 63, 0, diagnostic.TooBig},
		{1, Power, math.MaxInt64, 1, ""},
		{0, Power, 0, 1, ""},
	} {
		got, err := Calc(c.op, number(c.a), number(c.b))
		if errorID(err) != c.id || got.Number() != c.want {
			t.Errorf("%d op%d %d = %v, %v", c.a, c.op, c.b, got, err)
		}
	}
}

func TestReadingATypeFromAText(t *testing.T) {
	choice := Type{Kind: Option, Options: []string{"staging", "production"}}
	for _, c := range []struct {
		to       Type
		in, want string
		id       diagnostic.ID
	}{
		{Type{Kind: Number}, "  0042\n", "42", ""},
		{Type{Kind: Number}, "4 1", "", diagnostic.NotNumber},
		{Type{Kind: Number}, "3.7", "", diagnostic.NotNumber},
		{Type{Kind: Number}, "-1", "", diagnostic.NotNumber},
		{Type{Kind: Number}, "9223372036854775808", "", diagnostic.TooBig},
		{Type{Kind: YesNo}, "yes\n", "yes", ""},
		{Type{Kind: YesNo}, "true", "", diagnostic.NotAValueOf},
		{choice, "staging", "staging", ""},
		{choice, "stagin", "", diagnostic.NotAValueOf},
		{Type{Kind: Text}, " as it is ", " as it is ", ""},
		{Type{Kind: Version}, "1.2", "", diagnostic.TooEarly},
	} {
		got, err := Read("x", c.to, text(c.in))
		if errorID(err) != c.id || got.Reveal() != c.want {
			t.Errorf("read %q = %q, %v", c.in, got.Reveal(), err)
		}
	}
}

func TestReadingAListTellsWhichItemIsWrong(t *testing.T) {
	_, err := Read("x", Type{Kind: List, Items: Number}, NewList(text("1"), text("two")))
	var e *Error
	if !errors.As(err, &e) || e.Item != 2 || e.Got.String() != "two" {
		t.Errorf("got %#v", err)
	}
}

func TestAnEnvironmentYesOrNoAlsoAcceptsTrueFalseOneAndZero(t *testing.T) {
	for in, want := range map[string]string{"true": "yes", "1": "yes", "yes": "yes", "false": "no", "0": "no", "no": "no"} {
		if got, err := ReadEnv("CI", Type{Kind: YesNo}, NewText(in)); err != nil || got.Reveal() != want {
			t.Errorf("%q = %v, %v", in, got, err)
		}
	}
}

func TestNowHasThreeFormsInUTC(t *testing.T) {
	at := time.Date(2026, 12, 22, 14, 53, 55, 0, time.FixedZone("", -3*60*60))
	for form, want := range map[string]string{
		"utc": "2026-12-22T17:53:55Z", "file": "2026-12-22-175355", "seconds": fmt.Sprint(at.Unix()),
	} {
		if got, err := Now(form, at); err != nil || got.Reveal() != want {
			t.Errorf("now %q = %v, %v", form, got, err)
		}
	}
}

const hidden = "s3cr3t-token"

func TestASecretNeverShowsInAMessage(t *testing.T) {
	secret := NewSecret("TOKEN", hidden)
	type holder struct {
		v    Value
		list []Value
	}
	for _, form := range []string{"%v", "%+v", "%#v", "%s", "%q", "%d", "%x"} {
		for _, v := range []any{secret, &secret, []Value{secret}, NewList(secret), holder{secret, []Value{secret}}} {
			if got := fmt.Sprintf(form, v); strings.Contains(got, hidden) || strings.Contains(got, fmt.Sprintf("%x", hidden)) {
				t.Errorf("%s shows the secret: %s", form, got)
			}
		}
	}
	_, err := Read("n", Type{Kind: Number}, secret)
	var e *Error
	if !errors.As(err, &e) || e.Got.String() != "${TOKEN}" {
		t.Errorf("got %#v", e)
	}
	_, err = CompilePattern(NewSecret("TOKEN", "("+hidden), "")
	if !errors.As(err, &e) || strings.Contains(e.Detail+e.Got.String(), hidden) {
		t.Errorf("got %#v", e)
	}
}

func TestOnlyTheSecretPartOfATextIsHidden(t *testing.T) {
	header := Concat(text("Bearer "), NewSecret("TOKEN", hidden))
	if header.String() != "Bearer ${TOKEN}" || header.Reveal() != "Bearer "+hidden {
		t.Errorf("shown %q", header.String())
	}
	if !slices.Equal(header.Secrets(), []string{hidden}) {
		t.Error("the screen does not learn the secret")
	}
	joined := Join(NewList(text("a"), NewSecret("TOKEN", hidden)), text(" "))
	if joined.String() != "a ${TOKEN}" {
		t.Errorf("joined shows %q", joined.String())
	}
}

func TestWhatAnActionTakesFromASecretStaysSecret(t *testing.T) {
	secret := NewSecret("TOKEN", hidden)
	must := func(v Value, err error) Value {
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
	for name, got := range map[string]Value{
		"lines":           Lines(secret),
		"split":           must(Split(secret, text("-"))),
		"find":            must(Find(secret, text("3"))),
		"find pattern":    FindPattern(secret, pattern(t, "3", "")),
		"extract":         must(Extract(secret, pattern(t, "c.", ""))),
		"extract all":     must(Extract(secret, pattern(t, "3", "g"))),
		"replace":         must(Replace(secret, text("-"), text(""))),
		"replace with":    must(Replace(text("a"), text("a"), secret)),
		"replace pattern": must(ReplacePattern(secret, pattern(t, "3", ""), text(""))),
		"contains":        must(Contains(secret, text("3"))),
		"matches":         Matches(secret, pattern(t, "3", "")),
		"upper":           Upper(secret),
		"lower":           Lower(secret),
		"trim":            Trim(secret),
		"floor":           must(Floor(NewSecret("TOKEN", "4.2"))),
		"pad":             must(Pad(secret, Left, number(20), text(" "))),
		"math":            must(Calc(Plus, NewNumber(1).Conceal("TOKEN"), number(1))),
		"size":            Size(NewList(secret)),
		"item":            must(Item(NewList(secret), number(0))),
		"sort":            must(Sort(NewList(secret))),
		"list of number":  must(Read("n", Type{Kind: List, Items: Number}, NewList(NewSecret("TOKEN", "7")))),
		"list of secret":  must(Read("TOKEN", Type{Kind: List, Items: Secret}, NewList(text(hidden)))),
		"quoted":          Quote(secret),
	} {
		items := got.Items()
		if got.Kind() != List {
			items = []Value{got}
		}
		if len(items) == 0 {
			t.Errorf("%s gave nothing", name)
		}
		for _, item := range items {
			if item.String() != "${TOKEN}" {
				t.Errorf("%s shows %q", name, item.String())
			}
		}
	}
}

func FuzzPattern(f *testing.F) {
	f.Add("a(b)", "g", "ab\r\nab", "x")
	f.Add("$", "gm", "\r\n\r\n", "-")
	f.Add("\\r?\\n", "m", "a\r\r\nb", "")
	f.Fuzz(func(t *testing.T, source, letters, in, with string) {
		p, err := CompilePattern(text(source), letters)
		if err != nil {
			return
		}
		Matches(text(in), p)
		FindPattern(text(in), p)
		_, _ = Extract(text(in), p)
		_, _ = ReplacePattern(text(in), p, text(with))
	})
}

// The screen hides a secret only in what is from outside.
func TestAPathThatTheDiskGaveIsFromOutsideAlsoIfTheFileHasTheWholeSearch(t *testing.T) {
	found := NewFound(diagnostic.Say("dist/*"), []string{"dist/a"}, NewWritten("dist"), NewWritten("*"))
	if found.Items()[0].Text().IsFromDale() {
		t.Error("the path counts as a text of tasks.dale")
	}
}
