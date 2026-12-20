package runtime

import (
	"cmp"
	"math"
	"math/big"
	"strconv"
	"strings"

	"github.com/AurielSolaris/runescript/internal/conv"
	"github.com/AurielSolaris/runescript/internal/ir"
	"github.com/AurielSolaris/runescript/internal/types"
)

// Value is a runtime value. Integers and chars are held in Int, a uint64
// as its bit pattern (see types.Big), with Bits set to the integer type's
// Bits. A float is held as a float64; Bits is 32 for float32 values,
// which are always exact float32 values, and 0 otherwise (see
// types.FloatT).
type Value struct {
	Kind types.Kind
	Null bool
	Int  int64
	F    float64
	Bits int
	Str  string
	Bool bool
	Err  *ErrorValue
	// Fn is the function of a function value. Functions do not capture
	// variables, so no environment is needed.
	Fn *ir.Func
	// Arr is an array. Arrays are held by reference: copying the Value
	// shares the elements.
	Arr *ArrayValue
	Set map[setKey]struct{}
	// St is a struct. A StructValue is never changed after it is built
	// (a field assignment builds a changed copy), so sharing one between
	// Values is the same as copying it.
	St *StructValue
	// Opq is a value of an opaque type (types.Opaque), such as a
	// json.Value: whatever the standard library package made. It is
	// never changed, so sharing it is the same as copying it.
	Opq any
	// Obj is an object of a class. Objects are held by reference:
	// copying the Value shares the object, and == compares identity.
	Obj *ObjectValue
}

// ObjectValue holds the fields of an object of class T.
type ObjectValue struct {
	T      *types.Type
	Fields []Value
}

// StructValue holds the fields of a struct of type T.
type StructValue struct {
	T      *types.Type
	Fields []Value
}

func (v Value) String() string {
	if v.Null {
		return "null"
	}
	switch v.Kind {
	case types.String:
		return v.Str
	case types.Bool:
		return strconv.FormatBool(v.Bool)
	case types.Float:
		return conv.FormatFloat(v.F, v.Bits)
	case types.Error:
		return v.Err.String()
	case types.Char:
		return string(rune(v.Int))
	case types.Class:
		return "[object " + v.Obj.T.Name + "]" // as in ActionScript 3
	case types.Unsigned:
		if v.Bits == 64 {
			return strconv.FormatUint(uint64(v.Int), 10)
		}
	case types.Struct:
		// Point{x: 1, name: "a", initial: 'b'}: strings and chars quoted.
		var b strings.Builder
		b.WriteString(v.St.T.Name + "{")
		for i, f := range v.St.Fields {
			if i > 0 {
				b.WriteString(", ")
			}
			b.WriteString(v.St.T.Fields[i].Name + ": ")
			switch f.Kind {
			case types.String:
				b.WriteString(`"` + f.Str + `"`)
			case types.Char:
				b.WriteString("'" + f.String() + "'")
			default:
				b.WriteString(f.String())
			}
		}
		return b.String() + "}"
	}
	return strconv.FormatInt(v.Int, 10)
}

// big returns the exact value of v, an integer or a char.
func (v Value) big() *big.Int {
	return integerBig(v.Kind, v.Bits, v.Int)
}

func integerBig(kind types.Kind, bits int, value int64) *big.Int {
	if kind == types.Unsigned && bits == 64 {
		return new(big.Int).SetUint64(uint64(value))
	}
	return big.NewInt(value)
}

// A register stores a scalar and its presence bit. Its type is fixed in
// the function's register table, so it needs neither a tag nor a GC root.
type scalar struct {
	bits int64
	null bool
}

func scalarBool(v bool) scalar {
	if v {
		return scalar{bits: 1}
	}
	return scalar{}
}

func (s scalar) float() float64 {
	return math.Float64frombits(uint64(s.bits))
}

func packScalar(v Value) scalar {
	s := scalar{bits: v.Int, null: v.Null}
	switch v.Kind {
	case types.Bool:
		if v.Bool {
			s.bits = 1
		}
	case types.Float:
		s.bits = int64(math.Float64bits(v.F))
	}
	return s
}

func (s scalar) value(t *types.Type) Value {
	v := Value{Kind: t.Kind, Bits: t.Bits, Null: s.null}
	switch t.Kind {
	case types.Bool:
		v.Bool = s.bits != 0
	case types.Float:
		v.F = s.float()
	default:
		v.Int = s.bits
	}
	return v
}

func boolean(b bool) Value { return Value{Kind: types.Bool, Bool: b} }

// compare applies a comparison to two values of the same type.
func compare(op ir.Operator, x, y Value) bool {
	if x.Null || y.Null {
		return compareNulls(op, x.Null, y.Null)
	}
	var c int // -1, 0, or 1
	switch x.Kind {
	case types.Float:
		return compareFloats(op, x.F, y.F)
	case types.String:
		c = strings.Compare(x.Str, y.Str)
	case types.Struct:
		// == and != only: equal when every field is.
		for i := range x.St.Fields {
			if !compare(ir.OpEqual, x.St.Fields[i], y.St.Fields[i]) {
				c = 1
				break
			}
		}
	case types.Bool:
		if x.Bool != y.Bool {
			c = 1
		}
	case types.Class:
		if x.Obj != y.Obj { // == and != only: the same object or not
			c = 1
		}
	default: // integers and chars
		return compareIntegers(op, x.Kind, x.Bits, x.Int, y.Int)
	}
	return compareOrder(op, c)
}

func compareNulls(op ir.Operator, xNull, yNull bool) bool {
	equal := xNull && yNull
	return (op == ir.OpEqual && equal) || (op == ir.OpNotEqual && !equal)
}

func compareFloats(op ir.Operator, x, y float64) bool {
	if math.IsNaN(x) || math.IsNaN(y) {
		return op == ir.OpNotEqual
	}
	return compareOrder(op, cmp.Compare(x, y))
}

func compareIntegers(op ir.Operator, kind types.Kind, bits int, x, y int64) bool {
	if kind == types.Unsigned && bits == 64 {
		return compareOrder(op, cmp.Compare(uint64(x), uint64(y)))
	}
	// Narrower values and generic uint intermediates use signed carriers.
	return compareOrder(op, cmp.Compare(x, y))
}

func compareOrder(op ir.Operator, c int) bool {
	switch op {
	case ir.OpEqual:
		return c == 0
	case ir.OpNotEqual:
		return c != 0
	case ir.OpLess:
		return c < 0
	case ir.OpLessEqual:
		return c <= 0
	case ir.OpGreater:
		return c > 0
	}
	return c >= 0
}
