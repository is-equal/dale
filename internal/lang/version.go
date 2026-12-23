package lang

// Version is a version of the language. Versions compare with < and >.
type Version int

const (
	V01 Version = iota
	V02
	V03
	V04
)

// Current is the version that this program runs. A form of a later version is an error.
const Current = V01

func (v Version) String() string {
	return [...]string{"0.1", "0.2", "0.3", "0.4"}[v]
}
