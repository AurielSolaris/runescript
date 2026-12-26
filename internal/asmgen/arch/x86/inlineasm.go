package x86

import (
	"github.com/AurielSolaris/runescript/internal/inlineasm"
	"github.com/AurielSolaris/runescript/internal/ir"
	"github.com/AurielSolaris/runescript/internal/types"
)

func (g *generator) inlineAsm(e *ir.InlineAsm) {
	g.expr(e.Inputs[0])
	if len(e.Inputs) == 2 {
		g.push()
		g.expr(e.Inputs[1])
		g.line("    mov edx, eax\n    mov ecx, [esp]")
		g.drop(1)
	} else {
		g.line("    mov ecx, eax")
	}
	inputs := [...]string{"ecx", "edx"}
	for _, instruction := range e.Code {
		switch {
		case instruction.Op == inlineasm.Bswap:
			// BSWAP was introduced on i486.
			g.line("    xchg al, ah\n    rol eax, 16\n    xchg al, ah")
		case instruction.Input < 0:
			g.line("    %s eax", instruction.Op)
		default:
			g.line("    %s eax, %s", instruction.Op, inputs[instruction.Input])
		}
	}
	if e.T.Kind == types.Signed {
		g.line("    cdq")
	} else {
		g.line("    xor edx, edx")
	}
}
