// Package value holds the values of a dale file and the actions on them.
// It does not read the disk, the environment or the clock.
package value

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"

	"github.com/is-equal/dale/internal/diagnostic"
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
	parts []part
	items []Value
	// used counts the items in the memory of items, which a longer list can share. Only Add sets it.
	used   *atomic.Int64
	search diagnostic.Text
}

// A part with a secret name is shown as ${name}.
type part struct {
	text   diagnostic.Text
	secret string
	// isAnswer is for a yes or no about a secret, also when it goes into a text.
	isAnswer bool
}

// NewText is a text from outside: the screen hides a secret in it.
func NewText(s string) Value { return scalar(Text, diagnostic.Outside(s)) }

// NewWritten is a text that tasks.dale has.
func NewWritten(s string) Value { return scalar(Text, diagnostic.FromFile(s)) }

// NewOption takes one of the choices of a type, and never a text that nobody compared with them.
func NewOption(s string) Value { return scalar(Option, diagnostic.FromFile(s)) }

// NewNumber takes a number that is zero or more.
func NewNumber(n int64) Value { return scalar(Number, diagnostic.Outside(strconv.FormatInt(n, 10))) }

func NewBool(yes bool) Value {
	if yes {
		return scalar(YesNo, diagnostic.Say("yes"))
	}
	return scalar(YesNo, diagnostic.Say("no"))
}

func NewSecret(name, s string) Value { return NewText(s).Conceal(name) }

func NewList(items ...Value) Value {
	return build(List, body{items: slices.Clone(items)})
}

// textList gives a list of texts, all of them secret if one of the sources is, and all of them written if tasks.dale
// has every source.
func textList(texts []string, sources ...Value) Value {
	if allWritten(sources) {
		return build(List, body{items: manyTexts(texts, "", diagnostic.FromFile)})
	}
	return build(List, body{items: manyTexts(texts, firstSecret(sources), diagnostic.Outside)})
}

// manyTexts makes the items together, because one at a time takes three pieces of memory for each line of a large text.
// Equal items of one byte or none share their memory, because a text can give millions of them, as with extract /./g.
func manyTexts(texts []string, secret string, origin func(string) diagnostic.Text) []Value {
	items, long := make([]Value, len(texts)), 0
	for _, text := range texts {
		if len(text) > 1 {
			long++
		}
	}
	bodies, refs, parts := make([]body, long), make([]*body, long), make([]part, long)
	short := map[string]Value{}
	next := 0
	for i, text := range texts {
		if len(text) <= 1 {
			shared, seen := short[text]
			if !seen {
				shared = build(Text, body{parts: []part{{text: origin(text), secret: secret}}})
				short[text] = shared
			}
			items[i] = shared
			continue
		}
		parts[next] = part{text: origin(text), secret: secret}
		bodies[next].parts = parts[next : next+1 : next+1]
		refs[next] = &bodies[next]
		items[i] = Value{kind: Text, ref: &refs[next]}
		next++
	}
	return items
}

// NewFound gives the paths of a search for files, such as src/*.ts, so that a message can name it. A secret in the
// folder or in the pattern is in each path too. The disk has the paths, so they are never written in tasks.dale.
func NewFound(search diagnostic.Text, paths []string, folderAndPattern ...Value) Value {
	return build(List, body{items: manyTexts(paths, firstSecret(folderAndPattern), diagnostic.Outside), search: search})
}

// Search is empty for a list that does not come from NewFound.
func (v Value) Search() diagnostic.Text { return v.content().search }

func scalar(kind Kind, s diagnostic.Text) Value {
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
		return parts[0].text.Raw()
	}
	var b strings.Builder
	for _, p := range parts {
		b.WriteString(p.text.Raw())
	}
	return b.String()
}

// Text gives the form that a message can show, with the origin of each part.
func (v Value) Text() diagnostic.Text {
	if v.kind == Nil {
		return diagnostic.Say("nil")
	}
	if v.kind == List {
		items := make([]diagnostic.Text, len(v.content().items))
		for i, item := range v.content().items {
			items[i] = item.Text()
		}
		return diagnostic.Say("[<items>]", diagnostic.Join(items, ", "))
	}
	texts := make([]diagnostic.Text, len(v.content().parts))
	for i, p := range v.content().parts {
		texts[i] = p.text
		if p.secret != "" {
			texts[i] = Mark(p.secret)
		}
	}
	return diagnostic.Concat(texts...)
}

// Mark is what a message shows in the place of a value that it cannot show.
func Mark(name string) diagnostic.Text { return diagnostic.FromFile("${" + name + "}") }

func (v Value) String() string { return v.Text().String() }

// Format makes every verb of fmt show the same safe form.
func (v Value) Format(f fmt.State, _ rune) { _, _ = fmt.Fprint(f, v.String()) }

func (v Value) Number() int64 {
	n, _ := strconv.ParseInt(v.Reveal(), 10, 64)
	return n
}

func (v Value) Bool() bool { return v.Reveal() == "yes" }

// Items gives a copy of the items of a list.
func (v Value) Items() []Value {
	return slices.Clone(v.content().items)
}

// HasSecret tells whether a part of the value is a secret or comes from one.
func (v Value) HasSecret() bool { return v.secretName() != "" }

// Secrets gives each text that the screen has to hide in the output of programs. A yes or no only answers a question
// about a secret, and an empty text has nothing to hide. If the screen hid them, it would hide each "no" of a program.
func (v Value) Secrets() []string {
	var found []string
	for _, p := range v.content().parts {
		if p.secret != "" && !p.isAnswer && strings.TrimSpace(p.text.Raw()) != "" {
			found = append(found, p.text.Raw())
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
	return build(v.kind, body{parts: []part{{text: diagnostic.Outside(v.Reveal()), secret: name, isAnswer: v.kind == YesNo}}})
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

// derive keeps secret what an action takes from a secret, and keeps written what it takes only from the file. sources
// has each value that the result depends on.
func derive(result Value, sources ...Value) Value {
	if allWritten(sources) {
		return result.written()
	}
	return concealLike(result, sources...)
}

func allWritten(sources []Value) bool {
	return !slices.ContainsFunc(sources, func(source Value) bool { return !source.isWritten() })
}

// concealLike is derive for a result that also depends on something else, such as the disk.
func concealLike(result Value, sources ...Value) Value {
	if name := firstSecret(sources); name != "" {
		return result.Conceal(name)
	}
	return result
}

func firstSecret(sources []Value) string {
	for _, source := range sources {
		if name := source.secretName(); name != "" {
			return name
		}
	}
	return ""
}

// isWritten tells whether tasks.dale has all of the value.
func (v Value) isWritten() bool {
	content := v.content()
	return !slices.ContainsFunc(content.parts, func(p part) bool { return p.secret != "" || !p.text.IsFromDale() }) &&
		!slices.ContainsFunc(content.items, func(item Value) bool { return !item.isWritten() })
}

func (v Value) written() Value {
	if v.kind != List {
		return scalar(v.kind, diagnostic.FromFile(v.Reveal()))
	}
	items := v.Items()
	for i := range items {
		items[i] = items[i].written()
	}
	return NewList(items...)
}

// Concat joins the texts of a text with ${ } in it. Only the secret parts stay hidden.
func Concat(values ...Value) Value {
	var parts []part
	var plain []diagnostic.Text
	joinPlain := func() {
		if len(plain) > 0 {
			parts = append(parts, part{text: diagnostic.Concat(plain...)})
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
