// Package value holds the values of a dale file and the actions on them.
// It does not read the disk, the environment or the clock.
package value

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
)

type Kind uint8

const (
	Nil Kind = iota
	Text
	Number
	YesNo
	Option
	List
	Secret // a declared type only: a secret value has the kind Text
	Version
)

// Value is immutable. The zero Value is nil.
//
// The content is behind two pointers because fmt does not call String on an unexported field of
// another struct. It follows one pointer there and prints the content, but two print an address.
type Value struct {
	kind Kind
	ref  **body
}

type body struct {
	parts  []part
	items  []Value
	search string
}

// A part with a secret name is shown as ${name}.
type part struct {
	text   string
	secret string
}

func NewText(s string) Value { return scalar(Text, s) }

func NewOption(s string) Value { return scalar(Option, s) }

// NewNumber takes a number that is zero or more.
func NewNumber(n int64) Value { return scalar(Number, strconv.FormatInt(n, 10)) }

func NewBool(yes bool) Value {
	if yes {
		return scalar(YesNo, "yes")
	}
	return scalar(YesNo, "no")
}

func NewSecret(name, s string) Value { return NewText(s).Conceal(name) }

func NewList(items ...Value) Value {
	return build(List, body{items: slices.Clone(items)})
}

// NewFound gives the paths of a search for files, such as src/*.ts, so that a message can name it. A secret in the
// folder or in the pattern is in each path too.
func NewFound(search string, paths []string, folderAndPattern ...Value) Value {
	found := build(List, body{items: textList(paths).content().items, search: search})
	return derive(found, folderAndPattern...)
}

// Search is empty for a list that does not come from NewFound.
func (v Value) Search() string { return v.content().search }

func scalar(kind Kind, s string) Value {
	return build(kind, body{parts: []part{{text: s}}})
}

func build(kind Kind, content body) Value {
	pointer := &content
	return Value{kind: kind, ref: &pointer}
}

func (v Value) content() body {
	if v.ref == nil {
		return body{}
	}
	return **v.ref
}

func (v Value) Kind() Kind { return v.kind }

// Reveal gives the real content, also of a secret. Use it for a program, a file or a
// comparison, never for a message.
func (v Value) Reveal() string {
	parts := v.content().parts
	if len(parts) == 1 {
		return parts[0].text
	}
	var b strings.Builder
	for _, p := range parts {
		b.WriteString(p.text)
	}
	return b.String()
}

// String gives the form that a message can show.
func (v Value) String() string {
	if v.kind == Nil {
		return "nil"
	}
	if v.kind == List {
		items := make([]string, len(v.content().items))
		for i, item := range v.content().items {
			items[i] = item.String()
		}
		return "[" + strings.Join(items, ", ") + "]"
	}
	var b strings.Builder
	for _, p := range v.content().parts {
		if p.secret != "" {
			b.WriteString("${" + p.secret + "}")
			continue
		}
		b.WriteString(p.text)
	}
	return b.String()
}

// Format makes every verb of fmt show the same safe form.
func (v Value) Format(f fmt.State, _ rune) { fmt.Fprint(f, v.String()) }

func (v Value) Number() int64 {
	n, _ := strconv.ParseInt(v.Reveal(), 10, 64)
	return n
}

func (v Value) Bool() bool { return v.Reveal() == "yes" }

// Items gives a copy of the items of a list.
func (v Value) Items() []Value {
	return slices.Clone(v.content().items)
}

// Secrets gives each secret text in the value, so that the screen can hide it in the output of
// programs.
func (v Value) Secrets() []string {
	var found []string
	for _, p := range v.content().parts {
		if p.secret != "" {
			found = append(found, p.text)
		}
	}
	for _, item := range v.content().items {
		found = append(found, item.Secrets()...)
	}
	return found
}

// Conceal gives the same value, all of it secret under this name.
func (v Value) Conceal(name string) Value {
	if v.kind == Nil {
		return v
	}
	if v.kind == List {
		items := v.Items()
		for i := range items {
			items[i] = items[i].Conceal(name)
		}
		return build(List, body{items: items, search: v.Search()})
	}
	return build(v.kind, body{parts: []part{{text: v.Reveal(), secret: name}}})
}

func (v Value) secretName() string {
	for _, p := range v.content().parts {
		if p.secret != "" {
			return p.secret
		}
	}
	for _, item := range v.content().items {
		if name := item.secretName(); name != "" {
			return name
		}
	}
	return ""
}

// derive keeps secret what an action takes from a secret.
func derive(result Value, sources ...Value) Value {
	for _, source := range sources {
		if name := source.secretName(); name != "" {
			return result.Conceal(name)
		}
	}
	return result
}

// Concat joins the texts of a text with ${ } in it. Only the secret parts stay hidden.
func Concat(values ...Value) Value {
	var parts []part
	var plain []string
	joinPlain := func() {
		if len(plain) > 0 {
			parts = append(parts, part{text: strings.Join(plain, "")})
			plain = nil
		}
	}
	for _, v := range values {
		for _, p := range v.content().parts {
			if p.secret == "" {
				// One part for each piece doubles the parts in a line such as b = "${a}${a}".
				plain = append(plain, p.text)
				continue
			}
			joinPlain()
			parts = append(parts, p)
		}
	}
	joinPlain()
	return build(Text, body{parts: parts})
}
