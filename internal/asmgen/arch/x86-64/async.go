package x64

import (
	"fmt"

	"github.com/AurielSolaris/runescript/internal/asmgen/abi"
	"github.com/AurielSolaris/runescript/internal/diagnostics"
	"github.com/AurielSolaris/runescript/internal/ir"
	"github.com/AurielSolaris/runescript/internal/runtime"
)

func (g *generator) asyncCall(op int, e *ir.CallNative, site int) {
	g.host, g.async = true, true
	for _, arg := range e.Args {
		g.expr(arg)
		g.push()
	}
	if op == abi.HostAsyncAwait {
		g.line("    mov eax, [rs_depth]")
	} else {
		depthSite := g.faultFormat(diagnostics.RunCallDepth, e.Site,
			fmt.Sprintf("maximum call depth (%d) exceeded", runtime.MaxCallDepth))
		g.line("    lea rax, [rs_data_%d]", depthSite)
	}
	g.push()
	g.invokeHost(op, len(e.Args)+1, &site)
}

// Keep a RuneScript handler below the callback so an exception can return
// an Error pointer to C without unwinding through its frames.
const asyncBridge = `
section .text
global rs_async_invoke
rs_async_invoke:
    push rbp
    mov rbp, rsp
    push rbx
    push r12
    push r13
    push r14
    push r15
    push qword [rs_handler]
    lea r11, [.done]
    push r11
    push rbp
    mov r11d, [rs_depth]
    push r11
    mov [rs_handler], rsp
    test dil, 1
    jnz .plain
    push qword [rdi+8]
    call [rdi]
    add rsp, 8
    jmp .success
.plain:
    dec rdi
    call rdi
.success:
    mov r11, [rsp+24]
    mov [rs_handler], r11
    add rsp, 32
    xor eax, eax
.done:
    pop r15
    pop r14
    pop r13
    pop r12
    pop rbx
    leave
    ret
`
