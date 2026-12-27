package stdlib

import (
	"math"

	"github.com/AurielSolaris/runescript/internal/fmath"
	"github.com/AurielSolaris/runescript/internal/types"
)

func init() {
	p := &Package{Path: "simd", Qualifier: "simd"}
	addSIMD[float32](p, types.Float32, "32", 4)
	addSIMD[float64](p, types.Float64, "64", 2)
	register(p)
}

func addSIMD[T float32 | float64](p *Package, elem *types.Type, suffix string, lanes int) {
	vector := types.NewArray(elem)
	read := func(raw any) []T {
		v := raw.([]T)
		if len(v) != lanes && len(v) != 2*lanes {
			argFault("expected %d or %d lanes, found %d", lanes, 2*lanes, len(v))
		}
		return v
	}
	pair := func(args []any) ([]T, []T) {
		a, b := read(args[0]), read(args[1])
		if len(a) != len(b) {
			argFault("vector lengths differ (%d and %d)", len(a), len(b))
		}
		return a, b
	}
	for _, op := range []struct {
		name  string
		apply func(T, T) T
	}{
		{"add", func(a, b T) T { return a + b }},
		{"sub", func(a, b T) T { return a - b }},
		{"mul", func(a, b T) T { return a * b }},
		{"div", func(a, b T) T { return a / b }},
	} {
		p.add(fn(op.name+suffix, vector, func(args []any) any {
			a, b := pair(args)
			for i := range a {
				a[i] = op.apply(a[i], b[i])
			}
			return a
		}, vector, vector))
	}
	for _, comparison := range []struct {
		name  string
		match func(T, T) bool
	}{
		{"eq", func(a, b T) bool { return a == b }},
		{"lt", func(a, b T) bool { return a < b }},
	} {
		p.add(fn(comparison.name+suffix, types.Uint, func(args []any) any {
			a, b := pair(args)
			var mask int64
			for i := range a {
				if comparison.match(a[i], b[i]) {
					mask |= 1 << i
				}
			}
			return mask
		}, vector, vector))
	}
	p.add(
		fn("dot"+suffix, elem, func(args []any) any {
			a, b := pair(args)
			var sum T
			for i := range a {
				sum += T(a[i] * b[i])
			}
			return float64(sum)
		}, vector, vector),
		fn("sum"+suffix, elem, func(args []any) any {
			var sum T
			for _, value := range read(args[0]) {
				sum += value
			}
			return float64(sum)
		}, vector),
		fn("min"+suffix, elem, func(args []any) any {
			a := read(args[0])
			value := float64(a[0])
			for _, lane := range a[1:] {
				// Built-in min/max propagate NaN even in the presence of infinity.
				value = min(value, float64(lane))
			}
			return value
		}, vector),
		fn("max"+suffix, elem, func(args []any) any {
			a := read(args[0])
			value := float64(a[0])
			for _, lane := range a[1:] {
				value = max(value, float64(lane))
			}
			return value
		}, vector),
		fn("shuffle"+suffix, vector, func(args []any) any {
			a, order := read(args[0]), args[1].([]byte)
			if len(order) != len(a) {
				argFault("shuffle requires %d indices, found %d", len(a), len(order))
			}
			out := make([]T, len(a))
			for i, source := range order {
				if int(source) >= len(a) {
					rangeFault("shuffle index %d is outside %d lanes", source, len(a))
				}
				out[i] = a[source]
			}
			return out
		}, vector, types.NewArray(types.Uint8)),
	)
	for _, exp := range []struct {
		name  string
		apply func(float64) float64
	}{{"exp", fmath.Exp}, {"expApprox", simdExpApprox}} {
		p.add(fn(exp.name+suffix, vector, func(args []any) any {
			a := read(args[0])
			for i, lane := range a {
				a[i] = T(exp.apply(float64(lane)))
			}
			return a
		}, vector))
	}
}

// The reduced argument has magnitude at most ln(2)/2. Outside [-80, 80]
// use the accurate path, including overflow, underflow and special values.
func simdExpApprox(x float64) float64 {
	if !(x >= -80 && x <= 80) {
		return fmath.Exp(x)
	}
	k := math.Floor(x/math.Ln2 + 0.5)
	r := x - float64(k*math.Ln2)
	term, sum := 1.0, 1.0
	for n := 1; n <= 7; n++ {
		term *= r / float64(n)
		sum += term
	}
	return math.Ldexp(sum, int(k))
}
