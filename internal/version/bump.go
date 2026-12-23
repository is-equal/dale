package version

import (
	"regexp"
	"slices"
	"strings"
)

// Step is what a bump raises.
type Step int

// The first three steps are also the index of the number that they raise.
const (
	Major Step = iota
	Minor
	Patch
	Prerelease
	Release
)

var nameForm = regexp.MustCompile(`^` + buildID + `$`)

// The first pre-release is rc.1, as in the examples of semver.org, not rc.0 as in npm.
const firstPre = "1"

// ValidName tells if a text can name a pre-release, such as "rc" or "beta". It is
// one identifier of semver with at least one letter or "-".
func ValidName(name string) bool {
	return nameForm.MatchString(name) && !isNumber(name)
}

// Bump gives the next version, which is always higher than v. It keeps the "v"
// and drops the build part.
func (v Version) Bump(step Step) (Version, error) {
	return v.bump(step, "")
}

// BumpWith gives the next pre-release with a name. Release takes no name.
func (v Version) BumpWith(step Step, name string) (Version, error) {
	if !ValidName(name) {
		return Version{}, &Error{Kind: BadName, Text: v.text, To: name}
	}
	if step == Release {
		return Version{}, &Error{Kind: NameOnRelease, Text: v.text, To: name}
	}
	return v.bump(step, name)
}

func (v Version) bump(step Step, name string) (Version, error) {
	if !v.hasThreeNumbers() {
		return Version{}, &Error{Kind: ThreeNumbers, Text: v.text}
	}
	switch step {
	case Major, Minor, Patch:
		return v.bumpNumber(int(step), name), nil
	}
	if len(v.pre) == 0 {
		return Version{}, &Error{Kind: NotPrerelease, Text: v.text}
	}
	if step == Release {
		return v.with(v.numbers, nil), nil
	}
	return v.bumpPre(name)
}

func (v Version) hasThreeNumbers() bool {
	leadingZero := func(n string) bool { return len(n) > 1 && n[0] == '0' }
	return len(v.numbers) == 3 && !slices.ContainsFunc(v.numbers, leadingZero)
}

func (v Version) bumpNumber(i int, name string) Version {
	// 1.3.0 is not out yet, so the minor of 1.3.0-rc.2 is 1.3.0 itself.
	notOut := len(v.pre) > 0 && !slices.ContainsFunc(v.numbers[i+1:], func(n string) bool { return n != "0" })
	if notOut && name == "" {
		return v.with(v.numbers, nil)
	}
	numbers := slices.Clone(v.numbers)
	numbers[i] = increment(numbers[i])
	for j := i + 1; j < len(numbers); j++ {
		numbers[j] = "0"
	}
	if name == "" {
		return v.with(numbers, nil)
	}
	return v.with(numbers, []string{name, firstPre})
}

func (v Version) bumpPre(name string) (Version, error) {
	if name == "" || name == v.pre[0] {
		return v.with(v.numbers, nextPre(v.pre)), nil
	}
	next := v.with(v.numbers, []string{name, firstPre})
	if Compare(next, v) <= 0 {
		from, _ := v.Prerelease()
		return Version{}, &Error{Kind: BumpBack, Text: v.text, From: from, To: name}
	}
	return next, nil
}

// nextPre raises the last number, or adds one if there is none.
func nextPre(pre []string) []string {
	next := slices.Clone(pre)
	for i := len(next) - 1; i >= 0; i-- {
		if isNumber(next[i]) {
			next[i] = increment(next[i])
			return next
		}
	}
	return append(next, firstPre)
}

// increment works on the digits, because a number of a version has no size limit.
func increment(number string) string {
	digits := []byte(number)
	for i := len(digits) - 1; i >= 0; i-- {
		if digits[i] != '9' {
			digits[i]++
			return string(digits)
		}
		digits[i] = '0'
	}
	return "1" + string(digits)
}

func (v Version) with(numbers, pre []string) Version {
	text := strings.Join(numbers, ".")
	if strings.HasPrefix(v.text, "v") {
		text = "v" + text
	}
	if len(pre) > 0 {
		text += "-" + strings.Join(pre, ".")
	}
	return Version{text: text, numbers: numbers, pre: pre}
}
