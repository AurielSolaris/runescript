package runtime

import (
	"fmt"
	"math"
	"math/big"
	"strings"
	"unicode/utf8"

	"github.com/AurielSolaris/runescript/internal/conv"
	"github.com/AurielSolaris/runescript/internal/diagnostics"
	"github.com/AurielSolaris/runescript/internal/ir"
	"github.com/AurielSolaris/runescript/internal/types"
)

// arith performs integer arithmetic of type t. Operands are within t's
// range. Division and remainder use machine integers, while operations
// that can exceed the carrier range use big.Int. A result outside the range is a
// runtime error: integers never wrap (OQ-NUM-01).
func (in *interp) arith(op ir.Operator, t *types.Type, x, y Value, span diagnostics.Span) Value {
	return Value{Kind: t.Kind, Int: in.integerArith(op, t, x.Int, y.Int, span), Bits: t.Bits}
}

func (in *interp) integerArith(op ir.Operator, t *types.Type, a, b int64, span diagnostics.Span) int64 {
	if op == ir.OpDiv || op == ir.OpMod {
		return in.divide(op, t, a, b, false, span)
	}
	if types.IntBits(t) == 64 || (op == ir.OpMul && t.Kind == types.Unsigned) {
		// Exact with big.Int: 64-bit operands, and products of two 32-bit
		// unsigned values, which can exceed int64.
		return in.wideArith(op, t, a, b, span)
	}
	var r int64
	switch op {
	case ir.OpAdd:
		r = a + b
	case ir.OpSub:
		r = a - b
	case ir.OpMul:
		r = a * b
	}
	if !types.InRange(t, r) {
		in.fail(diagnostics.RunOverflow, span, "integer overflow: %d %s %d = %d does not fit in '%s'", a, op, b, r, typeName(t))
	}
	return r
}

// genericArith is arithmetic on the generic int or uint (OQ-NUM-01,
// option A). Its operands may be wide intermediates (ir.Arith.Wide), any
// int64; the result is exact, and must fit int64 if it is itself wide, or
// e.T otherwise. A wide value keeps e.T's kind: a uint intermediate may be
// negative, as in `a - b + c`.
func (in *interp) genericArith(e *ir.Arith, x, y Value) Value {
	return Value{Kind: e.T.Kind, Int: in.genericIntegerArith(e, x.Int, y.Int)}
}

func (in *interp) genericIntegerArith(e *ir.Arith, a, b int64) int64 {
	if e.Op == ir.OpDiv || e.Op == ir.OpMod {
		return in.divide(e.Op, e.T, a, b, e.Wide, e.Site)
	}
	const small = 1 << 31
	if a > -small && a < small && b > -small && b < small {
		// Both operands below 2^31 in magnitude: exact in int64.
		var r int64
		switch e.Op {
		case ir.OpAdd:
			r = a + b
		case ir.OpSub:
			r = a - b
		default:
			r = a * b
		}
		if e.Wide || types.InRange(e.T, r) {
			return r
		}
		in.fail(diagnostics.RunOverflow, e.Site, "integer overflow: %d %s %d = %d does not fit in '%s'", a, e.Op, b, r, typeName(e.T))
	}
	ba, bb, r := big.NewInt(a), big.NewInt(b), new(big.Int)
	switch e.Op {
	case ir.OpAdd:
		r.Add(ba, bb)
	case ir.OpSub:
		r.Sub(ba, bb)
	case ir.OpMul:
		r.Mul(ba, bb)
	}
	switch {
	case e.Wide && !r.IsInt64():
		in.fail(diagnostics.RunOverflow, e.Site, "integer overflow: %d %s %d = %s is beyond the int64 range of intermediate results", a, e.Op, b, r)
	case !e.Wide && !types.Fits(e.T, r):
		in.fail(diagnostics.RunOverflow, e.Site, "integer overflow: %d %s %d = %s does not fit in '%s'", a, e.Op, b, r, typeName(e.T))
	}
	return r.Int64()
}

// divide handles truncating integer division and signed remainder. Only
// explicit uint64 operands hold unsigned bit patterns. Generic uint
// intermediates are exact signed int64 values, including negative ones.
func (in *interp) divide(op ir.Operator, t *types.Type, a, b int64, wide bool, site diagnostics.Span) int64 {
	if b == 0 {
		in.fail(diagnostics.RunDivideByZero, site, "integer division by zero")
	}
	if t.Kind == types.Unsigned && t.Bits == 64 {
		x, y := uint64(a), uint64(b)
		var r uint64
		if op == ir.OpDiv {
			r = x / y
		} else {
			r = x % y
		}
		return int64(r)
	}

	var r int64
	if op == ir.OpDiv {
		// Go's quotient would wrap in this one case. RuneScript reports
		// the exact positive result in the overflow diagnostic.
		if a == math.MinInt64 && b == -1 {
			const exact = uint64(1) << 63
			if wide {
				in.fail(diagnostics.RunOverflow, site, "integer overflow: %d %s %d = %d is beyond the int64 range of intermediate results", a, op, b, exact)
			}
			in.fail(diagnostics.RunOverflow, site, "integer overflow: %d %s %d = %d does not fit in '%s'", a, op, b, exact, typeName(t))
		}
		r = a / b
	} else {
		r = a % b
	}
	if !wide && !types.InRange(t, r) {
		in.fail(diagnostics.RunOverflow, site, "integer overflow: %d %s %d = %d does not fit in '%s'", a, op, b, r, typeName(t))
	}
	return r
}

// wideArith computes exact addition, subtraction, or multiplication.
func (in *interp) wideArith(op ir.Operator, t *types.Type, x, y int64, span diagnostics.Span) int64 {
	a := integerBig(t.Kind, t.Bits, x)
	b := integerBig(t.Kind, t.Bits, y)
	r := new(big.Int)
	switch op {
	case ir.OpAdd:
		r.Add(a, b)
	case ir.OpSub:
		r.Sub(a, b)
	case ir.OpMul:
		r.Mul(a, b)
	}
	if !types.Fits(t, r) {
		in.fail(diagnostics.RunOverflow, span, "integer overflow: %s %s %s = %s does not fit in '%s'", a, op, b, r, typeName(t))
	}
	return types.FromBig(t, r)
}

// shift runs x << n or x >> n (ir.Shift).
func (in *interp) shift(e *ir.Shift, x, n Value) Value {
	t := e.X.Type()
	bits := types.IntBits(t)
	count := n.big()
	if count.Sign() < 0 || count.Cmp(big.NewInt(int64(bits))) >= 0 {
		in.fail(diagnostics.RunShift, e.Site, "shift count %s is out of range for '%s' (0 to %d)", count, typeName(t), bits-1)
	}
	c := uint(count.Uint64())
	if e.Op == ir.OpShiftRight {
		if t.Kind == types.Unsigned {
			x.Int = int64(uint64(x.Int) >> c)
		} else {
			x.Int >>= c // arithmetic: rounds toward negative infinity
		}
		return x
	}
	r := new(big.Int).Lsh(x.big(), c)
	if !types.Fits(t, r) {
		in.fail(diagnostics.RunOverflow, e.Site, "integer overflow: %s << %d = %s does not fit in '%s'", x.big(), c, r, typeName(t))
	}
	x.Int = types.FromBig(t, r)
	return x
}

// typeName names an integer type in a message: the generic types by
// their main spelling ('int' for sint too).
func typeName(t *types.Type) *types.Type {
	switch {
	case t.Bits != 0:
		return t
	case t.Kind == types.Unsigned:
		return types.Uint
	}
	return types.Int
}

// floatArith performs + - * / on floats of type t, with IEEE 754
// semantics as in ActionScript 3: overflow gives Infinity, and 0/0 gives
// NaN. float32 results are rounded to float32.
func floatArith(op ir.Operator, x, y Value, t *types.Type) Value {
	return Value{Kind: types.Float, F: scalarFloatArith(op, x.F, y.F, t.Bits), Bits: t.Bits}
}

func scalarFloatArith(op ir.Operator, x, y float64, bits int) float64 {
	var r float64
	switch op {
	case ir.OpAdd:
		r = x + y
	case ir.OpSub:
		r = x - y
	case ir.OpMul:
		r = x * y
	case ir.OpDiv:
		r = x / y
	}
	if bits == 32 {
		r = conv.ToFloat32(r)
	}
	return r
}

// convert performs the checked conversion (to) v. A value outside the
// destination's range throws a RangeError, and a string that is not a
// number (or bool, or one character) throws a TypeError.
func (in *interp) convert(v Value, to *types.Type, span diagnostics.Span) Value {
	outOfRange := func() {
		in.raise(types.RangeErrorT, diagnostics.RunConversion, span, fmt.Sprintf("cannot convert %s to '%s': out of range", quoted(v), to))
	}
	notValid := func(what string) {
		in.raise(types.TypeErrorT, diagnostics.RunConversion, span, fmt.Sprintf("cannot convert %s to '%s': not %s", quoted(v), to, what))
	}
	switch to.Kind {
	case types.Class:
		return v
	case types.String:
		return Value{Kind: types.String, Str: v.String()}
	case types.Char:
		switch v.Kind {
		case types.Char:
			return v
		case types.String:
			r, size := utf8.DecodeRuneInString(v.Str)
			if v.Str == "" || size != len(v.Str) {
				notValid("a single character")
			}
			return Value{Kind: types.Char, Int: int64(r)}
		}
		if !types.ValidChar(v.Int) {
			in.raise(types.RangeErrorT, diagnostics.RunConversion, span, fmt.Sprintf("cannot convert %s to 'char': not a Unicode scalar value", quoted(v)))
		}
		return Value{Kind: types.Char, Int: v.Int}
	case types.Bool:
		if v.Kind == types.Bool {
			return v
		}
		switch v.Str {
		case "true", "false":
			return boolean(v.Str == "true")
		}
		notValid("'true' or 'false'")
	case types.Signed, types.Unsigned:
		var n *big.Int // the exact value
		switch v.Kind {
		case types.Signed, types.Unsigned, types.Char:
			n = v.big()
		case types.Float:
			t := math.Trunc(v.F)
			if math.IsNaN(t) || math.IsInf(t, 0) {
				outOfRange()
			}
			n, _ = big.NewFloat(t).Int(nil)
		case types.String:
			if _, _, ok := conv.ParseInt(v.Str); !ok {
				notValid("an integer")
			}
			n, _ = new(big.Int).SetString(strings.TrimPrefix(v.Str, "+"), 10)
		}
		if !types.Fits(to, n) {
			outOfRange()
		}
		return Value{Kind: to.Kind, Int: types.FromBig(to, n), Bits: to.Bits}
	case types.Float:
		var f float64
		switch v.Kind {
		case types.Signed:
			f = float64(v.Int)
		case types.Unsigned:
			f = float64(v.Int) // a wide uint intermediate may be negative
			if v.Bits == 64 {
				f = float64(uint64(v.Int)) // a uint64 bit pattern
			}
		case types.Float:
			f = v.F
		case types.String:
			parsed, ok := conv.ParseFloat(v.Str)
			if !ok {
				notValid("a number")
			}
			f = parsed
		}
		if to.Bits == 32 {
			f = conv.ToFloat32(f)
		}
		return Value{Kind: types.Float, F: f, Bits: to.Bits}
	}
	ice("conversion from %v to %s", v.Kind, to)
	return Value{}
}

// quoted renders a conversion's operand for an error message: strings in
// double quotes, as written, and other values as trace prints them.
func quoted(v Value) string {
	if !v.Null && v.Kind == types.String {
		return `"` + v.Str + `"`
	}
	return v.String()
}
