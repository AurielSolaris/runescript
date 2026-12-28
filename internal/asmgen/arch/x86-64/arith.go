package x64

import (
	"fmt"
	"strings"

	"github.com/AurielSolaris/runescript/internal/asmgen/abi"
	"github.com/AurielSolaris/runescript/internal/diagnostics"
	"github.com/AurielSolaris/runescript/internal/ir"
	"github.com/AurielSolaris/runescript/internal/runtime"
	"github.com/AurielSolaris/runescript/internal/types"
)

func (g *generator) arith(e *ir.Arith) {
	if e.T.Kind == types.Unsigned && types.IntBits(e.T) == 64 {
		g.unsupported("arithmetic on %s", e.T)
		return
	}
	g.operands(e.X, e.Y)
	g.line("    mov r9, rax")
	overflow := g.label()
	// A checked i32 operation on already narrowed operands can use the
	// CPU overflow flag directly. Wide intermediates still use 64 bits.
	if !e.Wide && e.T.Kind == types.Signed && types.IntBits(e.T) == 32 &&
		simpleOperand(e.X) && simpleOperand(e.Y) &&
		types.Identical(e.X.Type(), e.T) && types.Identical(e.Y.Type(), e.T) &&
		(e.Op == ir.OpAdd || e.Op == ir.OpSub || e.Op == ir.OpMul) {
		inst := map[ir.Operator]string{ir.OpAdd: "add", ir.OpSub: "sub", ir.OpMul: "imul"}[e.Op]
		g.line("    %s eax, ecx", inst)
		g.jump("jo", overflow)
		g.line("    movsxd rax, eax")
		g.overflow(e, overflow)
		return
	}
	switch e.Op {
	case ir.OpAdd:
		g.line("    add rax, rcx")
	case ir.OpSub:
		g.line("    sub rax, rcx")
	case ir.OpMul:
		g.line("    imul rax, rcx")
	case ir.OpDiv, ir.OpMod:
		zero := g.fault(diagnostics.RunDivideByZero, e.Site, "integer division by zero")
		g.line("    test rcx, rcx")
		g.jump("jz", zero)
		normal, done := g.label(), g.label()
		g.line("    cmp rcx, -1")
		g.jump("jne", normal)
		if e.Op == ir.OpMod {
			g.line("    xor eax, eax")
			g.jump("jmp", done)
		} else {
			g.line("    neg rax")
			g.jump("jo", overflow)
			g.jump("jmp", done)
		}
		g.mark(normal)
		g.line("    cqo\n    idiv rcx")
		if e.Op == ir.OpMod {
			g.line("    mov rax, rdx")
		}
		g.mark(done)
	}
	if e.Op == ir.OpAdd || e.Op == ir.OpSub || e.Op == ir.OpMul {
		g.jump("jo", overflow)
	}
	if !e.Wide {
		g.rangeCheck(e.T, overflow)
	}
	if e.Op != ir.OpMod || (!e.Wide && types.IntBits(e.T) < 64) {
		g.overflow(e, overflow)
	}
}

// rangeCheck branches if the signed value in RAX cannot be stored as t.
func (g *generator) rangeCheck(t *types.Type, fault int) {
	if t.Kind == types.Unsigned {
		switch types.IntBits(t) {
		case 8:
			g.line("    movzx edx, al")
		case 16:
			g.line("    movzx edx, ax")
		case 32:
			g.line("    mov edx, eax")
		}
		g.line("    cmp rdx, rax")
		g.jump("jne", fault)
		return
	}
	switch types.IntBits(t) {
	case 8:
		g.line("    movsx rdx, al")
	case 16:
		g.line("    movsx rdx, ax")
	case 32:
		g.line("    movsxd rdx, eax")
	case 64:
		return
	}
	g.line("    cmp rdx, rax")
	g.jump("jne", fault)
}

func (g *generator) convert(e *ir.Convert) {
	if e.To.Kind == types.Class && e.X.Type().Kind == types.Class {
		g.expr(e.X) // the dispatch tag has already checked the concrete class
		return
	}
	if e.To.Kind == types.String && (abi.Scalar(e.X.Type()) || e.X.Type().Kind == types.String) {
		t := e.X.Type()
		if t.Kind == types.String {
			g.expr(e.X)
			return
		}
		kind := 0
		switch t.Kind {
		case types.Bool:
			kind = 1
		case types.Float:
			kind = 64
			if t.Bits == 32 {
				kind = 32
			}
		}
		if t.Kind == types.Char || (t.Kind == types.Unsigned && types.IntBits(t) == 64) {
			kind = abi.TraceKind(t)
		}
		g.hostCall(abi.HostFormatValue, []ir.Expr{e.X, &ir.IntConst{T: types.Int, Value: int64(kind)}}, nil)
		return
	}
	if e.To.Kind == types.Float && (e.X.Type().Kind == types.Float || e.X.Type().Kind == types.Signed) {
		g.expr(e.X)
		if e.X.Type().Kind == types.Signed {
			g.line("    cvtsi2sd xmm0, rax")
		} else {
			g.line("    movq xmm0, rax")
		}
		g.floatResult(e.To.Bits)
		return
	}
	if e.To.Kind == types.Float && e.X.Type().Kind == types.String {
		site := g.faultFormatKind(diagnostics.RunConversion, e.Site, "%s", 2)
		g.hostCall(abi.HostParseFloat, []ir.Expr{e.X, &ir.IntConst{T: types.Int, Value: int64(e.To.Bits)}, &ir.StringConst{Value: e.To.Name}}, &site)
		return
	}
	if e.To.Kind == types.Signed && e.X.Type().Kind == types.String {
		site := g.faultFormat(diagnostics.RunConversion, e.Site, "%s")
		g.hostCall(abi.HostParseSigned, []ir.Expr{e.X,
			&ir.IntConst{T: types.Int, Value: int64(types.IntBits(e.To))},
			&ir.StringConst{Value: e.To.Name},
		}, &site)
		return
	}
	if e.To.Kind == types.Signed && e.X.Type().Kind == types.Unsigned &&
		types.IntBits(e.X.Type()) < types.IntBits(e.To) {
		g.expr(e.X)
		return
	}
	narrowUnsigned := e.To.Kind == types.Unsigned && types.IntBits(e.To) <= 32
	if (e.To.Kind != types.Signed && !narrowUnsigned) || e.X.Type().Kind != types.Signed {
		g.unsupported("conversion from %s to %s", e.X.Type(), e.To)
		return
	}
	g.expr(e.X)
	if types.IntBits(e.To) == 64 {
		return
	}
	id := g.label()
	format := fmt.Sprintf("cannot convert %%ld to '%s': out of range", e.To)
	data := g.faultFormat(diagnostics.RunConversion, e.Site, format)
	fmt.Fprintf(&g.cold, "rs_L%d:\n    mov rdx, rax\n    lea rsi, [rs_data_%d]\n    jmp rs_fault\n", id, data)
	g.rangeCheck(e.To, id)
}

func (g *generator) overflow(e *ir.Arith, label int) {
	name := e.T.Name
	if e.T.Bits == 0 {
		name = "int"
		if e.T.Kind == types.Unsigned {
			name = "uint"
		}
	}
	op := strings.ReplaceAll(e.Op.String(), "%", "%%")
	format := fmt.Sprintf("integer overflow: %%ld %s %%ld = %%s does not fit in '%s'", op, name)
	if e.Wide {
		format = fmt.Sprintf("integer overflow: %%ld %s %%ld = %%s is beyond the int64 range of intermediate results", op)
	}
	data := g.faultFormat(diagnostics.RunOverflow, e.Site, format)
	fmt.Fprintf(&g.cold, "rs_L%d:\n    mov r10, rcx\n", label)
	switch e.Op {
	case ir.OpAdd, ir.OpSub:
		// Sign-extend both operands before computing the exact result.
		g.cold.WriteString("    mov rax, r9\n    cqo\n    mov r8, r10\n    sar r8, 63\n")
		if e.Op == ir.OpAdd {
			g.cold.WriteString("    add rax, r10\n    adc rdx, r8\n")
		} else {
			g.cold.WriteString("    sub rax, r10\n    sbb rdx, r8\n")
		}
	case ir.OpMul:
		g.cold.WriteString("    mov rax, r9\n    imul r10\n")
	case ir.OpDiv, ir.OpMod:
		// Normal quotient or remainder is still in RAX. The sole result
		// outside int64 is MinInt64 / -1, whose high word is zero.
		g.cold.WriteString("    cqo\n")
		if e.Op == ir.OpDiv {
			fmt.Fprintf(&g.cold, "    cmp r10, -1\n    jne rs_div_exact_%d\n    mov r8, 0x8000000000000000\n    cmp rax, r8\n    jne rs_div_exact_%d\n    xor edx, edx\nrs_div_exact_%d:\n", label, label, label)
		}
	}
	fmt.Fprintf(&g.cold, "    lea rsi, [rs_data_%d]\n    jmp rs_overflow\n", data)
}

// faultFormat escapes the source excerpt separately from the message's
// printf directives.
func (g *generator) faultFormat(code diagnostics.Code, site ir.Span, format string) int {
	return g.faultFormatKind(code, site, format, abi.ErrorKind(code))
}

func (g *generator) faultFormatKind(code diagnostics.Code, site ir.Span, format string, kind int) int {
	report := diagnostics.Render(diagnostics.New(code, site, "\x00"))
	before, after, _ := strings.Cut(report, "\x00")
	return g.dataLiteral(strings.ReplaceAll(before, "%", "%%")+format+strings.ReplaceAll(after, "%", "%%"), len(before), len(after), kind, int(runtime.ErrorID(code)))
}

const decimal128 = `
; RSI = diagnostic format, R9 and R10 = operands, RDX:RAX = exact result.
rs_overflow:
    sub rsp, 48
    lea rdi, [rsp+47]
    mov byte [rdi], 0
    mov r8, rdx
    test rdx, rdx
    jns .digits
    neg rax
    adc rdx, 0
    neg rdx
.digits:
    mov ecx, 10
.next:
    mov r11, rax
    mov rax, rdx
    xor edx, edx
    div rcx
    mov rbx, rax
    mov rax, r11
    div rcx
    add dl, '0'
    dec rdi
    mov [rdi], dl
    mov rdx, rbx
    or rbx, rax
    jnz .next
    test r8, r8
    jns .ready
    dec rdi
    mov byte [rdi], '-'
.ready:
    mov r8, rdi
    mov rdx, r9
    mov rcx, r10
rs_fault:
%ifdef RS_RUNTIME
    mov rdi, rsi
    mov rsi, rsp
    and rsp, -16
    xor eax, eax
    call rs_make_fault wrt ..plt
    jmp rs_raise
%endif
rs_fatal:
    add rsi, 32  ; Site.format follows four pointer-sized fields.
    and rsp, -16
    mov edi, 2
    xor eax, eax
    call dprintf wrt ..plt
    mov edi, 1
    call exit wrt ..plt

`
