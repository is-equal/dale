// The cases come from test/fixtures of github.com/npm/node-semver.
package version_test

import (
	"testing"

	"github.com/is-equal/dale/internal/language/version"
)

// The pre* actions of node-semver are a bump with a name here. Its pre* actions
// without a name have no form in dale.
func TestNodeSemverIncrementsThatDaleShares(t *testing.T) {
	const major, minor, patch, pre = version.Major, version.Minor, version.Patch, version.Prerelease
	cases := []bumpCase{
		{from: "1.0.0-1", step: major, want: "1.0.0"},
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
		{"alpha.0", "alpha.1"}, {"alpha.0.beta", "alpha.1.beta"}, {"alpha.10.0.beta", "alpha.10.1.beta"},
		{"alpha.10.beta.0", "alpha.10.beta.1"}, {"alpha.9.beta", "alpha.10.beta"},
	} {
		cases = append(cases,
			bumpCase{from: "1.2.3-" + c[0], step: pre, want: "1.2.3-" + c[1]},
			bumpCase{from: "1.2.3-" + c[0], step: pre, name: "alpha", want: "1.2.3-" + c[1]},
		)
	}
	checkBumps(t, cases)
}

func TestNodeSemverIncrementsWhereDaleDiffers(t *testing.T) {
	const major, pre = version.Major, version.Prerelease
	checkBumps(t, []bumpCase{
		// A new pre-release starts at 1. node-semver starts at 0, or has no number.
		{from: "1.2.0", step: major, name: "dev", want: "2.0.0-dev.1"},
		{from: "1.2.3-0", step: pre, name: "dev", want: "1.2.3-dev.1"},
		// node-semver gives dev.0, which is lower than dev.bar.
		{from: "1.2.3-dev.bar", step: pre, name: "dev", want: "1.2.3-dev.bar.1"},
	})
}
