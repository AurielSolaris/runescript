package runtime

import (
	"math"

	"github.com/AurielSolaris/runescript/internal/diagnostics"
	"github.com/AurielSolaris/runescript/internal/ir"
	"github.com/AurielSolaris/runescript/internal/types"
)

// Each set has one element type, so keys only need to encode the payload.
type setKey struct {
	bits uint64
	text string
}

func keyForSet(v Value) setKey {
	switch v.Kind {
	case types.String:
		return setKey{text: v.Str}
	case types.Bool:
		if v.Bool {
			return setKey{bits: 1}
		}
		return setKey{}
	case types.Float:
		if v.F == 0 {
			return setKey{}
		}
		if math.IsNaN(v.F) {
			return setKey{bits: math.Float64bits(math.NaN())}
		}
		return setKey{bits: math.Float64bits(v.F)}
	default:
		return setKey{bits: uint64(v.Int)}
	}
}

func (in *interp) setAppend(set map[setKey]struct{}, v Value, site ir.Span) {
	key := keyForSet(v)
	if _, found := set[key]; found {
		in.fail(diagnostics.RunSetDuplicate, site, "duplicate value in set")
	}
	set[key] = struct{}{}
}
