package asmgen

import (
	"github.com/AurielSolaris/runescript/internal/diagnostics"
	"github.com/AurielSolaris/runescript/internal/ir"
	"github.com/AurielSolaris/runescript/internal/types"
)

func faultHandler(code diagnostics.Code) string {
	if code == diagnostics.RunCallDepth {
		return "rs_fatal"
	}
	return "rs_fault"
}

func (g *generator) try(s *ir.Try) {
	g.host = true
	if s.Finally == nil {
		g.tryCatch(s)
		return
	}
	raised, done := g.label(), g.label()
	g.pushHandler(raised)
	g.finally++
	g.tryCatch(s)
	g.popHandler()
	g.stmt(s.Finally)
	g.jump("jmp", done)
	g.mark(raised)
	// Preserve the original exception while finally runs. A replacement
	// exception raised by finally transfers directly to the outer handler.
	g.push()
	g.stmt(s.Finally)
	g.pop("rax")
	g.line("    jmp rs_raise")
	g.finally--
	g.mark(done)
}

func (g *generator) tryCatch(s *ir.Try) {
	if len(s.Catches) == 0 {
		g.stmt(s.Body)
		return
	}
	raised, done := g.label(), g.label()
	g.pushHandler(raised)
	g.stmt(s.Body)
	g.popHandler()
	g.jump("jmp", done)
	g.mark(raised)
	for _, clause := range s.Catches {
		next := g.label()
		switch clause.T {
		case types.ErrorT:
		case types.RangeErrorT:
			g.line("    cmp qword [rax+16], 1")
			g.jump("jne", next)
		case types.TypeErrorT:
			g.line("    cmp qword [rax+16], 2")
			g.jump("jne", next)
		default:
			g.unsupported("catch of %s", clause.T)
			return
		}
		g.store(clause.Var)
		g.stmt(clause.Body)
		g.jump("jmp", done)
		g.mark(next)
	}
	g.line("    jmp rs_raise")
	g.mark(done)
}

func (g *generator) pushHandler(target int) {
	g.checkStack(4)
	g.words += 4
	g.handlers++
	g.line("    push qword [rs_handler]\n    lea r11, [rs_L%d]\n    push r11\n    push rbp", target)
	g.line("    mov r11d, [rs_depth]\n    push r11\n    mov [rs_handler], rsp")
}

func (g *generator) popHandler() {
	g.unwind(g.handlers - 1)
	g.handlers--
	g.words -= 4
}

func (g *generator) unwind(handlers int) {
	for i := g.handlers; i > handlers; i-- {
		g.line("    mov r11, [rsp+24]\n    mov [rs_handler], r11\n    add rsp, 32")
	}
}

func (g *generator) loopBranch(target int) {
	if g.finally != g.loop.finally {
		g.unsupported("loop control crossing a finally clause")
		return
	}
	g.unwind(g.loop.handlers)
	g.jump("jmp", target)
}

// errorKind is stored with source diagnostics for typed native catches.
func errorKind(code diagnostics.Code) int {
	switch code {
	case diagnostics.RunOverflow, diagnostics.RunDivideByZero, diagnostics.RunIndex, diagnostics.RunConversion:
		return 1
	case diagnostics.RunNullValue:
		return 2
	default:
		return 0
	}
}

// RAX is the pending error. Restore the stack and depth of the closest
// handler, discarding temporary arguments and intervening call frames.
const exceptionRuntime = `
rs_raise:
    mov r11, [rs_handler]
    test r11, r11
    jz .uncaught
    mov rsp, r11
    pop r11
    mov [rs_depth], r11d
    pop rbp
    pop r11
    pop r10
    mov [rs_handler], r10
    jmp r11
.uncaught:
    mov rdi, rax
    and rsp, -16
    call rs_uncaught wrt ..plt

section .bss
alignb 8
rs_handler: resq 1
`
