package dom

import (
	"strings"

	"github.com/AurielSolaris/runescript/internal/types"
)

func Collection(t *types.Type) string {
	if t == nil || t.Kind != types.Opaque || len(t.OpaqueArgs) == 0 {
		return ""
	}
	kind, _, _ := strings.Cut(t.Name, "<")
	switch kind {
	case "SignalArray":
		return "signalArray"
	case "SignalMap":
		return "signalMap"
	case "SignalSet":
		return "signalSet"
	}
	return ""
}

func collectionMethod(t *types.Type, name string) *types.Type {
	kind := Collection(t)
	key, value := t.OpaqueArgs[0], t.OpaqueArgs[len(t.OpaqueArgs)-1]
	fn := func(result *types.Type, args ...*types.Type) *types.Type {
		return types.NewFunc(append([]*types.Type{t}, args...), result)
	}
	i, b, v := types.Int, types.BoolT, types.VoidT
	switch name {
	case "size":
		return fn(i)
	case "clear":
		return fn(v)
	case "values":
		return fn(types.NewArray(value))
	}
	if kind == "signalArray" {
		switch name {
		case "get":
			return fn(value, i)
		case "set":
			return fn(v, i, value)
		case "push":
			return fn(v, value)
		case "removeAt":
			return fn(v, i)
		case "move":
			return fn(v, i, i)
		}
		return nil
	}
	switch name {
	case "has":
		return fn(b, key)
	case "remove":
		return fn(v, key)
	}
	if kind == "signalSet" && name == "add" {
		return fn(v, key)
	}
	if kind == "signalMap" {
		switch name {
		case "get":
			return fn(value, key, value)
		case "keys":
			return fn(types.NewArray(key))
		case "set":
			return fn(v, key, value)
		}
	}
	return nil
}
