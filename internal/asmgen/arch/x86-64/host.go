package x64

import (
	"fmt"

	"github.com/AurielSolaris/runescript/internal/asmgen/abi"
	"github.com/AurielSolaris/runescript/internal/diagnostics"
	"github.com/AurielSolaris/runescript/internal/ir"
	"github.com/AurielSolaris/runescript/internal/types"
)

const hostHeader = `%define RS_RUNTIME 1
extern rs_init, rs_host, rs_pending, rs_make_fault, rs_uncaught, rs_trace_value
extern rs_alloc_struct
extern rs_async_finish
`

func (g *generator) emitNull(t *types.Type) {
	g.host = true
	if bits, ok := abi.NullBits(t); ok {
		g.line("    mov rax, 0x%x", bits)
	} else {
		g.unsupported("nullable %s", t)
	}
}

// testNull emits a comparison if this representation can contain null.
func (g *generator) testNull(t *types.Type) bool {
	bits, ok := abi.NullBits(t)
	if bits == 0 {
		g.line("    test rax, rax")
	} else {
		g.line("    mov rdx, 0x%x\n    cmp rax, rdx", bits)
	}
	return ok
}

func (g *generator) require(t *types.Type, site ir.Span) {
	g.line("%%ifdef RS_RUNTIME")
	if g.testNull(t) {
		g.jump("je", g.fault(diagnostics.RunNullValue, site, "operation requires a non-null value"))
	}
	g.line("%%endif")
}

func (g *generator) compare(e *ir.Compare) {
	if e.X.Type().Kind == types.Struct {
		g.unsupported("struct comparison")
		return
	}
	if e.X.Type().Kind == types.String {
		g.stringCompare(e.X, e.Y)
		g.line("    test rax, rax")
		return
	}
	g.operands(e.X, e.Y)
	g.line("    cmp rax, rcx")
}

func (g *generator) index(e *ir.Index) {
	if !abi.SlotArray(e.X.Type()) {
		g.unsupported("indexing %s", e.X.Type())
		return
	}
	site := g.faultFormat(diagnostics.RunIndex, e.Site, "%s")
	g.operands(e.X, e.I)
	g.line("    mov rdx, rax")
	g.access(abi.HostIndex, abi.ArrayLayout(e.X.Type().Elem), site)
}

func (g *generator) arrayLiteral(e *ir.ArrayLit) {
	if !abi.SlotArray(e.T) {
		g.unsupported("literal of type %s", e.T)
		return
	}
	args := make([]ir.Expr, 1, 1+len(e.Elems))
	args[0] = &ir.IntConst{T: types.Int, Value: int64(abi.ArrayLayout(e.T.Elem))}
	args = append(args, e.Elems...)
	g.hostCall(abi.HostArrayNew, args, nil)
}

func (g *generator) indexSet(s *ir.IndexSet) {
	if !abi.SlotArray(s.X.Type()) {
		g.unsupported("assignment into %s", s.X.Type())
		return
	}
	site := g.faultFormat(diagnostics.RunIndex, s.Site, "%s")
	layout := abi.ArrayLayout(s.X.Type().Elem)
	g.operands(s.X, s.I)
	if !s.Compound && g.direct(s.Value, "r8") {
		g.line("    mov rdx, rax\n    mov rax, r8")
		g.access(abi.HostArraySet, layout, site)
		return
	}
	// A value expression may call, allocate or resize the array. Preserve
	// the receiver and index, never the address of its backing storage.
	g.push()
	g.pushReg("rcx")
	if s.Compound {
		g.line("    mov rdx, rax")
		g.access(abi.HostIndex, layout, site)
		g.push()
		old := g.oldIndexWord
		g.oldIndexWord = g.words
		g.expr(s.Value)
		g.oldIndexWord = old
		g.pop("rcx")
	} else {
		g.expr(s.Value)
	}
	g.pop("rcx")
	g.pop("rdx")
	g.access(abi.HostArraySet, layout, site)
}

func (g *generator) structLiteral(e *ir.StructLit) {
	for _, init := range e.Inits {
		g.expr(init.Value)
		g.push()
	}
	g.allocStruct(len(e.T.Fields))
	for i := len(e.Inits) - 1; i >= 0; i-- {
		g.pop("rcx")
		g.line("    mov [rax+%d], rcx", 8*e.Inits[i].Index)
	}
}

func (g *generator) objectNew(e *ir.ObjectNew) {
	g.hostCall(abi.HostObjectNew, abi.ObjectArgs(e), nil)
}

func (g *generator) objectSet(s *ir.ObjectSet) {
	g.expr(s.X)
	g.push()
	if s.Compound {
		g.line("    mov rax, [rax+%d]", 8*s.Index)
		g.push()
		old := g.oldIndexWord
		g.oldIndexWord = g.words
		g.expr(s.Value)
		g.oldIndexWord = old
		g.pop("rcx")
	} else {
		g.expr(s.Value)
	}
	g.pop("rcx")
	g.line("    mov [rcx+%d], rax", 8*s.Index)
}

func (g *generator) structWith(e *ir.WithField, reuse bool) {
	g.expr(e.X)
	g.push()
	g.expr(e.Value)
	if reuse {
		g.pop("rcx")
		g.line("    mov [rcx+%d], rax", 8*e.Index)
		return
	}
	g.push()
	fields := len(e.X.Type().Fields)
	g.allocStruct(fields)
	g.pop("rdx")
	g.pop("rsi")
	const inlineCopyFields = 8
	if fields <= inlineCopyFields {
		for i := range fields {
			if i != e.Index {
				g.line("    mov rcx, [rsi+%d]\n    mov [rax+%d], rcx", 8*i, 8*i)
			}
		}
	} else {
		g.line("    mov rdi, rax\n    mov ecx, %d\n    rep movsq", fields)
	}
	g.line("    mov [rax+%d], rdx", 8*e.Index)
}

// The call collects before allocating, so all live fields must already be
// on the private stack. The caller fills every slot before the next call.
func (g *generator) allocStruct(fields int) {
	g.host = true
	g.line("    mov edi, %d\n    mov rsi, rsp", fields)
	g.line("    mov rbx, rsp\n    and rsp, -16\n    call rs_alloc_struct wrt ..plt\n    mov rsp, rbx")
}

func (g *generator) native(e *ir.CallNative) {
	f := e.Func
	if f.Package == "math" && (f.Name == "sqrt" || f.Name == "signbit") {
		g.expr(e.Args[0])
		if f.Name == "signbit" {
			g.line("    movq xmm0, rax\n    shr rax, 63\n    ucomisd xmm0, xmm0\n    setnp cl\n    and al, cl")
		} else {
			g.line("    movq xmm0, rax\n    sqrtsd xmm0, xmm0")
			g.floatResult(f.Result.Bits)
		}
		return
	}
	op, ok := abi.HostFunctions[f.Package+"."+f.JSName]
	if !ok {
		g.unsupported("native function %s.%s", f.Package, f.Name)
		return
	}
	message := e.Pkg + "." + f.Name + ": %s"
	if abi.UsesUIDesktop(op) {
		g.uiDesktop = true
	}
	if abi.UsesGraphics(op) {
		g.graphics = true
		message = "%s"
	}
	kind := 0
	if op == abi.HostStringReplacer {
		kind = 3
	}
	if op == abi.HostStringSlice || op == abi.HostStreamCommonPrefix || op == abi.HostStreamCountByte {
		kind = 1 // std:string slice faults are RangeError.
	}
	site := g.faultFormatKind(diagnostics.RunNativeFailed, e.Site, message, kind)
	if op >= abi.HostAsyncSpawn && op <= abi.HostAsyncAwait {
		g.asyncCall(op, e, site)
		return
	}
	if abi.UsesMatrix(op) {
		g.host, g.matrix = true, true
		for _, arg := range e.Args {
			g.expr(arg)
			g.push()
		}
		nullSite := g.faultFormat(diagnostics.RunNullValue, e.Site, "%s")
		g.line("    lea rax, [rs_data_%d]", nullSite)
		g.push()
		g.invokeHost(op, len(e.Args)+1, &site)
		return
	}
	if abi.UsesCrypto(op) {
		g.host, g.crypto = true, true
		for _, arg := range e.Args {
			g.expr(arg)
			g.push()
		}
		nullSite := g.faultFormat(diagnostics.RunNullValue, e.Site, "operation requires a non-null value")
		g.line("    lea rax, [rs_data_%d]", nullSite)
		g.push()
		g.invokeHost(op, len(e.Args)+1, &site)
		return
	}
	if op == abi.HostStringJoin || op == abi.HostStringReplacer {
		g.stringArrayCall(op, e, site)
		return
	}
	g.hostCall(op, e.Args, &site)
	if f.Result.Kind == types.Signed && types.IntBits(f.Result) < 64 {
		fault := g.label()
		format := e.Pkg + "." + f.Name + " returned %ld, which does not fit in '" + f.Result.Name + "'"
		data := g.faultFormat(diagnostics.RunOverflow, e.Site, format)
		fmt.Fprintf(&g.cold, "rs_L%d:\n    mov rdx, rax\n    lea rsi, [rs_data_%d]\n    jmp rs_fault\n", fault, data)
		g.rangeCheck(f.Result, fault)
	}
}

// The VM checks each array element when crossing a stdlib boundary.
func (g *generator) stringArrayCall(op int, e *ir.CallNative, site int) {
	g.host = true
	for _, arg := range e.Args {
		g.expr(arg)
		g.push()
	}
	next, done := g.label(), g.label()
	fault := g.fault(diagnostics.RunNullValue, e.Site, "operation requires a non-null value")
	g.line("    mov rax, [rsp+%d]\n    mov rcx, [rax]\n    mov rax, [rax+8]", 8*(len(e.Args)-1))
	g.mark(next)
	g.line("    test rcx, rcx")
	g.jump("jz", done)
	g.line("    cmp qword [rax], 0")
	g.jump("je", fault)
	g.line("    add rax, 8\n    dec rcx")
	g.jump("jmp", next)
	g.mark(done)
	g.invokeHost(op, len(e.Args), &site)
}

func (g *generator) hostCall(op int, args []ir.Expr, site *int) {
	g.host = true
	for _, arg := range args {
		g.expr(arg)
		g.push()
	}
	g.invokeHost(op, len(args), site)
}

func (g *generator) slotAccess(op, layout int) {
	g.line("    mov rdx, [rdx+8]")
	if op == abi.HostIndex {
		switch layout {
		case abi.ArraySigned32:
			g.line("    movsxd rax, dword [rdx+rcx*4]")
		case abi.ArrayUnsigned32:
			g.line("    mov eax, [rdx+rcx*4]")
		case abi.ArrayAdaptiveByte:
			g.line("    movzx eax, byte [rdx+rcx]")
		default:
			g.line("    mov rax, [rdx+rcx*8]")
		}
		return
	}
	if layout == abi.ArrayAdaptiveByte {
		g.line("    mov [rdx+rcx], al")
	} else if layout == abi.ArraySigned32 || layout == abi.ArrayUnsigned32 {
		g.line("    mov [rdx+rcx*4], eax")
	} else {
		g.line("    mov [rdx+rcx*8], rax")
	}
	g.line("    xor eax, eax")
}

// access takes the array in RDX, index in RCX and store value in RAX.
// Only faults and widening need the runtime's stack calling convention.
func (g *generator) access(op, layout, site int) {
	g.host = true
	slow, done := g.label(), g.label()
	g.line("    cmp rcx, [rdx]")
	g.jump("jae", slow) // unsigned comparison rejects negative indices too
	if layout == abi.ArrayAdaptive64 || layout == abi.ArrayAdaptiveUnsigned || layout == abi.ArrayAdaptiveByte {
		wide := g.label()
		g.line("    cmp byte [rdx+24], %d", layout)
		g.jump("jne", wide)
		packed := abi.ArraySigned32
		move := "movsxd r8, eax"
		switch layout {
		case abi.ArrayAdaptiveUnsigned:
			packed, move = abi.ArrayUnsigned32, "mov r8d, eax"
		case abi.ArrayAdaptiveByte:
			packed, move = abi.ArrayAdaptiveByte, "movzx r8d, al"
		}
		if op == abi.HostArraySet {
			g.line("    %s\n    cmp r8, rax", move)
			g.jump("jne", slow)
		}
		g.slotAccess(op, packed)
		g.jump("jmp", done)
		g.mark(wide)
		layout = abi.ArrayWord
	}
	g.slotAccess(op, layout)
	g.mark(done)
	g.emitCold = true
	g.mark(slow)
	g.pushReg("rdx")
	g.pushReg("rcx")
	count := 2
	if op == abi.HostArraySet {
		g.push()
		count++
	}
	g.invokeHost(op, count, &site)
	g.jump("jmp", done)
	g.emitCold = false
}

func (g *generator) stringCompare(x, y ir.Expr) {
	g.host = true
	g.operands(x, y)
	slow, done := g.label(), g.label()
	for _, reg := range []string{"rax", "rcx"} {
		g.line("    test %s, %s", reg, reg)
		g.jump("jz", slow)
		g.line("    cmp qword [%s], 1", reg)
		g.jump("jne", slow)
	}
	g.line("    movzx eax, byte [rax+8]\n    movzx ecx, byte [rcx+8]\n    sub rax, rcx")
	g.mark(done)
	g.emitCold = true
	g.mark(slow)
	g.push()
	g.pushReg("rcx")
	g.invokeHost(abi.HostCompare, 2, nil)
	g.jump("jmp", done)
	g.emitCold = false
}

func (g *generator) invokeHost(op, count int, site *int) {
	done := g.label()
	g.line("    mov edi, %d\n    mov rsi, rsp\n    mov edx, %d", op, count)
	if site == nil {
		g.line("    xor ecx, ecx")
	} else {
		g.line("    lea rcx, [rs_data_%d]", *site)
	}
	g.line("    mov rbx, rsp\n    and rsp, -16\n    call rs_host wrt ..plt\n    mov rsp, rbx")
	g.line("    mov r11, [rel rs_pending wrt ..got]\n    cmp qword [r11], 0")
	g.jump("je", done)
	g.line("    mov rax, [r11]\n    mov qword [r11], 0\n    jmp rs_raise")
	g.mark(done)
	if count > 0 {
		g.line("    add rsp, %d", 8*count)
		g.words -= count
	}
}

func (g *generator) stringLiteral(s string) int { return g.dataLiteral(s, len(s)) }

func (g *generator) dataLiteral(s string, header ...int) int {
	id := g.label()
	fmt.Fprintf(&g.data, "align 8, db 0\nrs_data_%d:\n", id)
	for _, word := range header {
		fmt.Fprintf(&g.data, "    dq %d\n", word)
	}
	for start := 0; start < len(s); start += 32 {
		fmt.Fprintf(&g.data, "    db %d", s[start])
		for i := start + 1; i < min(start+32, len(s)); i++ {
			fmt.Fprintf(&g.data, ",%d", s[i])
		}
		g.data.WriteByte('\n')
	}
	g.data.WriteString("    db 0\n")
	return id
}

func (g *generator) staticKey(init *ir.Func) ir.Expr {
	return &ir.IntConst{T: types.Int, Value: int64(g.functionID(init))}
}

func (g *generator) staticGet(init *ir.Func, site ir.Span) {
	key := g.staticKey(init)
	at := g.faultFormat(diagnostics.RunNativeFailed, site, "%s")
	ready, raised, done := g.label(), g.label(), g.label()
	g.hostCall(abi.HostStaticPrepare, []ir.Expr{key}, &at)
	g.line("    test rax, rax")
	g.jump("jnz", ready)
	g.pushHandler(raised)
	g.expr(key)
	g.push()
	g.call(&ir.CallFunc{Func: init, Site: site})
	g.push()
	g.invokeHost(abi.HostStaticWrite, 2, nil)
	g.popHandler()
	g.jump("jmp", done)
	g.mark(ready)
	g.hostCall(abi.HostStaticRead, []ir.Expr{key}, nil)
	g.jump("jmp", done)
	g.mark(raised)
	g.push()
	g.hostCall(abi.HostStaticReset, []ir.Expr{key}, nil)
	g.pop("rax")
	g.line("    jmp rs_raise")
	g.mark(done)
}
