// Package asmgen selects a native NASM backend for verified RuneScript IR.
package asmgen

import (
	"runtime"

	"github.com/AurielSolaris/runescript/internal/asmgen/arch/x86"
	x64 "github.com/AurielSolaris/runescript/internal/asmgen/arch/x86-64"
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

func EmitFor(p *ir.Program, arch string) ([]byte, error) {
	if err := ir.Verify(p); err != nil {
		return nil, err
	}
	if _, err := libc.Flags(arch); err != nil {
		return nil, err
	}
	if UsesX86(arch) {
		if d := ir.InlineAsmDiagnostic(p, "32-bit x86"); d != nil {
			return nil, d
		}
		return x86.Emit(p)
	}
	asm, err := x64.Emit(p)
	if err != nil || arch == X86_64 {
		return asm, err
	}
	return append([]byte(profilePrefix+arch+"\n"), asm...), nil
}

const profilePrefix = "; RuneScript CPU "
