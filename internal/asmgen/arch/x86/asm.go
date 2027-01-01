// Package x86 emits position-independent i386 NASM. All language values
// occupy two words, including pointers (zero extended) and float64 bits.
package x86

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

const Header = "bits 32\n"
const prelude = `global main
extern _GLOBAL_OFFSET_TABLE_
extern rs_init, rs_exit, rs_host, rs_pending, rs_uncaught, rs_alloc_struct
extern rs_integer, rs_float, rs_print, rs_fail32
extern rs_async_finish
section .bss
alignb 16
stack_base: resb 8388608
stack_top:
handler: resd 1
%ifdef RS_INLINE_C
c_stack: resd 1
%endif
section .text
main:
    call .pc
.pc:
    pop esi
    add esi, _GLOBAL_OFFSET_TABLE_+$$-.pc wrt ..gotpc
    mov eax, [esp+4]
    mov edx, [esp+8]
%ifdef RS_INLINE_C
    mov [esi+c_stack wrt ..gotoff], esp
%endif
    lea esp, [esi+stack_top wrt ..gotoff]
    mov ecx, esp
    sub esp, 4
    push ecx
    push edx
    push eax
    call rs_init
    add esp, 16
    xor edi, edi
    call fn0
    sub esp, 12
    push eax
%ifdef RS_ASYNC
    call rs_async_finish
    mov [esp], eax
%endif
    call rs_exit
pending:
    mov ecx, [esi+rs_pending wrt ..got]
    xor eax, eax
    xchg eax, [ecx]
raise:
    mov ecx, [esi+handler wrt ..gotoff]
    test ecx, ecx
    jz .uncaught
    mov esp, ecx
    pop edi
    pop ebp
    pop ecx
    pop dword [esi+handler wrt ..gotoff]
    xor edx, edx
    jmp ecx
.uncaught:
    and esp, -16
    sub esp, 12
    push eax
    call rs_uncaught
`

type generator struct {
	code, data                            bytes.Buffer
	functions                             map[*ir.Func]int
	cSymbols                              map[*ir.Func]string
	pending                               []*ir.Func
	fn                                    *ir.Func
	labels, words, handlers, finally, old int
	loop                                  loopLabels
	err                                   error
	graphics                              bool
	uiDesktop                             bool
	matrix                                bool
	crypto                                bool
	async                                 bool
	simd                                  bool
	constructorEnd                        int
}
type loopLabels struct{ end, next, handlers, finally int }

func Emit(p *ir.Program, simd bool, cSymbols map[*ir.Func]string) ([]byte, error) {
	g := generator{functions: make(map[*ir.Func]int), simd: simd, cSymbols: cSymbols}
	g.code.WriteString(Header)
	if !simd {
		g.line("cpu 386")
	}
	if len(cSymbols) != 0 {
		g.line("%%define RS_INLINE_C")
	}
	g.code.WriteString(prelude)
	g.functionID(p.Entry)
	for n := 0; n < len(g.pending); n++ {
		g.fn = g.pending[n]
		g.function(n)
		if g.err != nil {
			return nil, g.err
		}
	}
	if g.async {
		g.code.WriteString(asyncBridge)
	}
	g.line("section .rodata")
	g.code.Write(g.data.Bytes())
	g.line("section .note.GNU-stack noalloc noexec nowrite progbits")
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
	return append([]byte(header), g.code.Bytes()...), nil
}

func (g *generator) functionID(f *ir.Func) int {
	if id, ok := g.functions[f]; ok {
		return id
	}
	id := len(g.pending)
	g.pending = append(g.pending, f)
	g.functions[f] = id
	return id
}

func (g *generator) unsupported(format string, args ...any) {
	if g.err == nil {
		g.err = fmt.Errorf("NASM x86, function %q: %s", g.fn.Name, fmt.Sprintf(format, args...))
	}
}

func (g *generator) line(format string, args ...any) { fmt.Fprintf(&g.code, format+"\n", args...) }
func (g *generator) label() int                      { g.labels++; return g.labels }
func (g *generator) mark(id int)                     { g.line("L%d:", id) }
func (g *generator) jump(op string, id int)          { g.line("    %s L%d", op, id) }
func (g *generator) literal(s string, header ...int) string {
	id := g.label()
	fmt.Fprintf(&g.data, "align 4, db 0\nD%d:\n", id)
	for _, x := range header {
		fmt.Fprintf(&g.data, "dd %d\n", x)
	}
	for i := 0; i < len(s); i += 32 {
		g.data.WriteString("db ")
		for j := i; j < min(len(s), i+32); j++ {
			fmt.Fprintf(&g.data, "%d,", s[j])
		}
		g.data.Truncate(g.data.Len() - 1)
		g.data.WriteByte('\n')
	}
	g.data.WriteString("db 0\n")
	return fmt.Sprintf("D%d", id)
}

func (g *generator) site(code diagnostics.Code, span ir.Span, format string) string {
	return g.siteKind(code, span, format, abi.ErrorKind(code))
}

func (g *generator) siteKind(code diagnostics.Code, span ir.Span, format string, kind int) string {
	report := diagnostics.Render(diagnostics.New(code, span, "\x00"))
	before, after, _ := strings.Cut(report, "\x00")
	return g.literal(strings.ReplaceAll(before, "%", "%%")+format+strings.ReplaceAll(after, "%", "%%"), len(before), len(after), kind, int(runtime.ErrorID(code)))
}

func (g *generator) address(reg, label string) {
	if label == "" {
		g.line("    xor %s, %s", reg, reg)
		return
	}
	g.line("    lea %s, [esi+%s wrt ..gotoff]", reg, label)
}

// EBX saves the exact stack across aligned cdecl calls. ESI holds the GOT
// and EDI the logical depth. All three are callee-saved by the system ABI.
func (g *generator) helper(name string, args ...string) {
	g.line("    mov ebx, esp\n    and esp, -16")
	if len(args)%4 != 0 {
		g.line("    sub esp, %d", 4*(4-len(args)%4))
	}
	for i := len(args) - 1; i >= 0; i-- {
		g.line("    push %s", args[i])
	}
	g.line("    call %s\n    mov esp, ebx", name)
}

func (g *generator) checkPending() {
	g.line("    mov ecx, [esi+rs_pending wrt ..got]\n    cmp dword [ecx], 0\n    jne pending")
}

func (g *generator) guard(ok string, code diagnostics.Code, span ir.Span, message string) {
	done := g.label()
	g.jump(ok, done)
	g.address("eax", g.site(code, span, "%s"))
	g.address("edx", g.literal(message))
	fatal := "0"
	if code == diagnostics.RunCallDepth {
		fatal = "1"
	}
	g.helper("rs_fail32", "eax", "edx", fatal, "0")
	g.line("    jmp pending")
	g.mark(done)
}

func (g *generator) checkStack() {
	if g.fn.FrameSlots+g.words > 64 {
		g.unsupported("native frame exceeds 64 stack slots")
	}
}

func (g *generator) push() { g.line("    push edx\n    push eax"); g.words++; g.checkStack() }
func (g *generator) drop(n int) {
	if n > 0 {
		g.line("    add esp, %d", 8*n)
		g.words -= n
	}
}

func (g *generator) load(base string, offset int) {
	g.line("    mov edx, [%s%+d]\n    mov eax, [%s%+d]", base, offset+4, base, offset)
}

func (g *generator) store(v *ir.Var) {
	g.line("    mov [ebp-%d], eax\n    mov [ebp-%d], edx", 8*(v.Slot+1), 8*v.Slot+4)
}

func (g *generator) function(id int) {
	f := g.fn
	g.checkStack()
	if f.Type.Result.Kind != types.Void && !abi.Supported(f.Type.Result) {
		g.unsupported("result type %s", f.Type.Result)
		return
	}
	g.line("align 2\nfn%d:\n    push ebp\n    mov ebp, esp\n    inc edi", id)
	if sym := g.cSymbols[f]; sym != "" {
		g.inlineC(f, sym)
		return
	}
	for range f.FrameSlots {
		g.line("    push 0\n    push 0")
	}
	for i, p := range f.Params {
		if !abi.Supported(p.Type) {
			g.unsupported("parameter type %s", p.Type)
			return
		}
		g.load("ebp", 8*(len(f.Params)-i))
		g.store(p)
	}
	g.stmt(f.Body)
	g.line("    xor eax, eax\n    xor edx, edx")
	g.ret()
}

func (g *generator) ret() { g.line("    dec edi\n    leave\n    ret") }
func (g *generator) call(fn *ir.Func, args []ir.Expr, site ir.Span) {
	g.args(args)
	g.line("    cmp edi, %d", runtime.MaxCallDepth)
	g.guard("jb", diagnostics.RunCallDepth, site, fmt.Sprintf("maximum call depth (%d) exceeded", runtime.MaxCallDepth))
	if fn != nil {
		g.line("    call fn%d", g.functionID(fn))
		g.drop(len(args))
	} else {
		plain, done := g.label(), g.label()
		g.line("    mov eax, [esp+%d]\n    test al, 1", 8*len(args))
		g.jump("jnz", plain)
		g.line("    mov ecx, [eax+8]\n    mov [esp+%d], ecx\n    call [eax]", 8*len(args))
		g.jump("jmp", done)
		g.mark(plain)
		g.line("    dec eax\n    call eax")
		g.mark(done)
		g.drop(len(args) + 1)
	}
}

func (g *generator) args(args []ir.Expr) {
	for _, e := range args {
		g.expr(e)
		g.push()
	}
}
