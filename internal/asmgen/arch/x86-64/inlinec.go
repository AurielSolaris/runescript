package x64

import "github.com/AurielSolaris/runescript/internal/ir"

func (g *generator) inlineC(f *ir.Func, symbol string) {
	g.line("extern %s", symbol)
	g.line("    inc dword [rs_depth]")
	for i, param := range f.Params {
		g.line("    mov rax, [rbp+%d]", 8*(1+len(f.Params)-i))
		g.require(param.Type, f.Span)
	}
	// The C adapter reads the original, reverse-ordered RuneScript slots.
	g.line("    lea rdi, [rbp+16]\n    mov rbx, rsp")
	g.line("    mov rsp, [rs_c_stack]\n    and rsp, -16")
	g.line("    call %s\n    mov rsp, rbx", symbol)
	g.line("    dec dword [rs_depth]\n    leave\n    ret")
}
