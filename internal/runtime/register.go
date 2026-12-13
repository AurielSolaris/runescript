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

type registerOp uint8

const (
	regLiteral registerOp = iota
	regCopy
	regIntegerArith
	regGenericArith
	regFloatArith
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

func (in *interp) registerCode(fn *ir.Func) *registerCode {
	code, seen := in.registers[fn]
	if !seen {
		code = compileRegisters(fn)
		in.registers[fn] = code
	}
	return code
}

func (f *frame) registersFor(code *registerCode) []scalar {
	if cap(f.regs) < len(code.types) {
		f.regs = make([]scalar, len(code.types))
	}
	return f.regs[:len(code.types)]
}

func (in *interp) runRegisters(f *frame, code *registerCode, regs []scalar) scalar {
	for pc := 0; ; {
		i := &code.ops[pc]
		pc++
		switch i.op {
		case regLiteral:
			regs[i.dst] = i.literal
		case regCopy:
			regs[i.dst] = regs[i.x]
		case regIntegerArith:
			e := i.expr.(*ir.Arith)
			regs[i.dst] = scalar{bits: in.integerArith(e.Op, e.T, regs[i.x].bits, regs[i.y].bits, e.Site)}
		case regGenericArith:
			e := i.expr.(*ir.Arith)
			regs[i.dst] = scalar{bits: in.genericIntegerArith(e, regs[i.x].bits, regs[i.y].bits)}
		case regFloatArith:
			e := i.expr.(*ir.Arith)
			v := scalarFloatArith(e.Op, regs[i.x].float(), regs[i.y].float(), e.T.Bits)
			regs[i.dst] = scalar{bits: int64(math.Float64bits(v))}
		case regNeg:
			regs[i.dst] = scalar{bits: regs[i.x].bits ^ math.MinInt64}
		case regCompare:
			e := i.expr.(*ir.Compare)
			t := code.types[i.x]
			regs[i.dst] = scalarBool(compareScalars(e.Op, t, regs[i.x], regs[i.y]))
		case regConvert:
			e := i.expr.(*ir.Convert)
			regs[i.dst] = packScalar(in.convert(regs[i.x].value(code.types[i.x]), e.To, e.Site))
		case regRequire:
			if regs[i.x].null {
				in.fail(diagnostics.RunNullValue, i.expr.(*ir.RequireValue).Site, "operation requires a non-null value")
			}
		case regIsNull:
			regs[i.dst] = scalarBool(regs[i.x].null)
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
			var result scalar
			if callee := in.registerCode(call.fn); callee != nil {
				fr := in.acquireFrame(call.site)
				target := fr.registersFor(callee)
				for n, r := range call.args {
					target[call.fn.Params[n].Slot] = regs[r]
				}
				result = in.runRegisters(fr, callee, target)
				in.releaseCalls(in.depth - 1)
			} else {
				start := f.reserveArgs(len(call.args))
				for n, r := range call.args {
					f.args[start+n] = regs[r].value(code.types[r])
				}
				v := in.callClosure(in.acquireFrame(call.site), call.fn, f.args[start:])
				f.releaseArgs(start)
				result = packScalar(v)
			}
			if i.dst >= 0 {
				regs[i.dst] = result
			}
		case regReturn:
			if i.x < 0 {
				return scalar{}
			}
			return regs[i.x]
		}
	}
}

func compareScalars(op ir.Operator, t *types.Type, x, y scalar) bool {
	switch {
	case x.null || y.null:
		return compareNulls(op, x.null, y.null)
	case t.Kind == types.Float:
		return compareFloats(op, x.float(), y.float())
	case t.Kind == types.Bool:
		if (x.bits != 0) != (y.bits != 0) {
			return compareOrder(op, 1)
		}
		return compareOrder(op, 0)
	default:
		return compareIntegers(op, t.Kind, t.Bits, x.bits, y.bits)
	}
}
