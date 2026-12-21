package stdlib

import (
	"strings"
	"unicode/utf8"

	"github.com/AurielSolaris/runescript/internal/types"
)

type replacement struct{ old, new string }

func replaceStrings(pairs []replacement, text string) string {
	var result strings.Builder
	previousEmpty := false
	for offset := 0; offset <= len(text); {
		matched := false
		for _, pair := range pairs {
			if (pair.old == "" && previousEmpty) || !strings.HasPrefix(text[offset:], pair.old) {
				continue
			}
			result.WriteString(pair.new)
			offset += len(pair.old)
			previousEmpty = pair.old == ""
			matched = true
			break
		}
		if matched {
			continue
		}
		if offset == len(text) {
			break
		}
		_, width := utf8.DecodeRuneInString(text[offset:])
		result.WriteString(text[offset : offset+width])
		offset += width
		previousEmpty = false
	}
	return result.String()
}

func addStringObjects(p *Package) {
	S, I := types.StringT, types.Int
	cut := types.NewStruct("string.Cut")
	cut.Fields = []*types.Field{{Name: "before", Type: S}, {Name: "after", Type: S}, {Name: "found", Type: types.BoolT}}
	builder := types.NewOpaque("string.Builder")
	replacer := types.NewOpaque("string.Replacer")
	p.Types = map[string]*types.Type{"Cut": cut, "Builder": builder, "Replacer": replacer}
	p.add(
		fn("cut", cut, func(a []any) any {
			before, after, found := strings.Cut(a[0].(string), a[1].(string))
			return []any{before, after, found}
		}, S, S),
		fn("builder", builder, func([]any) any { return new(strings.Builder) }),
		fn("writeString", types.VoidT, func(a []any) any {
			a[0].(*strings.Builder).WriteString(a[1].(string))
			return nil
		}, builder, S),
		fn("builderString", S, func(a []any) any { return a[0].(*strings.Builder).String() }, builder),
		fn("builderLen", I, func(a []any) any { return int64(a[0].(*strings.Builder).Len()) }, builder),
		fn("resetBuilder", types.VoidT, func(a []any) any {
			a[0].(*strings.Builder).Reset()
			return nil
		}, builder),
		fn("replacer", replacer, func(a []any) any {
			list := a[0].([]string)
			if len(list)%2 != 0 {
				argFault("replacer needs an even number of strings")
			}
			pairs := make([]replacement, 0, len(list)/2)
			for i := 0; i < len(list); i += 2 {
				pairs = append(pairs, replacement{list[i], list[i+1]})
			}
			return pairs
		}, types.NewArray(S)),
		fn("replaceWith", S, func(a []any) any { return replaceStrings(a[0].([]replacement), a[1].(string)) }, replacer, S),
	)
}
