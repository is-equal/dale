// The cases come from test/fixtures of github.com/npm/node-semver.
package version_test

import (
	"testing"

	"github.com/is-equal/dale/internal/version"
)

func TestNodeSemverComparisonsHold(t *testing.T) {
	for _, c := range [][2]string{
		{"0.0.0", "0.0.0-foo"}, {"0.0.1", "0.0.0"}, {"1.0.0", "0.9.9"}, {"0.10.0", "0.9.0"}, {"0.99.0", "0.10.0"},
		{"2.0.0", "1.2.3"}, {"v0.0.0", "0.0.0-foo"}, {"v0.0.1", "0.0.0"}, {"v1.0.0", "0.9.9"}, {"v0.10.0", "0.9.0"},
		{"v0.99.0", "0.10.0"}, {"v2.0.0", "1.2.3"}, {"0.0.0", "v0.0.0-foo"}, {"0.0.1", "v0.0.0"}, {"1.0.0", "v0.9.9"},
		{"0.10.0", "v0.9.0"}, {"0.99.0", "v0.10.0"}, {"2.0.0", "v1.2.3"}, {"1.2.3", "1.2.3-asdf"}, {"1.2.3", "1.2.3-4"},
		{"1.2.3", "1.2.3-4-foo"}, {"1.2.3-5-foo", "1.2.3-5"}, {"1.2.3-5", "1.2.3-4"}, {"1.2.3-5-foo", "1.2.3-5-Foo"},
		{"3.0.0", "2.7.2+asdf"}, {"1.2.3-a.10", "1.2.3-a.5"}, {"1.2.3-a.b", "1.2.3-a.5"}, {"1.2.3-a.b", "1.2.3-a"},
		{"1.2.3-a.b.c.10.d.5", "1.2.3-a.b.c.5.d.100"}, {"1.2.3-r2", "1.2.3-r100"}, {"1.2.3-r100", "1.2.3-R2"},
	} {
		if version.Compare(parse(t, c[0]), parse(t, c[1])) != 1 {
			t.Errorf("%s is not greater than %s", c[0], c[1])
		}
	}
}

func TestNodeSemverEqualitiesHold(t *testing.T) {
	for _, c := range [][2]string{
		{"1.2.3", "v1.2.3"}, {"1.2.3", " v1.2.3"}, {"1.2.3-0", "v1.2.3-0"}, {"1.2.3-0", " v1.2.3-0"},
		{"1.2.3-1", "v1.2.3-1"}, {"1.2.3-1", " v1.2.3-1"}, {"1.2.3-beta", "v1.2.3-beta"}, {"1.2.3-beta", " v1.2.3-beta"},
		{"1.2.3-beta+build", "1.2.3-beta+otherbuild"}, {"1.2.3+build", "1.2.3+otherbuild"},
		{"  v1.2.3+build", "1.2.3+otherbuild"},
	} {
		if version.Compare(parse(t, c[0]), parse(t, c[1])) != 0 {
			t.Errorf("%s is not equal to %s", c[0], c[1])
		}
	}
}

// node-semver accepts these. dale does not, because a version is the whole text.
func TestNodeSemverFormsWithEqualsSignOrInnerSpaceAreRejected(t *testing.T) {
	for _, text := range []string{
		"=1.2.3", "v 1.2.3", "= 1.2.3", " =1.2.3", " v 1.2.3", " = 1.2.3", " = 1.2.3+otherbuild", "1.2.3tag",
	} {
		if _, err := version.Parse(text); kind(err) != version.NotVersion {
			t.Errorf("Parse(%q) error = %v, want not-version", text, err)
		}
	}
}

// The pre* actions of node-semver are a bump with a name here. Its pre* actions
// without a name have no form in dale.
func TestNodeSemverIncrementsThatDaleShares(t *testing.T) {
	const major, minor, patch, pre, release = version.Major, version.Minor, version.Patch, version.Prerelease, version.Release
	cases := []bumpCase{
		{from: "1.2.3", step: major, want: "2.0.0"},
		{from: "1.2.3", step: minor, want: "1.3.0"},
		{from: "1.2.3", step: patch, want: "1.2.4"},
		{from: "1.2.3-tag", step: major, want: "2.0.0"},
		{from: "1.2.0-0", step: patch, want: "1.2.0"},
		{from: "1.2.3-4", step: major, want: "2.0.0"},
		{from: "1.2.3-4", step: minor, want: "1.3.0"},
		{from: "1.2.3-4", step: patch, want: "1.2.3"},
		{from: "1.2.3-alpha.0.beta", step: major, want: "2.0.0"},
		{from: "1.2.3-alpha.0.beta", step: minor, want: "1.3.0"},
		{from: "1.2.3-alpha.0.beta", step: patch, want: "1.2.3"},
		{from: "1.2.0-1", step: minor, want: "1.2.0"},
		{from: "1.0.0-1", step: major, want: "1.0.0"},
		{from: "1.0.0-1", step: release, want: "1.0.0"},
		{from: "1.2.0-1", step: release, want: "1.2.0"},
		{from: "1.2.3-1", step: release, want: "1.2.3"},
		{from: "1.2.3", step: release, fail: version.NotPrerelease},
		{from: "1.2.3-0", step: pre, want: "1.2.3-1"},
		{from: "1.0.0-rc.1+build.4", step: pre, want: "1.0.0-rc.2"},
		{from: "3.0.0-alpha.beta.5.4", step: pre, want: "3.0.0-alpha.beta.5.5"},
		{from: "1.2.3-dev.bar", step: pre, want: "1.2.3-dev.bar.1"},
		{from: "1.2.0", step: patch, name: "dev", want: "1.2.1-dev.1"},
		{from: "1.2.0-1", step: patch, name: "dev", want: "1.2.1-dev.1"},
		{from: "1.2.0", step: minor, name: "dev", want: "1.3.0-dev.1"},
	}
	// Each of these is raised the same way with and without its name.
	for _, c := range [][2]string{
		{"alpha.0", "alpha.1"}, {"alpha.1", "alpha.2"}, {"alpha.2", "alpha.3"},
		{"alpha.0.beta", "alpha.1.beta"}, {"alpha.1.beta", "alpha.2.beta"}, {"alpha.2.beta", "alpha.3.beta"},
		{"alpha.10.0.beta", "alpha.10.1.beta"}, {"alpha.10.1.beta", "alpha.10.2.beta"}, {"alpha.10.2.beta", "alpha.10.3.beta"},
		{"alpha.10.beta.0", "alpha.10.beta.1"}, {"alpha.10.beta.1", "alpha.10.beta.2"}, {"alpha.10.beta.2", "alpha.10.beta.3"},
		{"alpha.9.beta", "alpha.10.beta"}, {"alpha.10.beta", "alpha.11.beta"}, {"alpha.11.beta", "alpha.12.beta"},
	} {
		cases = append(cases,
			bumpCase{from: "1.2.3-" + c[0], step: pre, want: "1.2.3-" + c[1]},
			bumpCase{from: "1.2.3-" + c[0], step: pre, name: "alpha", want: "1.2.3-" + c[1]},
		)
	}
	checkBumps(t, cases)
}

func TestNodeSemverIncrementsWhereDaleDiffers(t *testing.T) {
	const major, minor, patch, pre = version.Major, version.Minor, version.Patch, version.Prerelease
	checkBumps(t, []bumpCase{
		// A new pre-release starts at 1. node-semver starts at 0, or has no number.
		{from: "1.2.0", step: patch, name: "dev", want: "1.2.1-dev.1"},
		{from: "1.2.3-1", step: minor, name: "dev", want: "1.3.0-dev.1"},
		{from: "1.2.0", step: major, name: "dev", want: "2.0.0-dev.1"},
		{from: "1.2.3-1", step: major, name: "dev", want: "2.0.0-dev.1"},
		{from: "1.2.3-0", step: pre, name: "dev", want: "1.2.3-dev.1"},
		{from: "1.2.3-alpha.0.beta", step: pre, name: "dev", want: "1.2.3-dev.1"},
		{from: "1.2.0-1", step: pre, name: "alpha", want: "1.2.0-alpha.1"},
		// A final version has no pre-release to raise. node-semver raises the patch.
		{from: "1.2.4", step: pre, fail: version.NotPrerelease},
		{from: "1.2.4", step: pre, name: "dev", fail: version.NotPrerelease},
		// node-semver gives dev.0, which is lower than dev.bar.
		{from: "1.2.3-dev.bar", step: pre, name: "dev", want: "1.2.3-dev.bar.1"},
		// A name is one identifier that is not a number.
		{from: "3.0.0-alpha.beta.5.4", step: pre, name: "alpha.beta", fail: version.BadName},
		{from: "1.2.3-1.0", step: pre, name: "1", fail: version.BadName},
	})
}
