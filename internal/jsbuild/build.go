// Package jsbuild checks source programs and emits JavaScript modules.
package jsbuild

import (
	"github.com/AurielSolaris/runescript/internal/checker"
	"github.com/AurielSolaris/runescript/internal/diagnostics"
	"github.com/AurielSolaris/runescript/internal/driver"
	"github.com/AurielSolaris/runescript/internal/ir"
	"github.com/AurielSolaris/runescript/internal/jsgen"
)

// Build compiles a single in-memory file named name.
func Build(name string, src []byte, opts jsgen.Options) ([]byte, []*diagnostics.Diagnostic, error) {
	return BuildInput(driver.Memory(name, src), opts)
}

// BuildInput checks a program and compiles it to one JavaScript module.
func BuildInput(in driver.Input, opts jsgen.Options) ([]byte, []*diagnostics.Diagnostic, error) {
	out, diags, err := BuildMapInput(in, opts)
	return out.JS, diags, err
}

// BuildMapInput checks a program and compiles it to JavaScript, optionally
// returning its source map.
func BuildMapInput(in driver.Input, opts jsgen.Options) (jsgen.Output, []*diagnostics.Diagnostic, error) {
	info, diags, err := driver.CheckInput(in)
	if diags != nil || err != nil {
		return jsgen.Output{}, diags, err
	}
	if ds := info.NonBoardDiagnostics(); len(ds) != 0 {
		return jsgen.Output{}, ds, nil
	}
	if ds := info.InlineNativeDiagnostics("JavaScript"); len(ds) != 0 {
		return jsgen.Output{}, ds, nil
	}
	if ds := needsNative(info); ds != nil {
		return jsgen.Output{}, ds, nil
	}
	lower := ir.LowerWithoutStatementSpans
	if opts.SourceMap {
		lower = ir.Lower
	}
	out, diags, err := jsgen.GenerateMap(lower(info), opts)
	return out, diagnostics.SortByPosition(diags), err
}

func needsNative(info *checker.Info) []*diagnostics.Diagnostic {
	var ds []*diagnostics.Diagnostic
	for _, use := range info.NativeUses {
		ds = append(ds, diagnostics.New(diagnostics.TargetNeedsNative, use.PathSpan,
			"package %q needs the native graphics target", use.Path).
			WithHelp("use a graphics-enabled build of runescript run, or build --target wasm for the browser"))
	}
	return diagnostics.SortByPosition(ds)
}
