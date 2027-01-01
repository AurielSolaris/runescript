// Package x64 emits NASM assembly for Linux x86-64 with GNU libc.
package x64

import (
	"bytes"
	"fmt"
	"strings"

	"github.com/AurielSolaris/runescript/internal/asmgen/abi"
	"github.com/AurielSolaris/runescript/internal/diagnostics"
	"github.com/AurielSolaris/runescript/internal/ir"
	"github.com/AurielSolaris/runescript/internal/runtime"
	"github.com/AurielSolaris/runescript/internal/types"
)

// Emit compiles the functions reachable from main.
func Emit(p *ir.Program, cSymbols map[*ir.Func]string) ([]byte, error) {
	g := generator{functions: make(map[*ir.Func]int), cSymbols: cSymbols}
	g.functionID(p.Entry)
	g.line("bits 64\ndefault rel\nglobal main\nextern dprintf, exit")
	// A bounded private stack makes the RuneScript depth limit independent
	// of the stack size inherited from the shell.
	g.line("section .bss\nalign 16\nrs_stack: resb 8388608\nrs_stack_top:\nrs_depth: resd 1")
	if len(cSymbols) != 0 {
		g.host = true
		g.line("alignb 8\nrs_c_stack: resq 1")
	}
	g.line("section .text\nmain:")
	if len(cSymbols) != 0 {
		g.line("    mov [rs_c_stack], rsp")
	}
	g.line("    lea rsp, [rs_stack_top]")
	g.line("%%ifdef RS_RUNTIME\n    mov rdx, rsp\n    call rs_init wrt ..plt\n%%endif")
	g.line("    call rs_fn_0\n%%ifdef RS_ASYNC\n    mov edi, eax\n    call rs_async_finish wrt ..plt\n%%endif\n    mov edi, eax\n    call exit wrt ..plt")
	for i := 0; i < len(g.pending); i++ {
		g.function(g.pending[i], i)
		if g.err != nil {
			return nil, g.err
		}
	}
	g.code.WriteString(g.cold.String())
	g.code.WriteString(decimal128)
	if g.async {
		g.code.WriteString(asyncBridge)
	}
	if g.host {
		g.code.WriteString(exceptionRuntime)
	}
	g.line("section .rodata")
	g.code.WriteString(g.data.String())
	g.line("section .note.GNU-stack noalloc noexec nowrite progbits")
	if g.host {
		header := abi.HostMarker
		if g.graphics {
			header += abi.GraphicsMarker
		}
		if g.crypto {
			header += abi.CryptoMarker
		}
		if g.matrix {
			header += abi.MatrixMarker
		}
		if g.uiDesktop {
			header += abi.UIDesktopMarker
		}
		if g.async {
			header += abi.AsyncMarker + abi.AsyncDefine
		}
		return append([]byte(header+hostHeader), g.code.Bytes()...), nil
	}
	return g.code.Bytes(), nil
}

type loopLabels struct{ end, next, handlers, finally int }

type generator struct {
	code, cold, data  bytes.Buffer
	functions         map[*ir.Func]int
	cSymbols          map[*ir.Func]string
	pending           []*ir.Func
	fn                *ir.Func
	labels            int
	words             int // live temporary stack words below the frame slots
	loop              loopLabels
	err               error
	host              bool
	graphics          bool
	uiDesktop         bool
	matrix            bool
	crypto            bool
	async             bool
	handlers, finally int
	oldIndexWord      int
	constructorEnd    int
	regs              registerPlan
	emitCold          bool
}

func (g *generator) line(format string, args ...any) {
	out := &g.code
	if g.emitCold {
		out = &g.cold
	}
	fmt.Fprintf(out, format+"\n", args...)
}

func (g *generator) label() int {
	g.labels++
	return g.labels
}

func (g *generator) mark(id int) { g.line("rs_L%d:", id) }

func (g *generator) jump(op string, id int) { g.line("    %s rs_L%d", op, id) }

func (g *generator) unsupported(format string, args ...any) {
	if g.err == nil {
		g.err = fmt.Errorf("NASM target, function %q: %s", g.fn.Name, fmt.Sprintf(format, args...))
	}
}

func (g *generator) functionID(f *ir.Func) int {
	if id, ok := g.functions[f]; ok {
		return id
	}
	id := len(g.pending)
	g.functions[f] = id
	g.pending = append(g.pending, f)
	return id
}

func (g *generator) function(f *ir.Func, id int) {
	g.fn = f
	g.regs = planRegisters(f)
	if f.Type.Result.Kind != types.Void && !abi.Supported(f.Type.Result) {
		g.unsupported("result type %s", f.Type.Result)
		return
	}
	for _, p := range f.Params {
		if !abi.Supported(p.Type) {
			g.unsupported("parameter type %s", p.Type)
			return
		}
	}
	g.checkStack(0)
	g.line("align 2\nrs_fn_%d:", id)
	g.line("    push rbp\n    mov rbp, rsp")
	if sym := g.cSymbols[f]; sym != "" {
		g.inlineC(f, sym)
		return
	}
	if f.FrameSlots > 0 {
		g.line("    sub rsp, %d", 8*f.FrameSlots)
		g.line("%%ifdef RS_RUNTIME")
		for slot := range f.FrameSlots {
			g.line("    mov qword [rbp-%d], 0", 8*(slot+1))
		}
		g.line("%%endif")
	}
	// Four extra saved words still keep the worst case frame below
	// 72 words (64 locals/temporaries plus saved registers, RBP and PC).
	for i := 0; i < g.regs.saved; i++ {
		g.line("    push r%d", 12+i)
	}
	g.line("    inc dword [rs_depth]")
	for i, p := range f.Params {
		g.line("    mov rax, [rbp+%d]", 8*(1+len(f.Params)-i))
		g.store(p)
	}
	g.stmt(f.Body)
	g.line("    xor eax, eax")
	g.ret()
}

func (g *generator) checkStack(extra int) {
	// Account for both saved frame pointers and return addresses at the
	// language's call-depth limit, leaving room for libc on the native stack.
	if g.fn.FrameSlots+g.words+extra > 64 {
		g.unsupported("native frame exceeds 64 stack slots")
	}
}

func (g *generator) push() { g.pushReg("rax") }

func (g *generator) pushReg(reg string) {
	g.checkStack(1)
	g.words++
	g.line("    push %s", reg)
}

func (g *generator) pop(reg string) {
	g.words--
	g.line("    pop %s", reg)
}

func (g *generator) store(v *ir.Var) {
	if reg := g.regs.locals[v]; reg != "" {
		g.line("    mov %s, rax", reg)
		return
	}
	g.line("    mov [rbp-%d], rax", 8*(v.Slot+1))
}

func (g *generator) ret() {
	for i := 0; i < g.regs.saved; i++ {
		g.line("    mov r%d, [rbp-%d]", 12+i, 8*(g.fn.FrameSlots+1+i))
	}
	g.line("    dec dword [rs_depth]\n    leave\n    ret")
}

func (g *generator) stmt(s ir.Stmt) {
	if g.err != nil {
		return
	}
	switch s := s.(type) {
	case nil, *ir.FuncStmt:
	case *ir.Block:
		g.block(s)
	case *ir.Decl:
		g.expr(s.Init)
		g.store(s.Var)
	case *ir.StaticSet:
		g.staticGet(s.Init, s.Site)
		g.hostCall(abi.HostStaticWrite, []ir.Expr{g.staticKey(s.Init), s.Value}, nil)
	case *ir.Assign:
		g.expr(s.Value)
		g.store(s.Var)
	case *ir.Eval:
		g.expr(s.X)
	case *ir.IndexSet:
		g.indexSet(s)
	case *ir.ObjectSet:
		g.objectSet(s)
	case *ir.Throw:
		site := g.faultFormat(diagnostics.RunUncaught, s.Site, "uncaught %s")
		g.hostCall(abi.HostThrow, []ir.Expr{s.X}, &site)
	case *ir.ConstructorBody:
		g.constructorEnd = g.label()
		g.stmt(s.Body)
		g.mark(g.constructorEnd)
		g.constructorEnd = 0
	case *ir.ConstructorReturn:
		if g.finally != 0 {
			g.unsupported("constructor return crossing a finally clause")
			return
		}
		g.unwind(0)
		g.jump("jmp", g.constructorEnd)
	case *ir.Try:
		g.try(s)
	case *ir.Return:
		if g.finally != 0 {
			g.unsupported("return crossing a finally clause")
			return
		}
		if s.Value == nil {
			g.line("    xor eax, eax")
		} else {
			g.expr(s.Value)
		}
		g.unwind(0)
		g.ret()
	case *ir.If:
		no, end := g.label(), g.label()
		g.jumpFalse(s.Cond, no)
		g.stmt(s.Then)
		g.jump("jmp", end)
		g.mark(no)
		g.stmt(s.Else)
		g.mark(end)
	case *ir.While:
		g.compileLoop(s.Cond, s.Body, nil)
	case *ir.For:
		g.stmt(s.Init)
		g.compileLoop(s.Cond, s.Body, s.Post)
	case *ir.Break:
		g.loopBranch(g.loop.end)
	case *ir.Continue:
		g.loopBranch(g.loop.next)
	default:
		g.unsupported("statement %T", s)
	}
}

// Conditions can consume comparison flags without materializing a bool.
func nativeCompareFlags(t *types.Type) bool {
	return t.Kind != types.Float && t.Kind != types.Struct &&
		(t.Kind != types.Unsigned || types.IntBits(t) != 64)
}

func (g *generator) jumpFalse(cond ir.Expr, target int) {
	if cmp, ok := cond.(*ir.Compare); ok && nativeCompareFlags(cmp.X.Type()) {
		g.compare(cmp)
		g.jump(map[ir.Operator]string{
			ir.OpEqual: "jne", ir.OpNotEqual: "je", ir.OpLess: "jge",
			ir.OpLessEqual: "jg", ir.OpGreater: "jle", ir.OpGreaterEqual: "jl",
		}[cmp.Op], target)
		return
	}
	g.expr(cond)
	g.line("    test rax, rax")
	g.jump("jz", target)
}

func (g *generator) compileLoop(cond ir.Expr, body *ir.Block, post ir.Stmt) {
	outer := g.loop
	g.loop = loopLabels{end: g.label(), next: g.label(), handlers: g.handlers, finally: g.finally}
	if bound := g.regs.bounds[body]; bound != nil && g.regs.active == nil {
		g.expr(bound)
		g.line("    mov r15, rax")
		g.regs.active = bound
		defer func() { g.regs.active = nil }()
	}
	head := g.label()
	g.mark(head)
	if cond != nil {
		g.jumpFalse(cond, g.loop.end)
	}
	g.stmt(body)
	g.mark(g.loop.next)
	g.stmt(post)
	g.jump("jmp", head)
	g.mark(g.loop.end)
	g.loop = outer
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
	case *ir.CharConst:
		g.line("    mov eax, %d", e.Value)
	case *ir.FloatConst:
		g.floatLiteral(e.Value)
	case *ir.Neg:
		g.expr(e.X)
		g.line("    btc rax, 63")
	case *ir.FloatTest:
		g.floatTest(e)
	case *ir.InlineAsm:
		g.inlineAsm(e)
	case *ir.IntConst:
		g.line("    mov rax, %d", e.Value)
	case *ir.BoolConst:
		if e.Value {
			g.line("    mov eax, 1")
		} else {
			g.line("    xor eax, eax")
		}
	case *ir.StaticGet:
		g.staticGet(e.Init, e.Site)
	case *ir.Load:
		g.load(e.Var, "rax")
	case *ir.Null:
		g.emitNull(e.T)
	case *ir.RequireValue:
		g.expr(e.X)
		g.require(e.X.Type(), e.Site)
	case *ir.IsNull:
		g.expr(e.X)
		if g.testNull(e.X.Type()) {
			g.line("    sete al\n    movzx eax, al")
		} else {
			g.line("    xor eax, eax")
		}
	case *ir.FuncRef:
		g.line("    lea rax, [rs_fn_%d+1]", g.functionID(e.Func))
	case *ir.Lambda:
		g.line("    lea rax, [rs_fn_%d+1]", g.functionID(e.Func))
	case *ir.BoundMethod:
		g.expr(e.Receiver)
		g.push()
		g.allocStruct(2)
		g.pop("rcx")
		g.line("    lea rdx, [rs_fn_%d]\n    mov [rax], rdx\n    mov [rax+8], rcx", g.functionID(e.Func))
	case *ir.StructLit:
		g.structLiteral(e)
	case *ir.ObjectNew:
		g.objectNew(e)
	case *ir.ObjectGet:
		g.expr(e.X)
		g.line("    mov rax, [rax+%d]", 8*e.Index)
	case *ir.GetField:
		g.expr(e.X)
		g.line("    mov rax, [rax+%d]", 8*e.Index)
	case *ir.WithField:
		g.structWith(e, false)
	case *ir.StringConst:
		g.host = true
		g.line("    lea rax, [rs_data_%d]", g.stringLiteral(e.Value))
	case *ir.Concat:
		g.hostCall(abi.HostConcat, e.Parts, nil)
	case *ir.NewError:
		g.hostCall(abi.HostNewError, abi.NewErrorArgs(e), nil)
	case *ir.Field:
		g.hostCall(abi.HostErrorField, abi.ErrorFieldArgs(e), nil)
	case *ir.ArrayLen:
		g.expr(e.X)
		g.line("    mov rax, [rax]")
	case *ir.Index:
		g.index(e)
	case *ir.IndexOld:
		g.line("    mov rax, [rsp+%d]", 8*(g.words-g.oldIndexWord))
	case *ir.SetLit:
		site := g.faultFormat(diagnostics.RunSetDuplicate, e.Site, "%s")
		args := append([]ir.Expr{&ir.IntConst{T: types.Int, Value: int64(abi.SetLayout(e.T.Elem))}}, e.Elems...)
		g.hostCall(abi.HostSetNew, args, &site)
	case *ir.SetCall:
		args := []ir.Expr{e.X, e.Value}
		if e.Method == "contains" {
			g.hostCall(abi.HostSetContains, args, nil)
		} else {
			site := g.faultFormat(diagnostics.RunSetDuplicate, e.Site, "%s")
			g.hostCall(abi.HostSetAppend, args, &site)
		}
	case *ir.ArrayLit:
		g.arrayLiteral(e)
	case *ir.ArrayPop:
		if !abi.SlotArray(e.X.Type()) {
			g.unsupported("pop on %s", e.X.Type())
			return
		}
		site := g.faultFormat(diagnostics.RunIndex, e.Site, "%s")
		g.hostCall(abi.HostArrayPop, []ir.Expr{e.X}, &site)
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
		site := g.faultFormat(diagnostics.RunIndex, e.Site, "%s")
		g.hostCall(op, args, &site)
	case *ir.ArrayPush:
		if !abi.SlotArray(e.X.Type()) {
			g.unsupported("push on %s", e.X.Type())
			return
		}
		g.hostCall(abi.HostArrayPush, []ir.Expr{e.X, e.V}, nil)
	case *ir.CallNative:
		g.native(e)
	case *ir.Not:
		g.expr(e.X)
		g.line("    xor eax, 1")
	case *ir.Logic:
		done := g.label()
		g.expr(e.X)
		g.line("    test rax, rax")
		if e.Op == ir.OpOr {
			g.jump("jnz", done)
		} else {
			g.jump("jz", done)
		}
		g.expr(e.Y)
		g.mark(done)
	case *ir.Compare:
		if args := abi.EqualityArgs(e); args != nil {
			g.hostCall(abi.HostEqual, args, nil)
			if e.Op == ir.OpNotEqual {
				g.line("    xor eax, 1")
			}
			return
		}
		if e.X.Type().Kind == types.Float {
			g.floatCompare(e)
			return
		}
		g.compare(e)
		cc := map[ir.Operator]string{
			ir.OpEqual: "e", ir.OpNotEqual: "ne", ir.OpLess: "l",
			ir.OpLessEqual: "le", ir.OpGreater: "g", ir.OpGreaterEqual: "ge",
		}[e.Op]
		if t := e.X.Type(); t.Kind == types.Unsigned && types.IntBits(t) == 64 {
			cc = map[string]string{"e": "e", "ne": "ne", "l": "b", "le": "be", "g": "a", "ge": "ae"}[cc]
		}
		g.line("    set%s al\n    movzx eax, al", cc)
	case *ir.Arith:
		if e.T.Kind == types.Float {
			g.floatArith(e)
		} else {
			g.arith(e)
		}
	case *ir.Convert:
		g.convert(e)
	case *ir.CallFunc:
		g.call(e)
	case *ir.CallValue:
		g.callValue(e)
	case *ir.Trace:
		g.trace(e)
	default:
		g.unsupported("expression %T", e)
	}
}

// Unwrap checks only for values whose native representation has no null.
func simpleValue(e ir.Expr) ir.Expr {
	if r, ok := e.(*ir.RequireValue); ok {
		if _, nullable := abi.NullBits(r.X.Type()); !nullable {
			return r.X
		}
	}
	return e
}

func simpleOperand(e ir.Expr) bool {
	switch simpleValue(e).(type) {
	case *ir.IntConst, *ir.Load:
		return true
	}
	return false
}

func (g *generator) direct(e ir.Expr, reg string) bool {
	if e == g.regs.active {
		g.line("    mov %s, r15", reg)
		return true
	}
	switch v := simpleValue(e).(type) {
	case *ir.IntConst:
		g.line("    mov %s, %d", reg, v.Value)
	case *ir.Load:
		g.load(v.Var, reg)
	default:
		return false
	}
	return true
}

func (g *generator) load(v *ir.Var, reg string) {
	if src := g.regs.locals[v]; src != "" {
		g.line("    mov %s, %s", reg, src)
		return
	}
	g.line("    mov %s, [rbp-%d]", reg, 8*(v.Slot+1))
}

// operands evaluates left to right and leaves the values in RAX and RCX.
func (g *generator) operands(x, y ir.Expr) {
	g.expr(x)
	if g.direct(y, "rcx") {
		return
	}
	// A simple checked integer offset uses RAX, RCX, RDX and R9. No
	// calls or collections are possible on its successful path.
	if a, ok := y.(*ir.Arith); ok && a.T.Kind != types.Float &&
		(a.Op == ir.OpAdd || a.Op == ir.OpSub) && simpleOperand(a.X) && simpleOperand(a.Y) {
		g.line("    mov r8, rax")
		g.expr(y)
		g.line("    mov rcx, rax\n    mov rax, r8")
		return
	}
	g.push()
	g.expr(y)
	g.line("    mov rcx, rax")
	g.pop("rax")
}

func (g *generator) call(e *ir.CallFunc) {
	g.callArguments(e.Args, e.Site)
	g.line("    call rs_fn_%d", g.functionID(e.Func))
	g.dropArguments(len(e.Args))
}

func (g *generator) callValue(e *ir.CallValue) {
	g.expr(e.Callee)
	g.push()
	g.callArguments(e.Args, e.Site)
	g.line("    mov rax, [rsp+%d]", 8*len(e.Args))
	plain, done := g.label(), g.label()
	g.line("    test al, 1")
	g.jump("jnz", plain)
	g.line("    mov rcx, [rax+8]\n    mov [rsp+%d], rcx\n    call [rax]", 8*len(e.Args))
	g.jump("jmp", done)
	g.mark(plain)
	g.line("    dec rax\n    call rax")
	g.mark(done)
	g.dropArguments(len(e.Args) + 1)
}

func (g *generator) callArguments(args []ir.Expr, site ir.Span) {
	for _, arg := range args {
		g.expr(arg)
		g.push()
	}
	fault := g.fault(diagnostics.RunCallDepth, site,
		fmt.Sprintf("maximum call depth (%d) exceeded", runtime.MaxCallDepth))
	g.line("    cmp dword [rs_depth], %d", runtime.MaxCallDepth)
	g.jump("jae", fault)
}

func (g *generator) dropArguments(count int) {
	if count > 0 {
		g.line("    add rsp, %d", 8*count)
		g.words -= count
	}
}

// trace evaluates all arguments before performing any output.
func (g *generator) trace(e *ir.Trace) {
	kinds := make([]int, len(e.Args))
	for i, arg := range e.Args {
		if arg.Type().Kind == types.Struct {
			g.hostCall(abi.HostFormatStruct, abi.StructTraceArgs(arg), nil)
			g.push()
			continue
		}
		if !abi.TraceSupported(arg.Type()) {
			g.unsupported("trace argument type %s", arg.Type())
			return
		}
		kinds[i] = abi.TraceKind(arg.Type())
		g.expr(arg)
		g.push()
	}
	g.host = true
	if len(e.Args) == 0 {
		g.traceValue(-3, 0, '\n')
	}
	for i, kind := range kinds {
		sep := ' '
		if i == len(e.Args)-1 {
			sep = '\n'
		}
		g.traceValue(kind, 8*(len(e.Args)-1-i), sep)
	}
	g.dropArguments(len(e.Args))
}

func (g *generator) traceValue(kind, offset int, separator rune) {
	g.line("    mov edi, %d", kind)
	if kind != -3 {
		g.line("    mov rsi, [rsp+%d]", offset)
	} else {
		g.line("    xor esi, esi")
	}
	g.line("    mov edx, %d", separator)
	g.line("    mov rbx, rsp\n    and rsp, -16\n    call rs_trace_value wrt ..plt\n    mov rsp, rbx")
}

func (g *generator) fault(code diagnostics.Code, site ir.Span, message string) int {
	id := g.label()
	data := g.faultFormat(code, site, strings.ReplaceAll(message, "%", "%%"))
	fmt.Fprintf(&g.cold, "rs_L%d:\n    lea rsi, [rs_data_%d]\n    jmp %s\n", id, data, faultHandler(code))
	return id
}
