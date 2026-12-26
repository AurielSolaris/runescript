package x64

import (
	"fmt"

	"github.com/AurielSolaris/runescript/internal/ir"
	"github.com/AurielSolaris/runescript/internal/types"
)

func (g *generator) inlineAsm(e *ir.InlineAsm) {
	g.expr(e.Inputs[0])
	second := "edx"
	if len(e.Inputs) == 2 {
		// A checked constant has no evaluation effects. All admitted
		// two-operand instructions can encode its low 32 bits directly.
		if value, ok := e.Inputs[1].(*ir.IntConst); ok {
			second = fmt.Sprintf("0x%x", uint32(value.Value))
		} else {
			g.push()
			g.expr(e.Inputs[1])
			g.line("    mov edx, eax")
			g.pop("rax")
		}
	}

	code := e.Code
	// Verification makes the first instruction a mov. If it selects the
	// first input, that value is already in EAX.
	if code[0].Input == 0 {
		code = code[1:]
	}
	for _, instruction := range code {
		if instruction.Input == 0 {
			g.line("    mov ecx, eax")
			break
		}
	}
	registers := [...]string{"ecx", second}
	for _, instruction := range code {
		if instruction.Input < 0 {
			g.line("    %s eax", instruction.Op)
		} else {
			g.line("    %s eax, %s", instruction.Op, registers[instruction.Input])
		}
	}
	if e.T.Kind == types.Signed {
		g.line("    movsxd rax, eax")
	}
}
