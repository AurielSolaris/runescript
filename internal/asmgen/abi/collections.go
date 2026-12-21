package abi

import (
	"github.com/AurielSolaris/runescript/internal/ir"
	"github.com/AurielSolaris/runescript/internal/types"
)

// ArrayMethod describes native calls for collection operations that do not
// call back into RuneScript. Search also receives an element equality schema.
func ArrayMethod(e *ir.ArrayCall) (int, []ir.Expr, bool) {
	args := append([]ir.Expr{e.X}, e.Args...)
	switch e.Method {
	case "$replace":
		return HostArrayReplace, args, true
	case "insert":
		return HostArrayInsert, args, true
	case "removeAt":
		return HostArrayRemove, args, true
	case "slice":
		return HostArraySlice, args, true
	case "reverse":
		return HostArrayReverse, args, true
	case "indexOf", "contains":
		args = append(args, &ir.StringConst{Value: EqualitySchema(e.X.Type().Elem)},
			&ir.BoolConst{Value: e.Method == "contains"})
		return HostArraySearch, args, true
	default:
		return 0, nil, false
	}
}

// EqualityArgs selects comparisons that need typed, recursive equality.
func EqualityArgs(e *ir.Compare) []ir.Expr {
	t := e.X.Type()
	if t.Kind != types.Struct && (t.Kind != types.Float || (e.Op != ir.OpEqual && e.Op != ir.OpNotEqual)) {
		return nil
	}
	return []ir.Expr{e.X, e.Y, &ir.StringConst{Value: EqualitySchema(t)}}
}

// EqualitySchema must match slot_equal in the native runtime. Parentheses
// delimit a struct's fields, which may themselves be structs.
func EqualitySchema(t *types.Type) string {
	switch t.Kind {
	case types.String:
		return "s"
	case types.Float:
		return "f"
	case types.Struct:
		schema := "("
		for _, field := range t.Fields {
			schema += EqualitySchema(field.Type)
		}
		return schema + ")"
	default:
		return "w"
	}
}
