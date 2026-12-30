package check

import (
	"slices"
	"strconv"
	"strings"

	"github.com/is-equal/dale/internal/diagnostic"
	"github.com/is-equal/dale/internal/language/syntax"
	"github.com/is-equal/dale/internal/language/value"
	"github.com/is-equal/dale/internal/language/version"
)

// Type is the type of a value. The language type secret is a TextType with Secret, because what comes from a
// secret can also be a list or a json.
type Type struct {
	// Kind is never SecretType. UnknownType appears only after an error, and in the list [].
	Kind syntax.Kind
	// List tells whether it is a list of the kind.
	List bool
	// Options has the options of a ChoiceType. It is nil for @system_name, whose list is open. A TextType has them if
	// a list of a choice got a text: then a question about an item can have an option or a text.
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
	// ReadyValue is a value that dale gives, such as @root.
	ReadyValue
	// Option is an option of a choice, and not the name of a value.
	Option
)

// Meaning is what a name stands for in one place.
type Meaning struct {
	Role Role
	Type Type
}

var (
	textType    = Type{Kind: syntax.TextType}
	numberType  = Type{Kind: syntax.NumberType}
	versionType = Type{Kind: syntax.VersionType}
	jsonType    = Type{Kind: syntax.JSONType}
	yesNoType   = Type{Kind: syntax.YesNoType}
	unknownType = Type{Kind: syntax.UnknownType}
)

func (t Type) unknown() bool { return t.Kind == syntax.UnknownType && !t.List }

func listOf(t Type) Type {
	t.List = true
	return t
}

func choiceOf(options ...string) Type { return Type{Kind: syntax.ChoiceType, Options: options} }

func itemOf(t Type) Type {
	t.List = false
	return t
}

func (t Type) hiddenLike(other Type) Type {
	t.Secret = t.Secret || other.Secret
	return t
}

// String gives the name of the type as the errors write it.
func (t Type) String() string {
	name := map[syntax.Kind]string{
		syntax.TextType: "text", syntax.NumberType: "number", syntax.VersionType: "version", syntax.JSONType: "json",
		syntax.YesNoType: "yes or no", syntax.ChoiceType: "choice",
	}[t.Kind]
	if t.Secret && t.Kind == syntax.TextType {
		name = "secret"
	}
	if t.List && name == "" {
		return "list"
	}
	if t.List {
		return "list of " + name
	}
	return name
}

// unify gives the type that holds the values of both types. A choice is also a text, but not the other way.
func unify(a, b Type) (Type, bool) {
	result := a.hiddenLike(b)
	result.CanBeNil = a.CanBeNil || b.CanBeNil
	if a.unknown() || b.unknown() {
		result.Kind, result.List, result.Options = syntax.UnknownType, false, nil
		return result, true
	}
	if a.List != b.List {
		return result, false
	}
	if a.Kind == syntax.UnknownType {
		result.Kind, result.Options = b.Kind, b.Options
		return result, true
	}
	if b.Kind == syntax.UnknownType {
		return result, true
	}
	if a.Kind == syntax.ChoiceType && b.Kind == syntax.ChoiceType {
		result.Options = bothOptions(a.Options, b.Options)
		return result, true
	}
	if isWords(a.Kind) && isWords(b.Kind) {
		result.Kind, result.Options = syntax.TextType, nil
		if a.Kind == b.Kind {
			result.Options = a.Options
		}
		return result, true
	}
	return result, a.Kind == b.Kind
}

func bothOptions(a, b []string) []string {
	if a == nil || b == nil {
		return nil
	}
	all := slices.Clone(a)
	for _, option := range b {
		if !slices.Contains(all, option) {
			all = append(all, option)
		}
	}
	return all
}

func isWords(kind syntax.Kind) bool {
	return kind == syntax.TextType || kind == syntax.ChoiceType
}

// options joins the options of a choice, as in "macos, linux or windows".
func (t Type) options() string {
	last := len(t.Options) - 1
	if last < 1 {
		return strings.Join(t.Options, "")
	}
	return strings.Join(t.Options[:last], ", ") + " or " + t.Options[last]
}

// accepts says what a param or a variable takes, for the cause of a wrong value.
func (t Type) accepts(name string) string {
	if t.List {
		return name + " accepts a " + t.String()
	}
	switch t.Kind {
	case syntax.NumberType:
		return name + " accepts a whole number"
	case syntax.VersionType:
		return "a version starts with a number, like 1.2.3"
	case syntax.YesNoType:
		return name + " accepts yes, no"
	case syntax.ChoiceType:
		return name + " accepts " + strings.Join(t.Options, ", ")
	}
	return name + " accepts a " + t.String()
}

// asWritten gives a wrong value for an error. A wrong option has no quotes there, because its quotes change nothing.
func (t Type) asWritten(raw string) string {
	if word := strings.Trim(raw, `"`); t.Kind == syntax.ChoiceType && !t.List && syntax.IsWord(word) {
		return word
	}
	return raw
}

// nearest gives the option that a person could have wanted with a wrong value, or nothing.
func (t Type) nearest(written string) string {
	written = strings.Trim(written, `"`)
	if t.List {
		return ""
	}
	if t.Kind == syntax.YesNoType {
		return map[string]string{"yes": "yes", "no": "no", "true": "yes", "false": "no"}[strings.ToLower(written)]
	}
	return diagnostic.Nearest(written, t.Options)
}

// wordsOf gives each value of a choice or of a yes or no, and nothing for another type.
func wordsOf(t Type) []string {
	if t.Kind == syntax.YesNoType {
		return []string{"yes", "no"}
	}
	return t.Options
}

// acceptsOutside is accepts for a value of the call or of the environment, where a yes or no has more forms than in the file.
func (t Type) acceptsOutside(name string) string {
	if t.Kind == syntax.YesNoType && !t.List {
		return name + " accepts yes, no, true, false, 1, 0"
	}
	return t.accepts(name)
}

// readsVariable is reads for a variable of the environment, where a yes or no also takes true, false, 1 and 0.
func (t Type) readsVariable(text string) bool {
	if t.Kind == syntax.YesNoType {
		text = value.YesOrNo(text)
	}
	return t.reads(text)
}

// canBecome tells whether at least one value of the type can be read in another one. Only the run knows what a text has.
func (t Type) canBecome(want Type) bool {
	words := wordsOf(t)
	switch {
	case t.unknown() || want.unknown() || t.Kind == syntax.TextType || want.Kind == syntax.TextType:
		return true
	case words != nil:
		return slices.ContainsFunc(words, want.readsVariable)
	}
	return t.Kind == want.Kind || t.Kind == syntax.ChoiceType
}

// reads tells whether a text that the file writes can be read in the type. A json is read only by the run.
func (t Type) reads(text string) bool {
	text = strings.TrimSpace(text)
	switch t.Kind {
	case syntax.NumberType:
		if strings.Trim(text, "0123456789") != "" {
			return false
		}
		_, err := strconv.ParseInt(text, 10, 64)
		return err == nil
	case syntax.VersionType:
		_, err := version.Parse(text)
		return err == nil
	case syntax.YesNoType:
		return text == "yes" || text == "no"
	case syntax.ChoiceType:
		return t.Options == nil || slices.Contains(t.Options, text)
	}
	return true
}
