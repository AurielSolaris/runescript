package checker

import (
	"github.com/AurielSolaris/runescript/internal/ast"
	"github.com/AurielSolaris/runescript/internal/diagnostics"
	"github.com/AurielSolaris/runescript/internal/types"
)

func (c *checker) setType(ref *ast.TypeRef) *types.Type {
	if len(ref.Args) != 1 {
		c.errorf(diagnostics.TypeArgs, ref.Span, "Set takes one type argument, e.g. Set<int>")
		return types.InvalidT
	}
	elem := c.resolveType(ref.Args[0])
	if elem.Kind == types.Invalid {
		return types.InvalidT
	}
	if !types.IsSetElem(elem) {
		c.errorf(diagnostics.TypeArgs, ref.Args[0].Span, "a set cannot hold values of type '%s'", elem)
		return types.InvalidT
	}
	return types.NewSet(elem)
}

func (c *checker) setMethod(e *ast.CallExpr, name *ast.Ident, t *types.Type) *types.Type {
	result := types.VoidT
	switch name.Name {
	case "contains":
		result = types.BoolT
	case "append":
	default:
		c.errorf(diagnostics.TypeNoField, name.Span, "'%s' has no method '%s'", t, name.Name)
		c.exprs(e.Args)
		return types.InvalidT
	}
	c.info.CollectionCalls[e] = name.Name
	c.checkArgs(types.NewFunc([]*types.Type{t.Elem}, result), e, name.Name)
	return result
}
