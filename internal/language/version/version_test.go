package version_test

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"golang.org/x/mod/semver"

	"github.com/is-equal/dale/internal/language/version"
)

func parse(t *testing.T, text string) version.Version {
	t.Helper()
	v, err := version.Parse(text)
	if err != nil {
		t.Fatalf("Parse(%q): %v", text, err)
	}
	return v
}

func kind(err error) version.Kind {
	if failure, ok := errors.AsType[*version.Error](err); ok {
		return failure.Kind
	}
	return ""
}

func TestPrecedenceFollowsTheExamplesOfSemverOrg(t *testing.T) {
	ordered := strings.Fields("1.0.0-alpha 1.0.0-alpha.1 1.0.0-alpha.beta 1.0.0-beta 1.0.0-beta.2 " +
		"1.0.0-beta.11 1.0.0-rc.1 1.0.0 1.9.0 1.10.0 1.11.0 2.0.0 2.1.0 2.1.1")
	for i, a := range ordered {
		for j, b := range ordered {
			if got, want := version.Compare(parse(t, a), parse(t, b)), max(-1, min(1, i-j)); got != want {
				t.Errorf("Compare(%s, %s) = %d, want %d", a, b, got, want)
			}
		}
	}
}

func TestStrictVersionsHaveTheOrderOfTheGoTools(t *testing.T) {
	cores := strings.Fields("0.0.0 0.0.1 0.10.0 0.9.0 1.0.0 18446744073709551616.0.0 18446744073709551615.0.0")
	ends := append(strings.Fields("-0 -1 -2 -10 -a -a.1 -a.b -a.1.0 -1a -A -- -18446744073709551616 +b -a+b"), "")
	var all []string
	for _, core := range cores {
		for _, end := range ends {
			all = append(all, core+end)
		}
	}
	for _, a := range all {
		for _, b := range all {
			if got, want := version.Compare(parse(t, a), parse(t, b)), semver.Compare("v"+a, "v"+b); got != want {
				t.Errorf("Compare(%s, %s) = %d, want %d", a, b, got, want)
			}
		}
	}
}

func TestTolerantFormsAreOrderedAsVersions(t *testing.T) {
	for _, c := range []struct {
		a, b string
		want int
	}{
		{"22", "22.0.0", 0},
		{"v22", "22", 0},
		{"24.04", "24.4", 0},
		{"1.2.3.0", "1.2.3", 0},
		{"1.2.3+a", "1.2.3+b", 0},
		{"3.10", "3.9", 1},
		{"3.10", "3.1", 1},
		{"10.0.26100", "10.0.22000", 1},
		{"10.0.26100.1", "10.0.26100", 1},
		{"99999999999999999999999.0.0", "2", 1},
		{"1.3.0-rc.2", "1.3.0-rc.10", -1},
		{"23.0.0-rc.1", "23", -1},
	} {
		if got := version.Compare(parse(t, c.a), parse(t, c.b)); got != c.want {
			t.Errorf("Compare(%s, %s) = %d, want %d", c.a, c.b, got, c.want)
		}
	}
}

func TestVersionPrintsAsWrittenWithoutTheSpacesAround(t *testing.T) {
	for text, want := range map[string]string{
		"  v22.4.1\n":                    "v22.4.1",
		"24.04":                          "24.04",
		"1.2.3+ci.7":                     "1.2.3+ci.7",
		"1.0.0-x-y-z.--":                 "1.0.0-x-y-z.--",
		"1.0.0+21AF26D3----117B344092BD": "1.0.0+21AF26D3----117B344092BD",
		"1.0.0-alpha+001":                "1.0.0-alpha+001",
	} {
		if got := parse(t, text).String(); got != want {
			t.Errorf("Parse(%q) prints %q, want %q", text, got, want)
		}
	}
}

func TestTextThatIsNotAWholeVersionIsRejected(t *testing.T) {
	for _, text := range []string{
		"", "latest", ">=22", "go1.27.5", "1.2.3rc1", "1.0.0-rc.01", "V1.2", "1..2", "1.2.3.4.5",
		"1.2.3_alpha1", "22.x", "1.2.3-", "1.2.3+", "1.2 3", "1.2.3\n1.2.4", "-1",
	} {
		if _, err := version.Parse(text); kind(err) != version.NotVersion {
			t.Errorf("Parse(%q) error = %v, want not-version", text, err)
		}
	}
}

func TestWildcardMatchesTheFirstNumbers(t *testing.T) {
	for _, c := range []struct {
		version, wildcard string
		want              bool
	}{
		{"22", "22.x", true},
		{"v22.9.1", "22.x", true},
		{"22.0.0-rc.1", "22.x", true},
		{"23.0.0-rc.1", "22.x", false},
		{"22.4.7", "22.4.x", true},
		{"22", "22.4.x", false},
		{"24.04.1", "24.4.x", true},
	} {
		w, err := version.ParseWildcard(c.wildcard)
		if err != nil {
			t.Fatal(err)
		}
		if got := parse(t, c.version).Matches(w); got != c.want {
			t.Errorf("%s is %s = %v, want %v", c.version, c.wildcard, got, c.want)
		}
	}
	for _, text := range []string{"x", "22", "v22.x", "22.x.1", "1.2.3.4.x", "22.*"} {
		if _, err := version.ParseWildcard(text); kind(err) != version.NotWildcard {
			t.Errorf("ParseWildcard(%q) error = %v, want not-wildcard", text, err)
		}
	}
}

type bumpCase struct {
	from string
	step version.Step
	name string
	want string
	fail version.Kind
}

func checkBumps(t *testing.T, cases []bumpCase) {
	t.Helper()
	for _, c := range cases {
		from := parse(t, c.from)
		next, err := from.Bump(c.step)
		if c.name != "" {
			next, err = from.BumpWith(c.step, c.name)
		}
		if next.String() != c.want || kind(err) != c.fail {
			t.Errorf("bump %d %q of %s = %q, %v, want %q, %q", c.step, c.name, c.from, next, err, c.want, c.fail)
		}
	}
}

func TestBumpGivesTheNextVersion(t *testing.T) {
	checkBumps(t, []bumpCase{
		{from: "v1.2.3", step: version.Major, want: "v2.0.0"},
		{from: "1.2.3", step: version.Minor, want: "1.3.0"},
		{from: "1.2.3", step: version.Patch, want: "1.2.4"},
		{from: "0.9.9", step: version.Minor, want: "0.10.0"},
		{from: "1.2.3+ci.7", step: version.Patch, want: "1.2.4"},
		{from: "1.2.3", step: version.Minor, name: "rc", want: "1.3.0-rc.1"},
		{from: "1.3.0-rc.9", step: version.Prerelease, want: "1.3.0-rc.10"},
		{from: "1.3.0-rc", step: version.Prerelease, want: "1.3.0-rc.1"},
		{from: "1.3.0-beta.4", step: version.Prerelease, name: "rc", want: "1.3.0-rc.1"},
		{from: "v1.3.0-rc.2+ci", step: version.Release, want: "v1.3.0"},
		{from: "1.3.0-rc.2", step: version.Minor, want: "1.3.0"},
		{from: "1.3.0-rc.2", step: version.Patch, want: "1.3.0"},
		{from: "1.3.0-rc.2", step: version.Major, want: "2.0.0"},
		{from: "1.3.1-rc.1", step: version.Minor, want: "1.4.0"},
		{from: "1.3.0-rc.2", step: version.Minor, name: "rc", want: "1.4.0-rc.1"},
	})
}

func TestBumpThatCannotGiveAHigherVersionFails(t *testing.T) {
	checkBumps(t, []bumpCase{
		{from: "1.2.3", step: version.Release, fail: version.NotPrerelease},
		{from: "1.2.3", step: version.Prerelease, fail: version.NotPrerelease},
		{from: "1.2.3", step: version.Prerelease, name: "rc", fail: version.NotPrerelease},
		{from: "1.3.0-rc.1", step: version.Prerelease, name: "beta", fail: version.BumpBack},
		{from: "1.3.0-alpha1", step: version.Prerelease, name: "alpha", fail: version.BumpBack},
		{from: "22.4", step: version.Minor, fail: version.ThreeNumbers},
		{from: "24.04.1", step: version.Minor, fail: version.ThreeNumbers},
		{from: "1.2.3.4", step: version.Patch, fail: version.ThreeNumbers},
		{from: "1.3.0-rc.1", step: version.Release, name: "rc", fail: version.NameOnRelease},
	})
}

func TestPrereleaseNameIsOneIdentifierThatIsNotANumber(t *testing.T) {
	for _, name := range []string{"rc", "beta", "alpha1", "0a", "x-y"} {
		if !version.ValidName(name) {
			t.Errorf("ValidName(%q) = false", name)
		}
	}
	for _, name := range []string{"", "1", "01", "alpha.beta", "invalid/preid", "invalid+build", "rc ", "rc\n"} {
		if version.ValidName(name) {
			t.Errorf("ValidName(%q) = true", name)
		}
		if _, err := parse(t, "1.2.3").BumpWith(version.Minor, name); kind(err) != version.BadName {
			t.Errorf("BumpWith(%q) error = %v, want bad-name", name, err)
		}
	}
}

func TestABumpOfAVersionWithALeadingZeroNamesTheNumber(t *testing.T) {
	for text, zero := range map[string]string{"24.04.1": "04", "24.04": "", "0.1.2.3": ""} {
		_, err := parse(t, text).Bump(version.Minor)
		var failure *version.Error
		if !errors.As(err, &failure) || failure.Kind != version.ThreeNumbers || failure.Zero != zero {
			t.Errorf("bump of %s: error = %#v, want the zero in %q", text, err, zero)
		}
	}
}

func TestLatestIgnoresPrereleasesUnlessAsked(t *testing.T) {
	for _, c := range []struct {
		list           string
		withPrerelease bool
		want           string
	}{
		{"v1.9.0 v1.10.0", false, "v1.10.0"},
		{"v1.9.0 v1.10.0", true, "v1.10.0"},
		{"v1.10.0 v2.0.0-rc.1", false, "v1.10.0"},
		{"v1.10.0 v2.0.0-rc.1", true, "v2.0.0-rc.1"},
		{"v2.0.0-rc.1", true, "v2.0.0-rc.1"},
		{"v1.10.0 1.10.0", false, "v1.10.0"},
		{"0.0.0", false, "0.0.0"},
		{"v2.0.0-rc.1", false, ""},
		{"", false, ""},
		{"", true, ""},
	} {
		var list []version.Version
		for text := range strings.FieldsSeq(c.list) {
			list = append(list, parse(t, text))
		}
		best, found := version.Latest(list, c.withPrerelease)
		if best.String() != c.want || found != (c.want != "") {
			t.Errorf("Latest(%q, %v) = %q, %v, want %q", c.list, c.withPrerelease, best, found, c.want)
		}
	}
}

func TestPartsOfAVersion(t *testing.T) {
	for text, want := range map[string]struct {
		numbers []int64
		pre     string
	}{
		"v1.2.3-rc.1+b": {[]int64{1, 2, 3}, "rc.1"},
		"22":            {[]int64{22, 0, 0}, ""},
		"24.04":         {[]int64{24, 4, 0}, ""},
	} {
		v := parse(t, text)
		major, _ := v.Major()
		minor, _ := v.Minor()
		patch, _ := v.Patch()
		pre, isPre := v.Prerelease()
		if !slices.Equal([]int64{major, minor, patch}, want.numbers) || pre != want.pre || isPre != (want.pre != "") {
			t.Errorf("parts of %s = %d %d %d %q %v", text, major, minor, patch, pre, isPre)
		}
	}
}

func TestPartAboveTheNumberLimitFails(t *testing.T) {
	if _, err := parse(t, "9223372036854775808").Major(); kind(err) != version.TooBig {
		t.Errorf("error = %v, want too-big", err)
	}
}

func FuzzOrderIsTotalAndStable(f *testing.F) {
	f.Add("1.0.0-alpha", "1.0.0-alpha.1", "1.0.0")
	f.Add("22", "v22.0.0", "22.0+build")
	f.Add("1.0.0-2", "1.0.0-10", "1.0.0-1a")
	f.Add("24.04", "24.4.0.1", "0024")
	f.Fuzz(func(t *testing.T, x, y, z string) {
		var list []version.Version
		for _, text := range []string{x, y, z} {
			v, err := version.Parse(text)
			if err != nil {
				return
			}
			list = append(list, v)
		}
		for _, a := range list {
			for _, b := range list {
				if version.Compare(a, b) != -version.Compare(b, a) {
					t.Fatalf("%s and %s are not opposite", a, b)
				}
			}
		}
		slices.SortStableFunc(list, version.Compare)
		if version.Compare(list[0], list[1]) > 0 || version.Compare(list[1], list[2]) > 0 || version.Compare(list[0], list[2]) > 0 {
			t.Fatalf("not transitive: %s", list)
		}
	})
}

func FuzzPrintedVersionReadsBackTheSame(f *testing.F) {
	for _, seed := range []string{"v1.2.3-rc.1+b", " 24.04\n", "1.3.0-beta", "9.9.9", "1.0.0-9"} {
		f.Add(seed, "rc")
	}
	f.Fuzz(func(t *testing.T, text, name string) {
		v, err := version.Parse(text)
		if err != nil {
			return
		}
		same := func(a version.Version) {
			b := parse(t, a.String())
			aPre, _ := a.Prerelease()
			bPre, _ := b.Prerelease()
			if b.String() != a.String() || version.Compare(a, b) != 0 || aPre != bPre {
				t.Fatalf("%q reads back as %q", a, b)
			}
		}
		same(v)
		for step := version.Major; step <= version.Release; step++ {
			for _, bump := range []func() (version.Version, error){
				func() (version.Version, error) { return v.Bump(step) },
				func() (version.Version, error) { return v.BumpWith(step, name) },
			} {
				next, err := bump()
				if err != nil {
					continue
				}
				same(next)
				if version.Compare(next, v) <= 0 {
					t.Fatalf("bump %d of %s gives %s, which is not higher", step, v, next)
				}
			}
		}
	})
}
