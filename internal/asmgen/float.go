package asmgen

import (
	"math"

	"github.com/AurielSolaris/runescript/internal/ir"
)

func (g *generator) floatLiteral(v float64) {
	g.line("    mov rax, 0x%016x", math.Float64bits(v))
}

// Floating values use their binary64 bits in the integer calling convention.
// Each float32 result rounds at the same IR boundary as the VM.
func (g *generator) floatResult(bits int) {
	if bits == 32 {
		g.line("    cvtsd2ss xmm0, xmm0\n    cvtss2sd xmm0, xmm0")
	}
	g.line("    movq rax, xmm0")
}

func (g *generator) floatArith(e *ir.Arith) {
	g.operands(e.X, e.Y)
	g.line("    movq xmm0, rax\n    movq xmm1, rcx")
	op := map[ir.Operator]string{ir.OpAdd: "addsd", ir.OpSub: "subsd", ir.OpMul: "mulsd", ir.OpDiv: "divsd"}[e.Op]
	g.line("    %s xmm0, xmm1", op)
	g.floatResult(e.T.Bits)
}

func (g *generator) floatCompare(e *ir.Compare) {
	g.operands(e.X, e.Y)
	g.line("    movq xmm0, rax\n    movq xmm1, rcx\n    ucomisd xmm0, xmm1")
	switch e.Op {
	case ir.OpEqual, ir.OpLess, ir.OpLessEqual:
		cc := map[ir.Operator]string{ir.OpEqual: "e", ir.OpLess: "b", ir.OpLessEqual: "be"}[e.Op]
		g.line("    set%s al\n    setnp cl\n    and al, cl", cc)
	case ir.OpNotEqual:
		g.line("    setne al\n    setp cl\n    or al, cl")
	case ir.OpGreater:
		g.line("    seta al")
	case ir.OpGreaterEqual:
		g.line("    setae al")
	}
	g.line("    movzx eax, al")
}

func (g *generator) floatTest(e *ir.FloatTest) {
	g.expr(e.X)
	if e.Name == "isNaN" {
		g.line("    movq xmm0, rax\n    ucomisd xmm0, xmm0\n    setp al")
	} else {
		g.line("    shr rax, 52\n    and eax, 0x7ff\n    cmp eax, 0x7ff\n    setne al")
	}
	g.line("    movzx eax, al")
}
