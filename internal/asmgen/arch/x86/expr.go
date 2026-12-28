package x86

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/AurielSolaris/runescript/internal/asmgen/abi"
	"github.com/AurielSolaris/runescript/internal/diagnostics"
	"github.com/AurielSolaris/runescript/internal/ir"
	"github.com/AurielSolaris/runescript/internal/types"
)

func (g *generator) constant(bits uint64) {
	g.line("    mov eax, %d\n    mov edx, %d", uint32(bits), uint32(bits>>32))
}

func (g *generator) pointer(label string) { g.address("eax", label); g.line("    xor edx, edx") }
func (g *generator) nullTest(t *types.Type) {
	switch {
	case abi.Reference(t):
		g.line("    test eax, eax")
	default:
		if bits, ok := abi.NullBits(t); ok {
			g.line("    mov ecx, eax\n    xor ecx, %d", uint32(bits))
			g.line("    push edx\n    xor edx, %d\n    or ecx, edx\n    pop edx", uint32(bits>>32))
		} else {
			g.line("    mov ecx, 1\n    test ecx, ecx")
		}
	}
}

func (g *generator) expr(e ir.Expr) {
	if g.err != nil {
		return
	}
	if t := e.Type(); t.Kind != types.Void && !abi.Supported(t) {
		g.unsupported("expression type %s", t)
		return
	}
	switch e := e.(type) {
	case *ir.StaticGet:
		g.staticGet(e.Init, e.Site)
	case *ir.Load:
		g.load("ebp", -8*(e.Var.Slot+1))
	case *ir.IntConst:
		g.constant(uint64(e.Value))
	case *ir.CharConst:
		g.constant(uint64(e.Value))
	case *ir.FloatConst:
		g.constant(math.Float64bits(e.Value))
	case *ir.BoolConst:
		if e.Value {
			g.constant(1)
		} else {
			g.constant(0)
		}
	case *ir.StringConst:
		g.pointer(g.literal(e.Value, len(e.Value)))
	case *ir.Null:
		if bits, ok := abi.NullBits(e.T); ok {
			g.constant(bits)
		} else {
			g.unsupported("nullable %s", e.T)
		}
	case *ir.RequireValue:
		g.expr(e.X)
		if _, ok := abi.NullBits(e.X.Type()); ok {
			g.nullTest(e.X.Type())
			g.guard("jne", diagnostics.RunNullValue, e.Site, "operation requires a non-null value")
		}
	case *ir.IsNull:
		g.expr(e.X)
		g.nullTest(e.X.Type())
		g.line("    sete al\n    movzx eax, al\n    xor edx, edx")
	case *ir.Not:
		g.expr(e.X)
		g.line("    xor eax, 1")
	case *ir.Neg:
		g.expr(e.X)
		g.line("    btc edx, 31")
	case *ir.FloatTest:
		g.expr(e.X)
		if e.Name == "isNaN" {
			g.floatNaN()
		} else {
			g.line("    and edx, 0x7ff00000\n    cmp edx, 0x7ff00000\n    setne al")
		}
		g.line("    movzx eax, al\n    xor edx, edx")
	case *ir.Logic:
		done := g.label()
		g.expr(e.X)
		g.line("    test eax, eax")
		if e.Op == ir.OpOr {
			g.jump("jnz", done)
		} else {
			g.jump("jz", done)
		}
		g.expr(e.Y)
		g.mark(done)
	case *ir.Arith:
		g.arith(e)
	case *ir.Compare:
		g.compare(e)
	case *ir.Convert:
		g.convert(e)
	case *ir.ArrayLen:
		g.expr(e.X)
		g.line("    mov eax, [eax]\n    xor edx, edx")
	case *ir.Index:
		if !abi.SlotArray(e.X.Type()) {
			g.unsupported("indexing %s", e.X.Type())
			return
		}
		g.args([]ir.Expr{e.X, e.I})
		g.host(abi.HostIndex, 2, g.site(diagnostics.RunIndex, e.Site, "%s"))
	case *ir.IndexOld:
		g.load("esp", 8*(g.words-g.old))
	case *ir.SetLit:
		g.constant(uint64(abi.SetLayout(e.T.Elem)))
		g.push()
		g.args(e.Elems)
		g.host(abi.HostSetNew, 1+len(e.Elems), g.site(diagnostics.RunSetDuplicate, e.Site, "%s"))
	case *ir.SetCall:
		g.args([]ir.Expr{e.X, e.Value})
		if e.Method == "contains" {
			g.host(abi.HostSetContains, 2, "")
		} else {
			g.host(abi.HostSetAppend, 2, g.site(diagnostics.RunSetDuplicate, e.Site, "%s"))
		}
	case *ir.ArrayLit:
		if !abi.SlotArray(e.T) {
			g.unsupported("array literal %s", e.T)
			return
		}
		g.constant(uint64(abi.ArrayLayout(e.T.Elem)))
		g.push()
		g.args(e.Elems)
		g.host(abi.HostArrayNew, 1+len(e.Elems), "")
	case *ir.ArrayPop:
		if !abi.SlotArray(e.X.Type()) {
			g.unsupported("pop on %s", e.X.Type())
			return
		}
		g.expr(e.X)
		g.push()
		g.host(abi.HostArrayPop, 1, g.site(diagnostics.RunIndex, e.Site, "%s"))
	case *ir.ArrayCall:
		if e.Method == "sort" && abi.SlotArray(e.X.Type()) {
			g.expr(abi.ArraySort(e))
			return
		}
		op, args, ok := abi.ArrayMethod(e)
		if !ok || !abi.SlotArray(e.X.Type()) {
			g.unsupported("array method %s on %s", e.Method, e.X.Type())
			return
		}
		g.args(args)
		g.host(op, len(args), g.site(diagnostics.RunIndex, e.Site, "%s"))
	case *ir.ArrayPush:
		if !abi.SlotArray(e.X.Type()) {
			g.unsupported("push on %s", e.X.Type())
			return
		}
		g.args([]ir.Expr{e.X, e.V})
		g.host(abi.HostArrayPush, 2, "")
	case *ir.Concat:
		g.args(e.Parts)
		g.host(abi.HostConcat, len(e.Parts), "")
	case *ir.FuncRef:
		g.pointer(fmt.Sprintf("fn%d", g.functionID(e.Func)))
		g.line("    inc eax")
	case *ir.Lambda:
		g.pointer(fmt.Sprintf("fn%d", g.functionID(e.Func)))
		g.line("    inc eax")
	case *ir.BoundMethod:
		g.expr(e.Receiver)
		g.push()
		g.helper("rs_alloc_struct", "2", "ebx")
		g.address("ecx", fmt.Sprintf("fn%d", g.functionID(e.Func)))
		g.line("    mov [eax], ecx\n    mov dword [eax+4], 0\n    pop dword [eax+8]\n    pop dword [eax+12]\n    xor edx, edx")
		g.words--
	case *ir.CallFunc:
		g.call(e.Func, e.Args, e.Site)
	case *ir.CallValue:
		g.expr(e.Callee)
		g.push()
		g.call(nil, e.Args, e.Site)
	case *ir.CallNative:
		g.native(e)
	case *ir.InlineAsm:
		g.inlineAsm(e)
	case *ir.Trace:
		g.trace(e)
	case *ir.NewError:
		g.args(abi.NewErrorArgs(e))
		g.host(abi.HostNewError, 3, "")
	case *ir.Field:
		g.args(abi.ErrorFieldArgs(e))
		g.host(abi.HostErrorField, 2, "")
	case *ir.ObjectGet:
		g.expr(e.X)
		g.load("eax", 8*e.Index)
	case *ir.ObjectNew:
		args := abi.ObjectArgs(e)
		g.args(args)
		g.host(abi.HostObjectNew, len(args), "")
	case *ir.GetField:
		g.expr(e.X)
		g.load("eax", 8*e.Index)
	case *ir.StructLit:
		for _, init := range e.Inits {
			g.expr(init.Value)
			g.push()
		}
		g.helper("rs_alloc_struct", strconv.Itoa(len(e.T.Fields)), "ebx")
		for i := len(e.Inits) - 1; i >= 0; i-- {
			off := 8 * e.Inits[i].Index
			g.line("    pop dword [eax+%d]\n    pop dword [eax+%d]", off, off+4)
			g.words--
		}
		g.line("    xor edx, edx")
	case *ir.WithField:
		g.args([]ir.Expr{e.X, e.Value})
		count := len(e.X.Type().Fields)
		g.helper("rs_alloc_struct", strconv.Itoa(count), "ebx")
		g.line("    mov ecx, [esp+8]")
		for i := range count {
			if i == e.Index {
				continue
			}
			g.copySlot(i, "ecx", 8*i)
		}
		g.copySlot(e.Index, "esp", 0)
		g.line("    xor edx, edx")
		g.drop(2)
	default:
		g.unsupported("expression %T", e)
	}
}

// floatNaN tests EDX:EAX and puts the result in AL, preserving both ECX and EDX.
func (g *generator) floatNaN() {
	nan := g.label()
	g.line("    push edx\n    and edx, 0x7fffffff\n    cmp edx, 0x7ff00000\n    pop edx")
	g.jump("jne", nan)
	g.line("    test eax, eax\n    setne al")
	done := g.label()
	g.jump("jmp", done)
	g.mark(nan)
	g.line("    seta al")
	g.mark(done)
}

// copySlot preserves the destination object in EAX and the source base.
func (g *generator) copySlot(index int, base string, offset int) {
	if g.simd {
		g.line("    movq xmm0, [%s+%d]\n    movq [eax+%d], xmm0", base, offset, 8*index)
		return
	}
	for half := 0; half < 8; half += 4 {
		g.line("    mov edx, [%s+%d]\n    mov [eax+%d], edx", base, offset+half, 8*index+half)
	}
}

func (g *generator) compare(e *ir.Compare) {
	kind := e.X.Type().Kind
	if args := abi.EqualityArgs(e); args != nil {
		g.args(args)
		g.host(abi.HostEqual, len(args), "")
		if e.Op == ir.OpNotEqual {
			g.line("    xor eax, 1")
		}
		return
	}
	g.args([]ir.Expr{e.X, e.Y})
	cc := map[ir.Operator]string{ir.OpEqual: "e", ir.OpNotEqual: "ne", ir.OpLess: "b", ir.OpLessEqual: "be", ir.OpGreater: "a", ir.OpGreaterEqual: "ae"}[e.Op]
	if kind == types.Float {
		if g.simd {
			g.line("    movsd xmm0, [esp+8]\n    movsd xmm1, [esp]")
			g.drop(2)
			g.line("    ucomisd xmm0, xmm1")
		} else {
			g.line("    fld qword [esp]\n    fld qword [esp+8]\n    fucompp")
			g.drop(2)
			g.line("    fstsw ax\n    sahf")
		}
		g.line("    set%s al", cc)
		if e.Op == ir.OpNotEqual {
			g.line("    setp cl\n    or al, cl")
		} else {
			g.line("    setnp cl\n    and al, cl")
		}
	} else {
		if kind == types.String {
			g.host(abi.HostCompare, 2, "")
			g.push()
			g.constant(0)
			g.push()
		}
		// Bias both high halves to compare signed values as unsigned pairs.
		low, done := g.label(), g.label()
		g.line("    mov eax, [esp+12]\n    mov edx, [esp+4]")
		if kind != types.Unsigned {
			g.line("    btc eax, 31\n    btc edx, 31")
		}
		g.line("    cmp eax, edx")
		g.jump("je", low)
		g.line("    set%s al", cc)
		g.jump("jmp", done)
		g.mark(low)
		g.line("    mov eax, [esp+8]\n    cmp eax, [esp]\n    set%s al", cc)
		g.mark(done)
		g.drop(2)
	}
	g.line("    movzx eax, al\n    xor edx, edx")
}

func (g *generator) integer(op int, width int, site string, n int) {
	g.address("ecx", site)
	g.helper("rs_integer", "ebx", strconv.Itoa(op), strconv.Itoa(width), "ecx")
	g.checkPending()
	g.drop(n)
}

func (g *generator) arith(e *ir.Arith) {
	if e.T.Kind == types.Unsigned && types.IntBits(e.T) == 64 {
		g.unsupported("arithmetic on %s", e.T)
		return
	}
	g.args([]ir.Expr{e.X, e.Y})
	op := int(e.Op.String()[0])
	if e.T.Kind == types.Float {
		g.helper("rs_float", "ebx", strconv.Itoa(op), strconv.Itoa(e.T.Bits), "0")
		g.drop(2)
		return
	}
	if e.Op == ir.OpDiv || e.Op == ir.OpMod {
		g.line("    mov ecx, [esp]\n    or ecx, [esp+4]")
		g.guard("jnz", diagnostics.RunDivideByZero, e.Site, "integer division by zero")
	}
	width := types.IntBits(e.T)
	if e.T.Kind == types.Unsigned {
		width = -width
	}
	format := "integer overflow: %lld " + strings.ReplaceAll(e.Op.String(), "%", "%%") + " %lld = %s "
	if e.Wide {
		width = 64
		format += "is beyond the int64 range of intermediate results"
	} else {
		format += "does not fit in '" + e.T.Name + "'"
	}
	g.integer(op, width, g.site(diagnostics.RunOverflow, e.Site, format), 2)
}

func (g *generator) convert(e *ir.Convert) {
	t := e.X.Type()
	g.expr(e.X)
	g.push()
	switch {
	case e.To.Kind == types.Class && t.Kind == types.Class:
		g.drop(1) // the dispatch tag has already checked the concrete class
	case e.To.Kind == types.String && t.Kind == types.String:
		g.drop(1)
	case e.To.Kind == types.String && abi.Scalar(t):
		kind := 0
		if t.Kind == types.Bool {
			kind = 1
		} else if t.Kind == types.Float {
			kind = 64
			if t.Bits == 32 {
				kind = 32
			}
		}
		if t.Kind == types.Char || (t.Kind == types.Unsigned && types.IntBits(t) == 64) {
			kind = abi.TraceKind(t)
		}
		g.constant(uint64(kind))
		g.push()
		g.host(abi.HostFormatValue, 2, "")
	case e.To.Kind == types.Float && (t.Kind == types.Signed || t.Kind == types.Float):
		op := 0
		if t.Kind == types.Signed {
			op = 'i'
		}
		g.helper("rs_float", "ebx", strconv.Itoa(op), strconv.Itoa(e.To.Bits), "0")
		g.drop(1)
	case e.To.Kind == types.Float && t.Kind == types.String:
		g.constant(uint64(e.To.Bits))
		g.push()
		g.pointer(g.literal(e.To.Name, len(e.To.Name)))
		g.push()
		g.host(abi.HostParseFloat, 3, g.siteKind(diagnostics.RunConversion, e.Site, "%s", 2))
	case e.To.Kind == types.Signed && t.Kind == types.String:
		g.constant(uint64(types.IntBits(e.To)))
		g.push()
		g.pointer(g.literal(e.To.Name, len(e.To.Name)))
		g.push()
		g.host(abi.HostParseSigned, 3, g.site(diagnostics.RunConversion, e.Site, "%s"))
	case e.To.Kind == types.Signed && t.Kind == types.Unsigned && types.IntBits(t) < types.IntBits(e.To):
		g.drop(1)
	case e.To.Kind == types.Unsigned && types.IntBits(e.To) <= 32 && t.Kind == types.Signed:
		g.integer(0, -types.IntBits(e.To), g.site(diagnostics.RunConversion, e.Site, "cannot convert %lld to '"+e.To.Name+"': out of range"), 1)
	case e.To.Kind == types.Signed && t.Kind == types.Signed:
		g.integer(0, types.IntBits(e.To), g.site(diagnostics.RunConversion, e.Site, "cannot convert %lld to '"+e.To.Name+"': out of range"), 1)
	default:
		g.unsupported("conversion from %s to %s", t, e.To)
	}
}
