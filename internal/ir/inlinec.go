package ir

import (
	"slices"

	"github.com/AurielSolaris/runescript/internal/diagnostics"
	"github.com/AurielSolaris/runescript/internal/inlineasm"
	"github.com/AurielSolaris/runescript/internal/inlinec"
	"github.com/AurielSolaris/runescript/internal/types"
)

func (v *verifier) cBody(f *Func) {
	if f == v.program.Entry || f.Name == "main" || f.Pkg == "" || !slices.Contains(v.program.Funcs, f) ||
		len(f.Body.Stmts) != 0 || f.FrameSlots != len(f.Params) || len(f.Params) > 64 ||
		inlinec.CType(f.Type.Result) == "" {
		v.fail("invalid inline C function %q", f.Name)
	}
	seen := make(map[inlineasm.Architecture]bool, len(f.CBodies))
	for _, body := range f.CBodies {
		if body.Arch != inlineasm.X86 && body.Arch != inlineasm.X86_64 || seen[body.Arch] {
			v.fail("invalid inline C architecture for %q", f.Name)
		}
		seen[body.Arch] = true
	}
	names := make(map[string]bool, len(f.Params))
	for i, p := range f.Params {
		if !p.Param || p.Slot != i || inlinec.CType(p.Type) == "" || p.Type.Kind == types.Void ||
			!inlinec.ParameterName(p.Name) || names[p.Name] {
			v.fail("invalid inline C parameter %q", p.Name)
		}
		names[p.Name] = true
	}
}

func InlineCDiagnostic(p *Program, target string, arch inlineasm.Architecture) *diagnostics.Diagnostic {
	for _, f := range p.Funcs {
		if d := inlinec.TargetDiagnostic(f.CBodies, target, arch); d != nil {
			return d
		}
	}
	return nil
}

func InlineNativeDiagnostic(p *Program, target string) *diagnostics.Diagnostic {
	if d := InlineCDiagnostic(p, target, 0); d != nil {
		return d
	}
	return InlineAsmDiagnostic(p, target)
}
