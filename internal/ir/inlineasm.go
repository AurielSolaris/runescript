package ir

import (
	"slices"

	"github.com/AurielSolaris/runescript/internal/diagnostics"
	"github.com/AurielSolaris/runescript/internal/inlineasm"
	"github.com/AurielSolaris/runescript/internal/types"
)

// InlineAsm is a typed return operand with a checked, register-only instruction sequence.
type InlineAsm struct {
	Arch   inlineasm.Architecture
	T      *types.Type
	Inputs []Expr
	Code   []inlineasm.Instruction
	Site   Span
}

func (e *InlineAsm) Type() *types.Type { return e.T }

func (v *verifier) asmReturn(e *InlineAsm, cast *Convert) {
	if v.fnBeingVerified == v.program.Entry || v.fnBeingVerified.Name == "main" ||
		v.fnBeingVerified.Pkg == "" || !slices.Contains(v.program.Funcs, v.fnBeingVerified) {
		v.fail("inline assembly outside a top-level helper")
	}
	if e.Arch != inlineasm.X86_64 && e.Arch != inlineasm.X86 ||
		!inlineasm.ValueType(e.T) || len(e.Inputs) < 1 || len(e.Inputs) > 2 || len(e.Code) == 0 {
		v.fail("invalid inline assembly contract")
	}
	result := e.T
	if cast != nil {
		if cast.To == nil || !Convertible(e.T, cast.To) || !inlineasm.ResultConversion(e.T, cast.To) {
			v.fail("invalid inline assembly result conversion")
		}
		result = cast.To
	}
	if !types.Identical(v.result, result) {
		v.fail("inline assembly return expected %s, found %s", v.result, result)
	}
	for _, input := range e.Inputs {
		if input == nil {
			v.fail("missing inline assembly input")
		}
		if _, guarded := input.(*RequireValue); !guarded && !knownValue(input) {
			v.fail("missing inline assembly input value requirement")
		}
		if !types.Identical(e.T, v.expr(input)) {
			v.fail("inline assembly input does not match %s", e.T)
		}
	}
	for i, instruction := range e.Code {
		if !instruction.Valid(len(e.Inputs), i > 0) {
			v.fail("invalid inline assembly instruction %q", instruction.Op)
		}
	}
}

// InlineAsmDiagnostic checks verified IR before a backend that cannot emit it.
// Verified blocks can only occur in top-level function bodies.
func InlineAsmDiagnostic(p *Program, target string, supported ...inlineasm.Architecture) *diagnostics.Diagnostic {
	var failure *diagnostics.Diagnostic
	for _, f := range p.Funcs {
		if !Walk(f.Body, func(node any) WalkAction {
			if e, ok := node.(*InlineAsm); ok && !slices.Contains(supported, e.Arch) {
				failure = inlineasm.Unsupported(e.Site, target, e.Arch)
				return WalkStop
			}
			return WalkChildren
		}) {
			return failure
		}
	}
	return nil
}
