package x86

import (
	"fmt"

	"github.com/AurielSolaris/runescript/internal/asmgen/abi"
	"github.com/AurielSolaris/runescript/internal/diagnostics"
	"github.com/AurielSolaris/runescript/internal/ir"
	"github.com/AurielSolaris/runescript/internal/runtime"
)

func (g *generator) asyncCall(op int, e *ir.CallNative, message string) {
	g.async = true
	if op == abi.HostAsyncAwait {
		g.line("    mov eax, edi")
	} else {
		depthSite := g.site(diagnostics.RunCallDepth, e.Site,
			fmt.Sprintf("maximum call depth (%d) exceeded", runtime.MaxCallDepth))
		g.address("eax", depthSite)
	}
	g.line("    xor edx, edx")
	g.push()
	g.host(op, len(e.Args)+1, g.site(diagnostics.RunNativeFailed, e.Site, message))
}

// C may use ESI and EDI for its own locals. Restore the RuneScript GOT and
// logical depth before entering a callback, and save the C register values.
const asyncBridge = `
global rs_async_invoke
rs_async_invoke:
    push ebp
    mov ebp, esp
    push ebx
    push esi
    push edi
    call .pc
.pc:
    pop esi
    add esi, _GLOBAL_OFFSET_TABLE_+$$-.pc wrt ..gotpc
    mov edi, [ebp+12]
    push dword [esi+handler wrt ..gotoff]
    lea ecx, [esi+.done wrt ..gotoff]
    push ecx
    push ebp
    push edi
    mov [esi+handler wrt ..gotoff], esp
    mov eax, [ebp+8]
    test al, 1
    jnz .plain
    push dword [eax+12]
    push dword [eax+8]
    call [eax]
    add esp, 8
    jmp .success
.plain:
    dec eax
    call eax
.success:
    mov ecx, [esp+12]
    mov [esi+handler wrt ..gotoff], ecx
    add esp, 16
    xor eax, eax
.done:
    pop edi
    pop esi
    pop ebx
    leave
    ret
`
