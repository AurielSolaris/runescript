package asmgen

import (
	"fmt"

	"github.com/AurielSolaris/runescript/internal/diagnostics"
	"github.com/AurielSolaris/runescript/internal/ir"
	"github.com/AurielSolaris/runescript/internal/types"
)

const hostMarker = "; RuneScript requires native_runtime.c\n"

const hostHeader = hostMarker + `%define RS_RUNTIME 1
extern rs_init, rs_host, rs_pending, rs_make_fault, rs_uncaught
`

// Keep these IDs in sync with the native runtime's operation enum.
const (
	hostConcat = iota
	hostCompare
	hostArgs
	hostPrefix
	hostError
	hostOpen
	hostReadInput
	hostReadFile
	hostWrite
	hostClose
	hostIndex
)

var hostFunctions = map[string]int{
	"process.args": hostArgs, "string.hasPrefix": hostPrefix, "io.error": hostError,
	"io.streamOpen": hostOpen, "io.streamReadInput": hostReadInput, "io.streamReadFile": hostReadFile,
	"io.streamWrite": hostWrite, "io.streamClose": hostClose,
}

func reference(t *types.Type) bool {
	switch t.Kind {
	case types.String, types.Error:
		return true
	case types.Opaque:
		return t.Name == "io.Reader"
	case types.Array:
		return t.Elem.Kind == types.String || (t.Elem.Kind == types.Unsigned && t.Elem.Bits == 8)
	}
	return false
}

func supported(t *types.Type) bool { return scalar(t) || reference(t) }

func (g *generator) emitNull(t *types.Type) {
	g.host = true
	switch {
	case reference(t):
		g.line("    xor eax, eax")
	case t.Kind == types.Bool:
		g.line("    mov rax, 0x8000000000000000")
	default:
		g.unsupported("nullable %s", t)
	}
}

// testNull emits a comparison if this representation can contain null.
// Signed intermediates can use every int64 bit pattern. This target
// rejects nullable signed values and reserves an unused payload for bool.
func (g *generator) testNull(t *types.Type) bool {
	switch {
	case reference(t):
		g.line("    test rax, rax")
	case t.Kind == types.Bool:
		g.line("    mov rdx, 0x8000000000000000\n    cmp rax, rdx")
	default:
		return false
	}
	return true
}

func (g *generator) require(t *types.Type, site ir.Span) {
	g.line("%%ifdef RS_RUNTIME")
	if g.testNull(t) {
		g.jump("je", g.fault(diagnostics.RunNullValue, site, "operation requires a non-null value"))
	}
	g.line("%%endif")
}

func (g *generator) compare(e *ir.Compare) {
	if e.X.Type().Kind == types.String {
		g.hostCall(hostCompare, []ir.Expr{e.X, e.Y}, nil)
		g.line("    test rax, rax")
		return
	}
	g.operands(e.X, e.Y)
	g.line("    cmp rax, rcx")
}

func (g *generator) index(e *ir.Index) {
	if e.X.Type().Elem.Kind != types.String {
		g.unsupported("indexing %s", e.X.Type())
		return
	}
	site := g.faultFormat(diagnostics.RunIndex, e.Site, "%s")
	g.hostCall(hostIndex, []ir.Expr{e.X, e.I}, &site)
}

func (g *generator) native(e *ir.CallNative) {
	f := e.Func
	op, ok := hostFunctions[f.Package+"."+f.JSName]
	if !ok {
		g.unsupported("native function %s.%s", f.Package, f.Name)
		return
	}
	site := g.faultFormat(diagnostics.RunNativeFailed, e.Site, e.Pkg+"."+f.Name+": %s")
	g.hostCall(op, e.Args, &site)
}

func (g *generator) hostCall(op int, args []ir.Expr, site *int) {
	g.host = true
	for _, arg := range args {
		g.expr(arg)
		g.push()
	}
	g.line("    mov edi, %d\n    mov rsi, rsp\n    mov edx, %d", op, len(args))
	if site == nil {
		g.line("    xor ecx, ecx")
	} else {
		g.line("    lea rcx, [rs_data_%d]", *site)
	}
	g.line("    mov rbx, rsp\n    and rsp, -16\n    call rs_host wrt ..plt\n    mov rsp, rbx")
	g.line("    mov r11, [rel rs_pending wrt ..got]\n    cmp qword [r11], 0")
	ok := g.label()
	g.jump("je", ok)
	g.line("    mov rax, [r11]\n    mov qword [r11], 0\n    jmp rs_raise")
	g.mark(ok)
	if len(args) > 0 {
		g.line("    add rsp, %d", 8*len(args))
		g.words -= len(args)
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
