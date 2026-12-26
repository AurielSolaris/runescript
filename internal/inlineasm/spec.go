// Package inlineasm defines the instructions shared by the checker and IR verifier.
package inlineasm

import (
	"github.com/AurielSolaris/runescript/internal/diagnostics"
	"github.com/AurielSolaris/runescript/internal/types"
)

type Architecture uint8

const (
	X86_64 Architecture = iota + 1
	X86
)

func ParseArchitecture(name string) Architecture {
	switch name {
	case "x86_64":
		return X86_64
	case "x86":
		return X86
	default:
		return 0
	}
}

type Opcode string

const (
	Mov   Opcode = "mov"
	And   Opcode = "and"
	Or    Opcode = "or"
	Xor   Opcode = "xor"
	Not   Opcode = "not"
	Bswap Opcode = "bswap"
)

func (op Opcode) Arity() int {
	switch op {
	case Mov, And, Or, Xor:
		return 2
	case Not, Bswap:
		return 1
	default:
		return 0
	}
}

// Instruction always writes out. Input is -1 for single-operand instructions.
type Instruction struct {
	Op    Opcode
	Input int
	Site  diagnostics.Span
}

func (i Instruction) Valid(inputs int, initialized bool) bool {
	if !initialized && i.Op != Mov {
		return false
	}
	switch i.Op.Arity() {
	case 1:
		return i.Input == -1
	case 2:
		return i.Input >= 0 && i.Input < inputs
	default:
		return false
	}
}

func ValueType(t *types.Type) bool {
	return t != nil && (types.Identical(t, types.Int32) || types.Identical(t, types.Uint32))
}

// ResultConversion describes the supported native casts from an assembly result.
func ResultConversion(from, to *types.Type) bool {
	switch to.Kind {
	case types.String:
		return true
	case types.Float:
		return from.Kind == types.Signed
	case types.Signed:
		return from.Kind == types.Signed || types.IntBits(from) < types.IntBits(to)
	default:
		return false
	}
}

func Unsupported(site diagnostics.Span, target string, arch Architecture) *diagnostics.Diagnostic {
	name, flag := "x86_64", "x86-64"
	if arch == X86 {
		name, flag = "x86", "x86"
	}
	return diagnostics.New(diagnostics.TargetInlineAsm, site, "inline assembly for %s is unavailable on %s", name, target).
		WithHelp("use `runescript build --target native --arch " + flag + "` or `runescript build --target asm --arch " + flag + "`")
}
