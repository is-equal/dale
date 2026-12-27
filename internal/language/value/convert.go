package value

import (
	"errors"
	"slices"
	"strconv"
	"strings"

	"github.com/is-equal/dale/internal/diagnostic"
)

// Type is the type that a file writes, such as "number", "a or b" or "list of secret".
type Type struct {
	Kind    Kind
	Items   Kind     // the type of the items of a list
	Options []string // the choices of an Option
}

const blanks = " \t\r\n"

// Read reads a text, or each item of a list, in a type. The name hides a value of the type secret.
func Read(name string, to Type, from Value) (Value, error) {
	if to.Kind != List {
		return readScalar(name, to.Kind, to.Options, from)
	}
	items := from.Items()
	for i, item := range items {
		read, err := readScalar(name, to.Items, to.Options, item)
		if err != nil {
			if e, ok := errors.AsType[*Error](err); ok {
				e.Item = i + 1
			}
			return Value{}, err
		}
		items[i] = read
	}
	return build(List, body{items: items, search: from.Search()}), nil
}

// ReadEnv reads the text of an environment variable, or the default of one or of a param. A yes or no also accepts true, false, 1 and 0.
func ReadEnv(name string, to Type, from Value) (Value, error) {
	if to.Kind == YesNo {
		if text := from.Reveal(); YesOrNo(text) != text {
			from = derive(NewText(YesOrNo(text)), from)
		}
	}
	return Read(name, to, from)
}

// YesOrNo gives yes or no for the words that other programs use, and any other text as it is.
func YesOrNo(text string) string {
	switch strings.Trim(text, blanks) {
	case "true", "1":
		return "yes"
	case "false", "0":
		return "no"
	}
	return text
}

func readScalar(name string, kind Kind, options []string, from Value) (Value, error) {
	switch kind {
	case Text:
		return Concat(from), nil
	case Secret:
		return Concat(from).Conceal(name), nil
	case Number:
		n, err := parseNumber(from)
		if err != nil {
			return Value{}, err
		}
		return derive(NewNumber(n), from), nil
	case YesNo:
		text := strings.Trim(from.Reveal(), blanks)
		if text != "yes" && text != "no" {
			return Value{}, notOneOf(from, []string{"yes", "no"})
		}
		return derive(NewBool(text == "yes"), from), nil
	case Option:
		text := strings.Trim(from.Reveal(), blanks)
		if !slices.Contains(options, text) {
			return Value{}, notOneOf(from, options)
		}
		return derive(NewOption(text), from), nil
	}
	return Value{}, failure(diagnostic.TooEarly, from)
}

func notOneOf(from Value, options []string) error {
	e := failure(diagnostic.NotAValueOf, from)
	e.Options = options
	return e
}

func parseNumber(from Value) (int64, error) {
	text := strings.Trim(from.Reveal(), blanks)
	if !isDigits(text) {
		return 0, failure(diagnostic.NotNumber, from)
	}
	n, err := strconv.ParseInt(text, 10, 64)
	if err != nil {
		return 0, failure(diagnostic.TooBig, from)
	}
	return n, nil
}

func isDigits(s string) bool {
	return s != "" && strings.Trim(s, "0123456789") == ""
}
