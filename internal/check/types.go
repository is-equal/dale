package check

import "github.com/is-equal/dale/internal/syntax"

// Type is the type of a value. The language type secret is a TextType with Secret, because what comes from a
// secret can also be a list or a json.
type Type struct {
	// Kind is never SecretType. UnknownType appears only after an error.
	Kind syntax.Kind
	// List tells whether it is a list of the kind.
	List bool
	// Options has the options of a ChoiceType.
	Options []string
	// Secret tells whether dale hides the value in all that it writes.
	Secret bool
	// CanBeNil tells whether the value can be nil in this place.
	CanBeNil bool
}

// Role is what a name stands for.
type Role int

const (
	// UnknownRole appears only after an error.
	UnknownRole Role = iota
	// LocalValue is a value of the task or of the function, also the name of a for.
	LocalValue
	ParamValue
	TopValue
	// EnvValue is a variable of the environment, declared or changed in the file.
	EnvValue
	// ReadyValue is a value that dale gives, such as root.
	ReadyValue
	// Option is an option of a choice, and not the name of a value.
	Option
)

// Meaning is what a name stands for in one place.
type Meaning struct {
	Role Role
	Type Type
}
