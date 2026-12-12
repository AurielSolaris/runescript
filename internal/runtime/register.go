package runtime

import (
	"math"

	"github.com/AurielSolaris/runescript/internal/diagnostics"
	"github.com/AurielSolaris/runescript/internal/ir"
	"github.com/AurielSolaris/runescript/internal/types"
)

// A register stores a scalar and its presence bit. Its type is fixed in
// the function's register table, so it needs neither a tag nor a GC root.
type scalar struct {
	bits int64
	null bool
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
		v.F = math.Float64frombits(uint64(s.bits))
	default:
		v.Int = s.bits
	}
	return v
}

type registerOp uint8

const (
	regLiteral registerOp = iota
	regCopy
	regArith
	regNeg
	regCompare
	regConvert
	regRequire
	regIsNull
	regNot
	regJump
	regJumpFalse
	regJumpTrue
	regCall
	regReturn
)

type regInstruction struct {
	op      registerOp
	dst     int
	x, y    int
	literal scalar
	expr    ir.Expr // typed operation and its diagnostic site, where needed
}

type regCallSite struct {
	fn   *ir.Func
	args []int
	site ir.Span
}

type registerCode struct {
	types []*types.Type
	ops   []regInstruction
	calls []regCallSite
}

func (in *interp) runRegisters(f *frame, fn *ir.Func, code *registerCode, args []Value) Value {
	if cap(f.regs) < len(code.types) {
		f.regs = make([]scalar, len(code.types))
	}
	regs := f.regs[:len(code.types)]
	for i, p := range fn.Params {
		regs[p.Slot] = packScalar(args[i])
	}
	for pc := 0; ; {
		i := &code.ops[pc]
		pc++
		switch i.op {
		case regLiteral:
			regs[i.dst] = i.literal
		case regCopy:
			regs[i.dst] = regs[i.x]
		case regArith:
			e := i.expr.(*ir.Arith)
			x, y := regs[i.x].value(e.T), regs[i.y].value(e.T)
			var v Value
			switch {
			case e.T.Kind == types.Float:
				v = floatArith(e.Op, x, y, e.T)
			case e.T.Bits == 0:
				v = in.genericArith(e, x, y)
			default:
				v = in.arith(e.Op, e.T, x, y, e.Site)
			}
			regs[i.dst] = packScalar(v)
		case regNeg:
			regs[i.dst] = scalar{bits: regs[i.x].bits ^ math.MinInt64}
		case regCompare:
			e := i.expr.(*ir.Compare)
			t := code.types[i.x]
			v := compare(e.Op, regs[i.x].value(t), regs[i.y].value(t))
			regs[i.dst] = packScalar(boolean(v))
		case regConvert:
			e := i.expr.(*ir.Convert)
			regs[i.dst] = packScalar(in.convert(regs[i.x].value(code.types[i.x]), e.To, e.Site))
		case regRequire:
			if regs[i.x].null {
				in.fail(diagnostics.RunNullValue, i.expr.(*ir.RequireValue).Site, "operation requires a non-null value")
			}
		case regIsNull:
			regs[i.dst] = packScalar(boolean(regs[i.x].null))
		case regNot:
			regs[i.dst] = scalar{bits: regs[i.x].bits ^ 1}
		case regJump:
			pc = i.dst
		case regJumpFalse:
			if regs[i.x].bits == 0 {
				pc = i.dst
			}
		case regJumpTrue:
			if regs[i.x].bits != 0 {
				pc = i.dst
			}
		case regCall:
			call := code.calls[i.x]
			start := f.reserveArgs(len(call.args))
			for n, r := range call.args {
				f.args[start+n] = regs[r].value(code.types[r])
			}
			v := in.call(call.fn, f.args[start:], call.site)
			f.releaseArgs(start)
			if i.dst >= 0 {
				regs[i.dst] = packScalar(v)
			}
		case regReturn:
			if i.x < 0 {
				return Value{Kind: types.Void}
			}
			return regs[i.x].value(fn.Type.Result)
		}
	}
}
