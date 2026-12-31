// Package asmgen selects a native NASM backend for verified RuneScript IR.
package asmgen

import (
	"runtime"

	"github.com/AurielSolaris/runescript/internal/asmgen/arch/x86"
	x64 "github.com/AurielSolaris/runescript/internal/asmgen/arch/x86-64"
	"github.com/AurielSolaris/runescript/internal/inlineasm"
	"github.com/AurielSolaris/runescript/internal/ir"
	"github.com/AurielSolaris/runescript/libc"
)

const (
	X86    = "x86"
	X86_64 = "x86-64"
)

func Emit(p *ir.Program) ([]byte, error) { return EmitFor(p, X86_64) }

// UsesX86 reports whether a validated profile selects the 32-bit emitter.
func UsesX86(arch string) bool {
	return arch == X86 || (arch == "native" && runtime.GOARCH == "386")
}

// InlineArchitecture returns the diagnostic name and accepted inline ASM dialect.
func InlineArchitecture(arch string) (string, inlineasm.Architecture) {
	if UsesX86(arch) {
		return "32-bit x86", inlineasm.X86
	}
	return X86_64, inlineasm.X86_64
}

func EmitFor(p *ir.Program, arch string) ([]byte, error) {
	return EmitWithSIMD(p, arch, false)
}

// EmitWithSIMD carries the CPU feature selection into both NASM and Link.
func EmitWithSIMD(p *ir.Program, arch string, simd bool) ([]byte, error) {
	if d := ir.InlineCDiagnostic(p, "assembly-only output", 0); d != nil {
		return nil, d
	}
	return emitAssembly(p, arch, simd, nil)
}

func emitAssembly(p *ir.Program, arch string, simd bool, cSymbols map[*ir.Func]string) ([]byte, error) {
	if err := ir.Verify(p); err != nil {
		return nil, err
	}
	if _, err := libc.Flags(arch); err != nil {
		return nil, err
	}
	name, dialect := InlineArchitecture(arch)
	if d := p.NonBoardDiagnostic(name); d != nil {
		return nil, d
	}
	if d := ir.InlineAsmDiagnostic(p, name, dialect); d != nil {
		return nil, d
	}
	var asm []byte
	var err error
	if dialect == inlineasm.X86 {
		asm, err = x86.Emit(p, simd, cSymbols)
	} else {
		asm, err = x64.Emit(p, cSymbols)
		if err == nil && arch != X86_64 {
			asm = append([]byte(profilePrefix+arch+"\n"), asm...)
		}
	}
	if err == nil && simd {
		asm = append([]byte(simdMarker), asm...)
	}
	return asm, err
}

const profilePrefix = "; RuneScript CPU "
const simdMarker = "; RuneScript SIMD\n"
