// Package version reads, orders and bumps versions. The order is the one of
// semver 2.0.0, and the forms are wider: a leading "v" and 1 to 4 numbers.
package version

import (
	"cmp"
	"regexp"
	"strconv"
	"strings"
)

// Version keeps its numbers as written, so that 24.04 does not become 24.4 and a
// number of any size compares right.
type Version struct {
	text    string
	numbers []string
	pre     []string
}

const (
	preID   = `(?:0|[1-9][0-9]*|[0-9]*[a-zA-Z-][0-9a-zA-Z-]*)`
	buildID = `[0-9a-zA-Z-]+`
)

var (
	versionForm  = regexp.MustCompile(`^v?([0-9]+(?:\.[0-9]+){0,3})(?:-(` + preID + `(?:\.` + preID + `)*))?(?:\+` + buildID + `(?:\.` + buildID + `)*)?$`)
	wildcardForm = regexp.MustCompile(`^([0-9]+(?:\.[0-9]+){0,2})\.x$`)
)

// Parse reads a whole text as a version. It ignores the spaces around it, and it
// does not search for a version inside a longer text.
func Parse(text string) (Version, error) {
	text = strings.TrimSpace(text)
	found := versionForm.FindStringSubmatch(text)
	if found == nil {
		return Version{}, &Error{Kind: NotVersion, Text: text}
	}
	v := Version{text: text, numbers: strings.Split(found[1], ".")}
	if found[2] != "" {
		v.pre = strings.Split(found[2], ".")
	}
	return v, nil
}

// String gives the version as it was written.
func (v Version) String() string { return v.text }

// Prerelease gives the part after "-", such as "rc.1". It is false for a final version.
func (v Version) Prerelease() (string, bool) {
	return strings.Join(v.pre, "."), len(v.pre) > 0
}

// Major gives the first number.
func (v Version) Major() (int64, error) { return v.value(0) }

// Minor gives the second number, or 0 if the version has none.
func (v Version) Minor() (int64, error) { return v.value(1) }

// Patch gives the third number, or 0 if the version has none.
func (v Version) Patch() (int64, error) { return v.value(2) }

func (v Version) value(i int) (int64, error) {
	n, err := strconv.ParseInt(v.number(i), 10, 64)
	if err != nil {
		return 0, &Error{Kind: TooBig, Text: v.text}
	}
	return n, nil
}

func (v Version) number(i int) string {
	if i < len(v.numbers) {
		return v.numbers[i]
	}
	return "0"
}

// Compare gives -1, 0 or +1. A missing number is 0 and the build part does not count.
func Compare(a, b Version) int {
	for i := range 4 {
		if c := compareNumbers(a.number(i), b.number(i)); c != 0 {
			return c
		}
	}
	return comparePre(a.pre, b.pre)
}

// A final version comes after all its pre-releases.
func comparePre(a, b []string) int {
	if len(a) == 0 || len(b) == 0 {
		return cmp.Compare(len(b), len(a))
	}
	for i := range min(len(a), len(b)) {
		if c := compareIDs(a[i], b[i]); c != 0 {
			return c
		}
	}
	return cmp.Compare(len(a), len(b))
}

// A numeric identifier comes before one with letters.
func compareIDs(a, b string) int {
	aNumber, bNumber := isNumber(a), isNumber(b)
	if aNumber && bNumber {
		return compareNumbers(a, b)
	}
	if aNumber {
		return -1
	}
	if bNumber {
		return 1
	}
	return strings.Compare(a, b)
}

func compareNumbers(a, b string) int {
	a, b = strings.TrimLeft(a, "0"), strings.TrimLeft(b, "0")
	return cmp.Or(cmp.Compare(len(a), len(b)), strings.Compare(a, b))
}

func isNumber(id string) bool {
	return id != "" && strings.Trim(id, "0123456789") == ""
}

// Wildcard is a form such as 22.x or 22.4.x.
type Wildcard struct{ numbers []string }

// ParseWildcard reads 1 to 3 numbers followed by ".x".
func ParseWildcard(text string) (Wildcard, error) {
	found := wildcardForm.FindStringSubmatch(text)
	if found == nil {
		return Wildcard{}, &Error{Kind: NotWildcard, Text: text}
	}
	return Wildcard{numbers: strings.Split(found[1], ".")}, nil
}

// Matches tells if the first numbers of v are the ones of w, also for a pre-release.
func (v Version) Matches(w Wildcard) bool {
	for i, n := range w.numbers {
		if compareNumbers(v.number(i), n) != 0 {
			return false
		}
	}
	return true
}

// Latest gives the highest version, and the first one of two equal versions. It is
// false when there is nothing to choose.
func Latest(list []Version, withPrerelease bool) (Version, bool) {
	var best Version
	found := false
	for _, v := range list {
		if len(v.pre) > 0 && !withPrerelease {
			continue
		}
		if !found || Compare(v, best) > 0 {
			best, found = v, true
		}
	}
	return best, found
}
