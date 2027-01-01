package checker

import (
	"github.com/AurielSolaris/runescript/internal/ast"
	"github.com/AurielSolaris/runescript/internal/diagnostics"
	"github.com/AurielSolaris/runescript/internal/inlineasm"
	"github.com/AurielSolaris/runescript/internal/inlinec"
	"github.com/AurielSolaris/runescript/internal/types"
)

func (c *checker) checkCBody(fn *ast.FuncDecl, t *types.Type, topLevel bool) {
	if !topLevel || fn.Name.Name == "main" {
		c.errorf(diagnostics.InlineCPlacement, fn.CBodies[0].Tag, "inline C requires a top-level helper other than main")
	}
	seen := make(map[inlineasm.Architecture]bool, len(fn.CBodies))
	for _, body := range fn.CBodies {
		if seen[body.Arch] {
			c.errorf(diagnostics.InlineCDuplicate, body.Tag, "duplicate inline C body for this architecture")
		}
		seen[body.Arch] = true
	}
	if t.Result.Kind != types.Invalid && inlinec.CType(t.Result) == "" {
		c.errorf(diagnostics.InlineCSignature, fn.Result.Span, "type '%s' cannot be returned from inline C", t.Result)
	}
	names := make(map[string]bool, len(fn.Params))
	for i, param := range fn.Params {
		name, typ := param.Name.Name, t.Params[i]
		if !inlinec.ParameterName(name) || names[name] {
			c.errorf(diagnostics.InlineCSignature, param.Name.Span, "invalid or duplicate C parameter name '%s'", name)
		}
		names[name] = true
		if typ.Kind != types.Invalid && (inlinec.CType(typ) == "" || typ.Kind == types.Void) {
			c.errorf(diagnostics.InlineCSignature, param.Type.Span, "type '%s' cannot be passed to inline C", typ)
		}
	}
	if len(fn.Params) > 64 {
		c.errorf(diagnostics.InlineCSignature, fn.Params[64].Name.Span, "inline C supports up to 64 parameters")
	}
}

func (info *Info) InlineCDiagnostics(target string, arch inlineasm.Architecture) []*diagnostics.Diagnostic {
	var ds []*diagnostics.Diagnostic
	for _, file := range info.Program.Files {
		for _, fn := range file.AST.Funcs {
			if d := inlinec.TargetDiagnostic(fn.CBodies, target, arch); d != nil {
				ds = append(ds, d)
			}
		}
	}
	return diagnostics.SortByPosition(ds)
}

func (info *Info) InlineNativeDiagnostics(target string) []*diagnostics.Diagnostic {
	ds := append(info.InlineAsmDiagnostics(target), info.InlineCDiagnostics(target, 0)...)
	if target != "APK" {
		for _, use := range info.AndroidUses {
			ds = append(ds, diagnostics.New(diagnostics.TargetDEX, use.PathSpan, "rune:android requires build --target apk"))
		}
	}
	return diagnostics.SortByPosition(ds)
}
