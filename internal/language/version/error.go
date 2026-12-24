package version

import "fmt"

// Kind says why an operation failed. Where the table of errors of dale has the
// case, the value is its id.
type Kind string

const (
	NotVersion    Kind = "not-version"
	NotWildcard   Kind = "not-wildcard"
	ThreeNumbers  Kind = "bump-three"
	NotPrerelease Kind = "not-prerelease"
	BumpBack      Kind = "bump-back"
	BadName       Kind = "bad-name"
	NameOnRelease Kind = "name-on-release"
	TooBig        Kind = "too-big"
)

// Error holds the data of a failure. The caller writes the message for the person.
type Error struct {
	Kind Kind
	Text string // the text or the version that failed
	From string // BumpBack: the current pre-release
	To   string // BumpBack, BadName, NameOnRelease: the name that was asked
	Zero string // ThreeNumbers: the number that starts with a zero, such as 04, if that is the cause
}

func (e *Error) Error() string {
	return fmt.Sprintf("version: %s: %q", e.Kind, e.Text)
}
