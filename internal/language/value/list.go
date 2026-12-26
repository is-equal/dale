package value

import (
	"cmp"
	"iter"
	"slices"
	"strings"
	"sync/atomic"

	"github.com/is-equal/dale/internal/diagnostic"
)

// Add gives the list with one more item. The old list does not change. The new one uses the memory after the old one, or
// a for that adds each item costs the square of the size. Only the first Add to a list takes that place, also with two
// tasks at the same time, so no list sees an item of another one.
func Add(list, item Value) Value {
	old := list.content()
	size := len(old.items)
	if old.used != nil && size < cap(old.items) && old.used.CompareAndSwap(int64(size), int64(size+1)) {
		return build(List, body{items: append(old.items, item), used: old.used})
	}
	used := &atomic.Int64{}
	used.Store(int64(size + 1))
	return build(List, body{items: append(slices.Clone(old.items), item), used: used})
}

// Join keeps each secret item hidden inside the joined text.
func Join(list, separator Value) Value {
	var pieces []Value
	for i, item := range list.Items() {
		if i > 0 {
			pieces = append(pieces, separator)
		}
		pieces = append(pieces, item)
	}
	return Concat(pieces...)
}

// Item gives the item at a position that counts from 0.
func Item(list, position Value) (Value, error) {
	items := list.Items()
	index := position.Number()
	if index < 0 || index >= int64(len(items)) {
		return Value{}, &Error{ID: diagnostic.NoItem, Index: index, Size: len(items)}
	}
	return concealLike(items[index], position), nil
}

func Size(list Value) Value { return derive(NewNumber(int64(len(list.Items()))), list) }

// ListContains compares whole items.
func ListContains(list, item Value) Value {
	found := slices.ContainsFunc(list.Items(), func(other Value) bool { return Equal(other, item) })
	return derive(NewBool(found), list, item)
}

// Sort goes from the smallest to the largest: numbers by size, texts by code point.
func Sort(list Value) (Value, error) {
	items := list.Items()
	if slices.ContainsFunc(items, func(v Value) bool { return v.kind == YesNo }) {
		return Value{}, failure(diagnostic.NoSort, list)
	}
	slices.SortStableFunc(items, Compare)
	return NewList(items...), nil
}

func Equal(a, b Value) bool {
	if a.kind == Nil || b.kind == Nil {
		return a.kind == b.kind
	}
	if a.kind == List || b.kind == List {
		return a.kind == b.kind && slices.EqualFunc(a.Items(), b.Items(), Equal)
	}
	return a.Reveal() == b.Reveal()
}

// Compare orders two numbers, or two texts.
func Compare(a, b Value) int {
	if a.kind == Number && b.kind == Number {
		return cmp.Compare(a.Number(), b.Number())
	}
	return strings.Compare(a.Reveal(), b.Reveal())
}

// Range is "from to to" in a for. Both count, and there is none when from is larger. It gives one
// number at a time, because the range can be larger than the memory.
func Range(from, to Value) iter.Seq[Value] {
	first, last := from.Number(), to.Number()
	return func(yield func(Value) bool) {
		if first > last {
			return
		}
		for n := first; ; n++ {
			if !yield(derive(NewNumber(n), from, to)) || n == last {
				return
			}
		}
	}
}
