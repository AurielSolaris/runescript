package x86

import (
	"github.com/AurielSolaris/runescript/internal/asmgen/abi"
	"github.com/AurielSolaris/runescript/internal/diagnostics"
	"github.com/AurielSolaris/runescript/internal/ir"
)

func (g *generator) inlineC(f *ir.Func, symbol string) {
	g.line("extern %s", symbol)
	for i, param := range f.Params {
		if _, ok := abi.NullBits(param.Type); ok {
			g.load("ebp", 8*(len(f.Params)-i))
			g.nullTest(param.Type)
			g.guard("jne", diagnostics.RunNullValue, f.Span, "operation requires a non-null value")
		}
	}
	g.line("    lea eax, [ebp+8]\n    mov ebx, esp")
	g.line("    mov esp, [esi+c_stack wrt ..gotoff]\n    and esp, -16\n    sub esp, 12\n    push eax")
	g.line("    call %s\n    mov esp, ebx", symbol)
	g.ret()
}
