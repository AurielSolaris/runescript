package abi

import (
	"strings"

	"github.com/AurielSolaris/runescript/internal/ir"
	"github.com/AurielSolaris/runescript/internal/types"
)

func ObjectArgs(e *ir.ObjectNew) []ir.Expr {
	return append([]ir.Expr{&ir.StringConst{Value: "[object " + e.T.Name + "]"}}, e.Fields...)
}

func NewErrorArgs(e *ir.NewError) []ir.Expr {
	message, id := e.Message, e.ID
	if message == nil {
		message = &ir.StringConst{}
	}
	if id == nil {
		id = &ir.IntConst{T: types.Int}
	}
	return []ir.Expr{message, id, &ir.IntConst{T: types.Int, Value: ErrorTypeKind(e.T)}}
}

func ErrorFieldArgs(e *ir.Field) []ir.Expr {
	field := int64(0)
	switch e.Name {
	case "name":
		field = 1
	case "errorID":
		field = 2
	}
	return []ir.Expr{e.X, &ir.IntConst{T: types.Int, Value: field}}
}

// StructTraceArgs describes a structure's displayed fields to the native
// formatter. Names end at a NUL byte and the empty name closes a struct.
func StructTraceArgs(v ir.Expr) []ir.Expr {
	var schema strings.Builder
	traceSchema(&schema, v.Type())
	return []ir.Expr{v, &ir.StringConst{Value: schema.String()}}
}

func traceSchema(schema *strings.Builder, t *types.Type) {
	if t.Kind != types.Struct {
		schema.WriteByte(byte(TraceKind(t) + 10))
		return
	}
	schema.WriteByte('{')
	schema.WriteString(t.Name)
	schema.WriteByte(0)
	for _, field := range t.Fields {
		schema.WriteString(field.Name)
		schema.WriteByte(0)
		traceSchema(schema, field.Type)
	}
	schema.WriteByte(0)
}
