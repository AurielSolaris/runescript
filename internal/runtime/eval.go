package runtime

import (
	"fmt"

	"github.com/AurielSolaris/runescript/internal/diagnostics"
	"github.com/AurielSolaris/runescript/internal/inlineasm"
	"github.com/AurielSolaris/runescript/internal/ir"
	"github.com/AurielSolaris/runescript/internal/types"
	"math"
	"strings"
)

// control signals non-local exits from statement execution.
type control int

const (
	ctlNone control = iota
	ctlBreak
	ctlContinue
	ctlReturn
)

func (in *interp) block(f *frame, b *ir.Block) control {
	for _, s := range b.Stmts {
		if c := in.stmt(f, s); c != ctlNone {
			return c
		}
	}
	return ctlNone
}

func (in *interp) stmt(f *frame, s ir.Stmt) control {
	switch s := s.(type) {
	case *ir.FuncStmt:
		// Nested functions are referred to directly by the IR.
	case *ir.Decl:
		f.vars[s.Var.Slot] = in.expr(f, s.Init)
	case *ir.Assign:
		f.vars[s.Var.Slot] = in.expr(f, s.Value)
	case *ir.Eval:
		in.expr(f, s.X)
	case *ir.IndexSet:
		in.indexSet(f, s)
	case *ir.StaticSet:
		in.staticGet(s.Init, s.Site)
		in.staticFields[s.Init] = staticValue{value: in.expr(f, s.Value)}
	case *ir.ObjectSet:
		in.objectSet(f, s)
	case *ir.Return:
		if s.Value != nil {
			f.ret = in.expr(f, s.Value)
		}
		return ctlReturn
	case *ir.ConstructorBody:
		in.block(f, s.Body)
	case *ir.ConstructorReturn:
		return ctlReturn
	case *ir.If:
		if in.expr(f, s.Cond).Bool {
			return in.block(f, s.Then)
		}
		switch e := s.Else.(type) {
		case *ir.Block:
			return in.block(f, e)
		case *ir.If:
			return in.stmt(f, e)
		}
	case *ir.While:
		for in.expr(f, s.Cond).Bool {
			if c := in.block(f, s.Body); c == ctlBreak {
				break
			} else if c == ctlReturn {
				return c
			}
		}
	case *ir.For:
		return in.forStmt(f, s)
	case *ir.Block:
		return in.block(f, s)
	case *ir.Break:
		return ctlBreak
	case *ir.Continue:
		return ctlContinue
	case *ir.Throw:
		err := in.expr(f, s.X).Err
		if !err.Set {
			err.Site, err.Set = s.Site, true
		}
		in.throw(err)
	case *ir.Try:
		return in.tryStmt(f, s)
	default:
		ice("unexpected statement %T", s)
	}
	return ctlNone
}

func (in *interp) forStmt(f *frame, s *ir.For) control {
	if s.Init != nil {
		in.stmt(f, s.Init)
	}
	for s.Cond == nil || in.expr(f, s.Cond).Bool {
		c := in.block(f, s.Body)
		if c == ctlBreak {
			break
		}
		if c == ctlReturn {
			return c
		}
		if s.Post != nil {
			in.stmt(f, s.Post)
		}
	}
	return ctlNone
}

// tryStmt runs try/catch/finally. The finally block runs however the try
// statement ends (normally, by return, break, or continue, or by an error)
// except when the program is stopping for an error that cannot be caught.
// A finally block that returns, breaks, or continues replaces that ending,
// discarding an error in flight, as in ActionScript 3 and Java.

func (in *interp) expr(f *frame, e ir.Expr) Value {
	switch e := e.(type) {
	case *ir.Null:
		return Value{Kind: e.T.Kind, Null: true}
	case *ir.IsNull:
		return boolean(in.expr(f, e.X).Null)
	case *ir.RequireValue:
		return in.requireValue(in.expr(f, e.X), e.Site)
	case *ir.IntConst:
		return Value{Kind: e.T.Kind, Int: e.Value, Bits: e.T.Bits}
	case *ir.FloatConst:
		return Value{Kind: types.Float, F: e.Value, Bits: e.T.Bits}
	case *ir.StringConst:
		return Value{Kind: types.String, Str: e.Value}
	case *ir.BoolConst:
		return boolean(e.Value)
	case *ir.CharConst:
		return Value{Kind: types.Char, Int: int64(e.Value)}
	case *ir.Load:
		v := f.vars[e.Var.Slot]
		if v.Kind == types.Invalid {
			ice("variable %s read before its declaration", e.Var.Name)
		}
		return v
	case *ir.StaticGet:
		return in.staticGet(e.Init, e.Site)
	case *ir.BoundMethod:
		receiver := in.expr(f, e.Receiver)
		return Value{Kind: types.Func, Fn: e.Func, Obj: receiver.Obj, St: receiver.St}
	case *ir.FuncRef:
		return Value{Kind: types.Func, Fn: e.Func}
	case *ir.Lambda:
		return Value{Kind: types.Func, Fn: e.Func}
	case *ir.Neg:
		x := in.expr(f, e.X)
		x.F = -x.F
		return x
	case *ir.Not:
		return boolean(!in.expr(f, e.X).Bool)
	case *ir.InlineAsm:
		panic(inlineasm.Unsupported(e.Site, "the Go VM", e.Arch))
	case *ir.Arith:
		x, y := in.expr(f, e.X), in.expr(f, e.Y)
		switch {
		case e.T.Kind == types.Float:
			return floatArith(e.Op, x, y, e.T)
		case e.T.Bits == 0:
			return in.genericArith(e, x, y)
		}
		return in.arith(e.Op, e.T, x, y, e.Site)
	case *ir.Bits:
		x, y := in.expr(f, e.X), in.expr(f, e.Y)
		// On two's-complement int64 values (uint64 bit patterns included),
		// & | ^ give an in-range result of the same type.
		var r int64
		switch e.Op {
		case ir.OpAndBits:
			r = x.Int & y.Int
		case ir.OpOrBits:
			r = x.Int | y.Int
		default:
			r = x.Int ^ y.Int
		}
		return Value{Kind: e.T.Kind, Int: r, Bits: e.T.Bits}
	case *ir.Complement:
		x := in.expr(f, e.X)
		r := ^x.Int
		if bits := types.IntBits(e.X.Type()); x.Kind == types.Unsigned && bits < 64 {
			r &= 1<<bits - 1
		}
		x.Int = r
		return x
	case *ir.Shift:
		return in.shift(e, in.expr(f, e.X), in.expr(f, e.Count))
	case *ir.Concat:
		var b strings.Builder
		for _, p := range e.Parts {
			b.WriteString(in.expr(f, p).Str)
		}
		return Value{Kind: types.String, Str: b.String()}
	case *ir.Compare:
		return boolean(compare(e.Op, in.expr(f, e.X), in.expr(f, e.Y)))
	case *ir.Logic:
		x := in.expr(f, e.X)
		if x.Bool == (e.Op == ir.OpOr) { // short-circuit
			return x
		}
		return in.expr(f, e.Y)
	case *ir.Convert:
		return in.convert(in.expr(f, e.X), e.To, e.Site)
	case *ir.NewError:
		err := &ErrorValue{Type: e.T, Code: diagnostics.RunUncaught}
		if e.Message != nil {
			err.Message = in.expr(f, e.Message).Str
		}
		if e.ID != nil {
			err.ID = in.expr(f, e.ID).Int
		}
		return Value{Kind: types.Error, Err: err}
	case *ir.Field:
		err := in.expr(f, e.X).Err
		switch e.Name {
		case "message":
			return Value{Kind: types.String, Str: err.Message}
		case "name":
			return Value{Kind: types.String, Str: err.Type.Name}
		}
		return Value{Kind: types.Signed, Int: err.ID}
	case *ir.FloatTest:
		x := in.expr(f, e.X).F
		if e.Name == "isNaN" {
			return boolean(math.IsNaN(x))
		}
		return boolean(!math.IsNaN(x) && !math.IsInf(x, 0))
	case *ir.CallFunc:
		defer f.releaseArgs(len(f.args))
		return in.call(e.Func, in.evalArgs(f, e.Args), e.Site)
	case *ir.CallValue:
		callee := in.expr(f, e.Callee) // before the arguments
		defer f.releaseArgs(len(f.args))
		return in.callValue(callee, in.evalArgs(f, e.Args), e.Site)
	case *ir.CallNative:
		defer f.releaseArgs(len(f.args))
		return in.native(e, in.evalArgs(f, e.Args))
	case *ir.Trace:
		parts := make([]string, len(e.Args))
		for i, a := range e.Args {
			parts[i] = in.expr(f, a).String()
		}
		fmt.Fprintln(in.out, strings.Join(parts, " "))
		return Value{Kind: types.Void}
	case *ir.SetLit:
		values := in.exprs(f, e.Elems)
		set := make(map[setKey]struct{}, len(values))
		for _, value := range values {
			in.setAppend(set, value, e.Site)
		}
		return Value{Kind: types.Set, Set: set}
	case *ir.SetCall:
		set := in.expr(f, e.X).Set
		value := in.expr(f, e.Value)
		if e.Method == "append" {
			in.setAppend(set, value, e.Site)
			return Value{Kind: types.Void}
		}
		_, found := set[keyForSet(value)]
		return Value{Kind: types.Bool, Bool: found}
	case *ir.ArrayLit:
		a := newArray(e.T.Elem, len(e.Elems))
		for i, elem := range e.Elems {
			a.set(int64(i), in.expr(f, elem))
		}
		return Value{Kind: types.Array, Arr: a}
	case *ir.StructLit:
		st := &StructValue{T: e.T, Fields: make([]Value, len(e.T.Fields))}
		for _, init := range e.Inits {
			st.Fields[init.Index] = in.expr(f, init.Value)
		}
		return Value{Kind: types.Struct, St: st}
	case *ir.GetField:
		return in.expr(f, e.X).St.Fields[e.Index]
	case *ir.ObjectNew:
		return Value{Kind: types.Class, Obj: &ObjectValue{T: e.T, Fields: in.exprs(f, e.Fields)}}
	case *ir.ObjectGet:
		return in.expr(f, e.X).Obj.Fields[e.Index]
	case *ir.WithField:
		old := in.expr(f, e.X).St
		v := in.expr(f, e.Value)
		st := &StructValue{T: old.T, Fields: append([]Value(nil), old.Fields...)}
		st.Fields[e.Index] = v
		return Value{Kind: types.Struct, St: st}
	case *ir.Index:
		a := in.expr(f, e.X).Arr
		i := in.expr(f, e.I)
		return a.get(in.checkIndex(a, i, e.Site))
	case *ir.IndexOld:
		return in.olds[len(in.olds)-1]
	case *ir.ArrayLen:
		return Value{Kind: types.Signed, Int: int64(in.expr(f, e.X).Arr.length())}
	case *ir.ArrayPush:
		a := in.expr(f, e.X).Arr
		v := in.expr(f, e.V)
		a.push(v)
		return Value{Kind: types.Void}
	case *ir.ArrayPop:
		a := in.expr(f, e.X).Arr
		n := a.length()
		if n == 0 {
			in.fail(diagnostics.RunIndex, e.Site, "pop from an empty array")
		}
		return a.remove(int64(n - 1))
	case *ir.ArrayCall:
		return in.arrayCall(f, e)
	}
	// Templates, runes, renderApp, and extern calls need the JavaScript
	// target; the driver rejects such programs (ASX-TARGET-002).
	ice("unexpected expression %T", e)
	return Value{}
}

// evalArgs evaluates arguments left to right into the caller's storage.
func (in *interp) evalArgs(f *frame, args []ir.Expr) []Value {
	start := f.reserveArgs(len(args))
	for i, arg := range args {
		v := in.expr(f, arg)
		f.args[start+i] = v
	}
	return f.args[start:]
}

// exprs evaluates a list left to right into storage owned by the result.
func (in *interp) exprs(f *frame, list []ir.Expr) []Value {
	out := make([]Value, len(list))
	for i, x := range list {
		out[i] = in.expr(f, x)
	}
	return out
}
