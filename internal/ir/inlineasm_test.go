package ir

import (
	"strings"
	"testing"

	"github.com/AurielSolaris/runescript/internal/diagnostics"
	"github.com/AurielSolaris/runescript/internal/inlineasm"
	"github.com/AurielSolaris/runescript/internal/types"
)

func TestInlineAsmIR(t *testing.T) {
	const source = `package p;
private int64 mask(int32 input) {
    return (int64) asm x86_64(int32) {
        bits = {input};
        mask = {15};
        mov out, bits;
        and out, mask;
    };
}
protected int main() { return 0; }`
	p := lower(t, source)
	if err := Verify(p); err != nil {
		t.Fatal(err)
	}
	block := p.Funcs[0].Body.Stmts[0].(*Return).Value.(*Convert).X.(*InlineAsm)
	if d := InlineAsmDiagnostic(p, "test backend"); d == nil || d.Code != diagnostics.TargetInlineAsm || d.Span.Start.Line != 3 {
		t.Fatalf("expected assembly architecture site, got %v", d)
	}
	var order []string
	Walk(block, func(node any) WalkAction {
		switch node.(type) {
		case *Load:
			order = append(order, "load")
		case *IntConst:
			order = append(order, "literal")
		}
		return WalkChildren
	})
	if strings.Join(order, ",") != "load,literal" {
		t.Fatal(order)
	}
	for _, tc := range []struct {
		name   string
		change func(*Program, *InlineAsm)
	}{
		{"architecture", func(_ *Program, e *InlineAsm) { e.Arch = 0 }},
		{"signedness", func(_ *Program, e *InlineAsm) { e.Inputs[1] = &IntConst{T: types.Uint32} }},
		{"unverified null input", func(_ *Program, e *InlineAsm) { e.Inputs[1] = &Null{T: types.Int32} }},
		{"operand index", func(_ *Program, e *InlineAsm) { e.Code[1].Input = 2 }},
		{"missing mov", func(_ *Program, e *InlineAsm) { e.Code[0].Op = inlineasm.And }},
		{"entry", func(p *Program, _ *InlineAsm) { p.Entry = p.Funcs[0] }},
		{"nested expression", func(p *Program, e *InlineAsm) { p.Funcs[0].Body.Stmts[0] = &Eval{X: e} }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := lower(t, source)
			e := p.Funcs[0].Body.Stmts[0].(*Return).Value.(*Convert).X.(*InlineAsm)
			tc.change(p, e)
			if err := Verify(p); err == nil || !strings.Contains(err.Error(), "inline assembly") {
				t.Fatalf("invalid assembly IR verified: %v", err)
			}
		})
	}
}
