package value

import (
	"math"

	"github.com/is-equal/dale/internal/diagnostic"
)

type Op uint8

const (
	Plus Op = iota
	Minus
	Times
	Divide
	Remainder
	Power
)

// Calc does one calculation with whole numbers from 0 to the largest of 64 bits.
func Calc(op Op, left, right Value) (Value, error) {
	n, id := calculate(op, left.Number(), right.Number())
	if id == "" {
		return derive(NewNumber(n), left, right), nil
	}
	if id == diagnostic.DivideZero {
		return Value{}, failure(id, right)
	}
	return Value{}, &Error{ID: id}
}

// calculate takes two numbers that are zero or more, and gives the id of the error.
func calculate(op Op, a, b int64) (int64, diagnostic.ID) {
	switch op {
	case Plus:
		if a > math.MaxInt64-b {
			return 0, diagnostic.TooBig
		}
		return a + b, ""
	case Minus:
		if b > a {
			return 0, diagnostic.BelowZero
		}
		return a - b, ""
	case Times:
		return times(a, b)
	case Divide, Remainder:
		return divide(op, a, b)
	}
	return power(a, b)
}

func times(a, b int64) (int64, diagnostic.ID) {
	if b != 0 && a > math.MaxInt64/b {
		return 0, diagnostic.TooBig
	}
	return a * b, ""
}

func divide(op Op, a, b int64) (int64, diagnostic.ID) {
	if b == 0 {
		return 0, diagnostic.DivideZero
	}
	if op == Divide {
		return a / b, ""
	}
	return a % b, ""
}

func power(base, exponent int64) (int64, diagnostic.ID) {
	if exponent == 0 {
		return 1, ""
	}
	if base <= 1 {
		return base, ""
	}
	result := int64(1)
	for range exponent {
		var id diagnostic.ID
		if result, id = times(result, base); id != "" {
			return 0, id
		}
	}
	return result, ""
}
