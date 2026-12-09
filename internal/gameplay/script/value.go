// Package script is the scenario script interpreter (S08 §3, g1): an AST
// interpreter with persistent child cursors and run codes 1/0/2/-1, WAIT
// continuations, a global pause_script deadline and a built-in registry the
// engine fills through the Host interface.
package script

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	fscript "joanofarc/internal/format/script"
)

// Value is a typed script value: int (T=Int), float (T=Float) or string.
type Value struct {
	T fscript.ResultType
	I int
	F float64
	S string
}

// Int, Float and Str build values.
func Int(i int) Value       { return Value{T: fscript.Int, I: int(int32(i))} }
func Float(f float64) Value { return Value{T: fscript.Float, F: float64(float32(f))} }
func Str(s string) Value    { return Value{T: fscript.String, S: s} }

// Bool is Int(1) or Int(0).
func Bool(b bool) Value {
	if b {
		return Int(1)
	}
	return Int(0)
}

// Truth is the if-condition rule (0x6456F0): int != 0, float != 0.0, string non-empty.
func (v Value) Truth() bool {
	switch v.T {
	case fscript.Float:
		return v.F != 0
	case fscript.String:
		return len(v.S) > 0
	}
	return v.I != 0
}

// AsInt converts a numeric value to int (float truncates); strings give atoi.
func (v Value) AsInt() int {
	switch v.T {
	case fscript.Float:
		return int(int32(v.F))
	case fscript.String:
		return atoi(v.S)
	}
	return v.I
}

// AsFloat converts to float.
func (v Value) AsFloat() float64 {
	switch v.T {
	case fscript.Float:
		return v.F
	case fscript.String:
		var f float64
		fmt.Sscanf(strings.TrimSpace(v.S), "%g", &f)
		return f
	}
	return float64(v.I)
}

// AsString renders a value as text (strings unchanged).
func (v Value) AsString() string {
	switch v.T {
	case fscript.Float:
		return strconv.FormatFloat(v.F, 'g', -1, 32)
	case fscript.String:
		return v.S
	}
	return fmt.Sprintf("%d", v.I)
}

func (v Value) String() string {
	if v.T == fscript.String {
		return fmt.Sprintf("%q", v.S)
	}
	return v.AsString()
}

func atoi(s string) int {
	var n int
	fmt.Sscanf(strings.TrimSpace(s), "%d", &n)
	return n
}

// coerce converts v to type t (assignment to a typed variable, built-in results).
func coerce(v Value, t fscript.ResultType) Value {
	if v.T == t {
		return v
	}
	switch t {
	case fscript.Int:
		return Int(v.AsInt())
	case fscript.Float:
		return Float(v.AsFloat())
	}
	return Str(v.AsString())
}

// zero is the zero value of type t.
func zero(t fscript.ResultType) Value {
	switch t {
	case fscript.Float:
		return Float(0)
	case fscript.String:
		return Str("")
	}
	return Int(0)
}

// Args are the evaluated arguments of a built-in call (after the name).
// Accessors return zero values for missing arguments.
type Args []Value

// Int returns argument i as an int.
func (a Args) Int(i int) int {
	if i < len(a) {
		return a[i].AsInt()
	}
	return 0
}

// Float returns argument i as a float.
func (a Args) Float(i int) float64 {
	if i < len(a) {
		return a[i].AsFloat()
	}
	return 0
}

// Str returns argument i as a string.
func (a Args) Str(i int) string {
	if i < len(a) {
		return a[i].AsString()
	}
	return ""
}

var errMismatch = fmt.Errorf("type mismatch")

// binop applies a non-logical operator.
func binop(op string, l, r Value) (Value, error) {
	if l.T == fscript.String || r.T == fscript.String {
		if l.T != r.T {
			return Value{}, fmt.Errorf("%w: %s between string and number", errMismatch, op)
		}
		c := strings.Compare(l.S, r.S)
		switch op {
		case "<":
			return Bool(c < 0), nil
		case ">":
			return Bool(c > 0), nil
		case "<=":
			return Bool(c <= 0), nil
		case ">=":
			return Bool(c >= 0), nil
		case "==":
			return Bool(c == 0), nil
		case "!=":
			return Bool(c != 0), nil
		}
		return Value{}, fmt.Errorf("%w: operator %s on strings", errMismatch, op)
	}
	bothInt := l.T == fscript.Int && r.T == fscript.Int
	switch op {
	case "+", "-", "*":
		if bothInt {
			switch op {
			case "+":
				return Int(l.I + r.I), nil
			case "-":
				return Int(l.I - r.I), nil
			}
			return Int(l.I * r.I), nil
		}
		a, b := l.AsFloat(), r.AsFloat()
		switch op {
		case "+":
			return Float(a + b), nil
		case "-":
			return Float(a - b), nil
		}
		return Float(a * b), nil
	case "/": // int / int is a float, never an integer division (S08 §2.1)
		return Float(float64(float32(l.AsFloat()) / float32(r.AsFloat()))), nil
	case "^":
		p := math.Pow(l.AsFloat(), r.AsFloat())
		if bothInt {
			return Int(int(int32(p))), nil
		}
		return Float(p), nil
	}
	a, b := l.AsFloat(), r.AsFloat()
	if bothInt {
		a, b = float64(l.I), float64(r.I)
	}
	switch op {
	case "<":
		return Bool(a < b), nil
	case ">":
		return Bool(a > b), nil
	case "<=":
		return Bool(a <= b), nil
	case ">=":
		return Bool(a >= b), nil
	case "==":
		return Bool(a == b), nil
	case "!=":
		return Bool(a != b), nil
	}
	return Value{}, fmt.Errorf("unknown operator %q", op)
}
