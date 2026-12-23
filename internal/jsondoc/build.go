package jsondoc

import (
	"encoding/json/jsontext"
	"strconv"
	"strings"
)

// JSON is one value on a single line, made only by the functions of this package.
type JSON string

const NullJSON JSON = "null"

type Field struct {
	Name  string
	Value JSON
}

func FromText(text string) (JSON, error) {
	quoted, err := jsontext.AppendQuote(nil, text)
	if err != nil {
		return "", &Error{Code: NotJSON, Reason: "the text is not UTF-8"}
	}
	return JSON(quoted), nil
}

// FromNumber takes the digits of a dale number. JSON has no zeros at the left.
func FromNumber(digits string) (JSON, error) {
	trimmed := strings.TrimLeft(digits, "0")
	if trimmed == "" && digits != "" {
		trimmed = "0"
	}
	if trimmed == "" || strings.Trim(trimmed, "0123456789") != "" {
		return "", &Error{Code: NotJSON, Reason: "not a number"}
	}
	return JSON(trimmed), nil
}

func FromBool(yes bool) JSON { return JSON(strconv.FormatBool(yes)) }

// FromJSON checks a text that says it is JSON, and keeps its strings and numbers as written.
func FromJSON(text []byte) (JSON, error) {
	doc, err := ParseValue(text)
	if err != nil {
		return "", err
	}
	value := jsontext.Value(doc.src)
	if err := value.Compact(); err != nil {
		return "", &Error{Code: NotJSON, Reason: err.Error()}
	}
	return JSON(value), nil
}

func NewList(items ...JSON) JSON {
	parts := make([]string, len(items))
	for i, item := range items {
		parts[i] = string(item)
	}
	return JSON("[" + strings.Join(parts, ",") + "]")
}

func NewObject(fields ...Field) (JSON, error) {
	parts := make([]string, len(fields))
	seen := map[string]bool{}
	for i, f := range fields {
		if seen[f.Name] {
			return "", &Error{Code: DuplicateKey, Name: f.Name}
		}
		seen[f.Name] = true
		name, err := FromText(f.Name)
		if err != nil {
			return "", err
		}
		parts[i] = string(name) + ":" + string(f.Value)
	}
	return JSON("{" + strings.Join(parts, ",") + "}"), nil
}
