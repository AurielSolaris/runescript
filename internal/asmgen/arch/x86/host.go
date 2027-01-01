package x86

import (
	"strconv"

	"github.com/AurielSolaris/runescript/internal/asmgen/abi"
	"github.com/AurielSolaris/runescript/internal/diagnostics"
	"github.com/AurielSolaris/runescript/internal/ir"
	"github.com/AurielSolaris/runescript/internal/types"
)

func (g *generator) host(op, count int, site string) {
	g.address("ecx", site)
	g.helper("rs_host", strconv.Itoa(op), "ebx", strconv.Itoa(count), "ecx")
	g.checkPending()
	g.drop(count)
}

func (g *generator) indexSet(s *ir.IndexSet) {
	if !abi.SlotArray(s.X.Type()) {
		g.unsupported("assignment into %s", s.X.Type())
		return
	}
	site := g.site(diagnostics.RunIndex, s.Site, "%s")
	g.args([]ir.Expr{s.X, s.I})
	if s.Compound {
		// Keep the receiver, never a backing pointer, live across calls in the RHS.
		g.load("esp", 8)
		g.push()
		g.load("esp", 8)
		g.push()
		g.host(abi.HostIndex, 2, site)
		g.push()
		old := g.old
		g.old = g.words
		g.expr(s.Value)
		g.old = old
		g.drop(1)
	} else {
		g.expr(s.Value)
	}
	g.push()
	g.host(abi.HostArraySet, 3, site)
}

func (g *generator) trace(e *ir.Trace) {
	kinds := make([]int, len(e.Args))
	for i, arg := range e.Args {
		t := arg.Type()
		if t.Kind == types.Struct {
			g.args(abi.StructTraceArgs(arg))
			g.host(abi.HostFormatStruct, 2, "")
		} else {
			if !abi.TraceSupported(t) {
				g.unsupported("trace argument type %s", t)
				return
			}
			kinds[i] = abi.TraceKind(t)
			g.expr(arg)
		}
		g.push()
	}
	if len(e.Args) == 0 {
		g.helper("rs_print", "ebx", "-3", "10", "0")
	}
	for i, kind := range kinds {
		sep := 32
		if i == len(e.Args)-1 {
			sep = 10
		}
		g.line("    lea ecx, [esp+%d]", 8*(len(e.Args)-1-i))
		g.helper("rs_print", "ecx", strconv.Itoa(kind), strconv.Itoa(sep), "0")
	}
	g.drop(len(e.Args))
}

func (g *generator) native(e *ir.CallNative) {
	f := e.Func
	g.args(e.Args)
	if f.Package == "math" && f.Name == "sqrt" {
		if g.simd {
			g.line("    movsd xmm0, [esp]")
			g.line("    sqrtsd xmm0, xmm0")
			if f.Result.Bits == 32 {
				g.line("    cvtsd2ss xmm0, xmm0\n    cvtss2sd xmm0, xmm0")
			}
			g.line("    movsd [esp], xmm0")
			g.load("esp", 0)
		} else {
			g.helper("rs_float", "ebx", strconv.Itoa(int('s')), strconv.Itoa(f.Result.Bits), "0")
		}
		g.drop(1)
		return
	}
	if f.Package == "math" && f.Name == "signbit" {
		g.load("esp", 0)
		g.drop(1)
		g.floatNaN()
		g.line("    xor al, 1\n    shr edx, 31\n    and eax, edx\n    xor edx, edx")
		return
	}
	op, ok := abi.HostFunctions[f.Package+"."+f.JSName]
	if !ok {
		g.unsupported("native function %s.%s", f.Package, f.Name)
		return
	}
	message := e.Pkg + "." + f.Name + ": %s"
	if op >= abi.HostAsyncSpawn && op <= abi.HostAsyncAwait {
		g.asyncCall(op, e, message)
		return
	}
	if abi.UsesUIDesktop(op) {
		g.uiDesktop = true
	}
	if abi.UsesGraphics(op) {
		g.graphics = true
		message = "%s"
	}
	if abi.UsesMatrix(op) {
		g.matrix = true
		nullSite := g.site(diagnostics.RunNullValue, e.Site, "%s")
		g.address("eax", nullSite)
		g.line("    xor edx, edx")
		g.push()
		g.host(op, len(e.Args)+1, g.site(diagnostics.RunNativeFailed, e.Site, message))
		return
	}
	if abi.UsesCrypto(op) {
		g.crypto = true
		nullSite := g.site(diagnostics.RunNullValue, e.Site, "operation requires a non-null value")
		g.address("eax", nullSite)
		g.line("    xor edx, edx")
		g.push()
		g.host(op, len(e.Args)+1, g.site(diagnostics.RunNativeFailed, e.Site, message))
		return
	}
	kind := 0
	if op == abi.HostStringReplacer {
		kind = 3
	}
	if op == abi.HostStringSlice || op == abi.HostStreamCommonPrefix || op == abi.HostStreamCountByte {
		kind = 1
	}
	if op == abi.HostStringJoin || op == abi.HostStringReplacer {
		next, done := g.label(), g.label()
		g.line("    mov eax, [esp+%d]\n    mov ecx, [eax]\n    mov eax, [eax+4]", 8*(len(e.Args)-1))
		g.mark(next)
		g.line("    test ecx, ecx")
		g.jump("jz", done)
		g.line("    cmp dword [eax], 0")
		g.guard("jne", diagnostics.RunNullValue, e.Site, "operation requires a non-null value")
		g.line("    add eax, 8\n    dec ecx")
		g.jump("jmp", next)
		g.mark(done)
	}
	g.host(op, len(e.Args), g.siteKind(diagnostics.RunNativeFailed, e.Site, message, kind))
	if f.Result.Kind == types.Signed && types.IntBits(f.Result) < 64 {
		g.push()
		g.integer(0, types.IntBits(f.Result), g.site(diagnostics.RunOverflow, e.Site, e.Pkg+"."+f.Name+" returned %lld, which does not fit in '"+f.Result.Name+"'"), 1)
	}
}

func (g *generator) staticKey(init *ir.Func) ir.Expr {
	return &ir.IntConst{T: types.Int, Value: int64(g.functionID(init))}
}

func (g *generator) staticGet(init *ir.Func, site ir.Span) {
	key := g.staticKey(init)
	ready, raised, done := g.label(), g.label(), g.label()
	g.expr(key)
	g.push()
	g.host(abi.HostStaticPrepare, 1, g.site(diagnostics.RunNativeFailed, site, "%s"))
	g.line("    test eax, eax")
	g.jump("jnz", ready)
	g.pushHandler(raised)
	g.expr(key)
	g.push()
	g.call(init, nil, site)
	g.push()
	g.host(abi.HostStaticWrite, 2, "")
	g.popHandler()
	g.jump("jmp", done)
	g.mark(ready)
	g.expr(key)
	g.push()
	g.host(abi.HostStaticRead, 1, "")
	g.jump("jmp", done)
	g.mark(raised)
	g.push()
	g.expr(key)
	g.push()
	g.host(abi.HostStaticReset, 1, "")
	g.load("esp", 0)
	g.drop(1)
	g.line("    jmp raise")
	g.mark(done)
}
