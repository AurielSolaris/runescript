package runtime

import (
	"github.com/AurielSolaris/runescript/internal/diagnostics"
	"github.com/AurielSolaris/runescript/internal/ir"
	"github.com/AurielSolaris/runescript/internal/types"
	"github.com/AurielSolaris/runescript/stdlib"
	"math"
)

// ---- standard library ----

// native calls a standard library function. Go panics (for example a
// negative count passed to string.repeat) become runtime errors, a
// stdlib.Fault becomes an error of its type, and integer results are
// range-checked against the declared result type.
func (in *interp) native(e *ir.CallNative, args []Value) Value {
	f := e.Func
	if f.Package == "async" {
		return in.asyncNative(e, args)
	}
	goArgs := make([]any, len(args))
	for i, a := range args {
		switch a.Kind {
		case types.Opaque:
			goArgs[i] = a.Opq
		case types.Struct:
			fields := make([]any, len(a.St.Fields))
			for j, field := range a.St.Fields {
				in.requireValue(field, e.Site)
				if field.Kind == types.Float {
					fields[j] = field.F
				} else if types.IsInteger(a.St.T.Fields[j].Type) {
					fields[j] = field.Int
				} else {
					ice("unsupported native struct field type %s", a.St.T.Fields[j].Type)
				}
			}
			goArgs[i] = fields
		case types.Array:
			goArgs[i] = in.goArray(a.Arr, f.Params[i], e.Site)
		case types.String:
			goArgs[i] = a.Str
		case types.Bool:
			goArgs[i] = a.Bool
		case types.Char:
			goArgs[i] = rune(a.Int)
		case types.Float:
			goArgs[i] = a.F
		case types.Func:
			goArgs[i] = in.goFunc(a, f.Params[i], e.Site)
		default:
			goArgs[i] = a.Int
		}
	}
	name := e.Pkg + "." + f.Name
	defer func() {
		if r := recover(); r != nil {
			switch r := r.(type) {
			case *Error, thrown:
				panic(r)
			case stdlib.Fault:
				in.raise(types.Lookup(r.Type), diagnostics.RunNativeFailed, e.Site, name+": "+r.Message)
			}
			in.fail(diagnostics.RunNativeFailed, e.Site, "%s failed: %v", name, r)
		}
	}()
	var out any
	if f.EnvImpl != nil {
		out = f.EnvImpl(in.env, goArgs)
	} else {
		out = f.Impl(goArgs)
	}
	switch f.Result.Kind {
	case types.Void:
		return Value{Kind: types.Void}
	case types.String:
		return Value{Kind: types.String, Str: out.(string)}
	case types.Bool:
		return boolean(out.(bool))
	case types.Char:
		return Value{Kind: types.Char, Int: int64(out.(rune))}
	case types.Float:
		return Value{Kind: types.Float, F: out.(float64), Bits: f.Result.Bits}
	case types.Opaque:
		return Value{Kind: types.Opaque, Opq: out, Null: out == nil}
	case types.Struct:
		fields := make([]Value, len(f.Result.Fields))
		for i, v := range out.([]any) {
			t := f.Result.Fields[i].Type
			switch {
			case t.Kind == types.String:
				fields[i] = Value{Kind: types.String, Str: v.(string)}
			case t.Kind == types.Bool:
				fields[i] = boolean(v.(bool))
			case t.Kind == types.Float:
				fields[i] = Value{Kind: types.Float, F: v.(float64), Bits: t.Bits}
			case types.IsInteger(t):
				fields[i] = Value{Kind: t.Kind, Int: v.(int64), Bits: t.Bits}
			default:
				ice("unsupported native struct field type %s", t)
			}
		}
		return Value{Kind: types.Struct, St: &StructValue{T: f.Result, Fields: fields}}
	case types.Array:
		return Value{Kind: types.Array, Arr: fromGoArray(out, f.Result)}
	}
	n := out.(int64)
	if !types.InRange(f.Result, n) {
		in.fail(diagnostics.RunOverflow, e.Site, "%s returned %d, which does not fit in '%s'", name, n, f.Result)
	}
	return Value{Kind: f.Result.Kind, Int: n, Bits: f.Result.Bits}
}

// goArray converts the array a, of type t, to the Go slice natives take
// (see package stdlib): []string, []float32, []float64, []byte for Array<uint8>,
// []any for an array of opaque values, and nested slices for strings and
// floats. The slice is a copy: a native cannot change the program's array.
func (in *interp) goArray(a *ArrayValue, t *types.Type, site diagnostics.Span) any {
	for _, v := range a.values {
		in.requireValue(v, site)
	}
	e := t.Elem
	switch {
	case e.Kind == types.Opaque:
		out := make([]any, len(a.values))
		for i, v := range a.values {
			out[i] = v.Opq
		}
		return out
	case e.Kind == types.String:
		out := make([]string, len(a.values))
		for i, v := range a.values {
			out[i] = v.Str
		}
		return out
	case e.Kind == types.Float && e.Bits == 32:
		out := make([]float32, len(a.numbers))
		for i, v := range a.numbers {
			if v.null {
				in.requireValue(v.value(e), site)
			}
			out[i] = float32(v.float())
		}
		return out
	case e.Kind == types.Float:
		out := make([]float64, len(a.numbers))
		for i, v := range a.numbers {
			if v.null {
				in.requireValue(v.value(e), site)
			}
			out[i] = v.float()
		}
		return out
	case e.Kind == types.Unsigned && e.Bits == 8:
		out := make([]byte, len(a.numbers))
		for i, v := range a.numbers {
			if v.null {
				in.requireValue(v.value(e), site)
			}
			out[i] = byte(v.bits)
		}
		return out
	case e.Kind == types.Array && e.Elem.Kind == types.String:
		out := make([][]string, len(a.values))
		for i, v := range a.values {
			out[i] = in.goArray(v.Arr, e, site).([]string)
		}
		return out
	case e.Kind == types.Array && e.Elem.Kind == types.Float && e.Elem.Bits == 32:
		out := make([][]float32, len(a.values))
		for i, v := range a.values {
			out[i] = in.goArray(v.Arr, e, site).([]float32)
		}
		return out
	case e.Kind == types.Array && e.Elem.Kind == types.Float:
		out := make([][]float64, len(a.values))
		for i, v := range a.values {
			out[i] = in.goArray(v.Arr, e, site).([]float64)
		}
		return out
	}
	ice("no Go form for %s", t)
	return nil
}

// fromGoArray is goArray's inverse: it builds an array of type t from the
// slice a native returned.
func fromGoArray(out any, t *types.Type) *ArrayValue {
	e := t.Elem
	var elems []Value
	switch x := out.(type) {
	case []any:
		elems = make([]Value, len(x))
		for i, v := range x {
			elems[i] = Value{Kind: types.Opaque, Opq: v}
		}
	case []string:
		elems = make([]Value, len(x))
		for i, v := range x {
			elems[i] = Value{Kind: types.String, Str: v}
		}
	case []float64:
		a := newArray(e, len(x))
		for i, v := range x {
			a.numbers[i].bits = int64(math.Float64bits(v))
		}
		return a
	case []float32:
		a := newArray(e, len(x))
		for i, v := range x {
			a.numbers[i].bits = int64(math.Float64bits(float64(v)))
		}
		return a
	case []byte:
		a := newArray(e, len(x))
		for i, v := range x {
			a.numbers[i].bits = int64(v)
		}
		return a
	case [][]string:
		elems = make([]Value, len(x))
		for i, v := range x {
			elems[i] = Value{Kind: types.Array, Arr: fromGoArray(v, e)}
		}
	case [][]float32:
		elems = make([]Value, len(x))
		for i, v := range x {
			elems[i] = Value{Kind: types.Array, Arr: fromGoArray(v, e)}
		}
	case [][]float64:
		elems = make([]Value, len(x))
		for i, v := range x {
			elems[i] = Value{Kind: types.Array, Arr: fromGoArray(v, e)}
		}
	default:
		ice("no %s form for Go %T", t, out)
	}
	return &ArrayValue{values: elems}
}

// goFunc wraps the function value v, of type t, as the Go function a
// standard library function expects: func(rune) bool or func(rune) rune.
// Each call is a RuneScript call from site, so errors and the call-depth
// limit work as usual.
func (in *interp) goFunc(v Value, t *types.Type, site diagnostics.Span) any {
	switch {
	case len(t.Params) == 1 && t.Params[0].Kind == types.Char && t.Result.Kind == types.Bool:
		return func(r rune) bool {
			return in.requireValue(in.callValue(v, []Value{{Kind: types.Char, Int: int64(r)}}, site), site).Bool
		}
	case len(t.Params) == 1 && t.Params[0].Kind == types.Char && t.Result.Kind == types.Char:
		return func(r rune) rune {
			return rune(in.requireValue(in.callValue(v, []Value{{Kind: types.Char, Int: int64(r)}}, site), site).Int)
		}
	}
	ice("no Go form for function type %s", t)
	return nil
}
