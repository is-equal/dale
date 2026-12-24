package syntax

// LanguageVersion is a version of the language. Versions compare with < and >.
type LanguageVersion int

const (
	V01 LanguageVersion = iota
	V02
	V03
	V04
)

// CurrentVersion is the version that this program runs. A form of a later version is an error.
const CurrentVersion = V01

func (v LanguageVersion) String() string {
	return [...]string{"0.1", "0.2", "0.3", "0.4"}[v]
}
