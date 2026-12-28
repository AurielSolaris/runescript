// Package inlinec defines the source and scalar ABI of native C bodies.
package inlinec

import (
	"fmt"
	"strings"

	"github.com/AurielSolaris/runescript/internal/diagnostics"
	"github.com/AurielSolaris/runescript/internal/inlineasm"
	"github.com/AurielSolaris/runescript/internal/types"
)

type Body struct {
	Arch inlineasm.Architecture
	Tag  diagnostics.Span
	Site diagnostics.Span // start of the text after the opening brace
	Text string
}

func CType(t *types.Type) string {
	if t == nil {
		return ""
	}
	switch t.Kind {
	case types.Signed, types.Unsigned:
		bits := types.IntBits(t)
		switch bits {
		case 8, 16, 32, 64:
			if t.Kind == types.Signed {
				return fmt.Sprintf("int%d_t", bits)
			}
			return fmt.Sprintf("uint%d_t", bits)
		}
	case types.Float:
		switch t.Bits {
		case 32:
			return "float"
		case 64:
			return "double"
		}
	case types.Bool:
		return "_Bool"
	case types.Void:
		return "void"
	}
	return ""
}

func ParameterName(name string) bool {
	if name == "" || strings.HasPrefix(name, "_") {
		return false
	}
	for i, ch := range name {
		if !(ch >= 'a' && ch <= 'z' || ch >= 'A' && ch <= 'Z' || ch == '_' ||
			i > 0 && ch >= '0' && ch <= '9') {
			return false
		}
	}
	const keywords = " auto break case char const continue default do double else enum extern float for goto if inline int long register restrict return short signed sizeof static struct switch typedef union unsigned void volatile while "
	return !strings.Contains(keywords, " "+name+" ")
}

func TargetDiagnostic(bodies []Body, target string, arch inlineasm.Architecture) *diagnostics.Diagnostic {
	if len(bodies) == 0 {
		return nil
	}
	for _, body := range bodies {
		if body.Arch == arch {
			return nil
		}
	}
	site := bodies[0].Tag
	if arch == 0 {
		return diagnostics.New(diagnostics.TargetInlineC, site, "inline C is not available for %s", target).
			WithHelp("use runescript build --target native for Linux x86 or x86-64")
	}
	return diagnostics.New(diagnostics.TargetInlineC, site, "inline C has no body for %s", target).
		WithHelp("supply a matching __C__x86 or __C__x86_64 body")
}
