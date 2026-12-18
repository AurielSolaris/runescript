package checker

import (
	"strings"

	"github.com/AurielSolaris/runescript/internal/ast"
	"github.com/AurielSolaris/runescript/internal/diagnostics"
	"github.com/AurielSolaris/runescript/internal/dom"
	"github.com/AurielSolaris/runescript/internal/types"
)

func (c *checker) collectionType(ref *ast.TypeRef) *types.Type {
	if !c.dom {
		return c.domType(ref)
	}
	c.domUsed[c.file] = true
	arity := 1
	if ref.Name == "SignalMap" {
		arity = 2
	}
	if len(ref.Args) != arity {
		c.errorf(diagnostics.TypeArgs, ref.Span, "%s expects %d type argument(s)", ref.Name, arity)
		return types.InvalidT
	}
	var args []*types.Type
	var names []string
	for i, arg := range ref.Args {
		t := c.resolveType(arg)
		if t.Kind == types.Invalid {
			return types.InvalidT
		}
		if !types.IsScalar(t) && t.Kind != types.Char && !(ref.Name != "SignalSet" && i == arity-1 && (t.Kind == types.Class || t.Kind == types.Struct)) {
			c.errorf(diagnostics.TypeArgs, arg.Span, "unsupported %s argument %s: keys and set members must be scalar", ref.Name, t)
			return types.InvalidT
		}
		args = append(args, t)
		names = append(names, t.String())
	}
	for _, t := range c.collections {
		if strings.HasPrefix(t.Name, ref.Name+"<") && types.Identical(t.OpaqueArgs[0], args[0]) && types.Identical(t.OpaqueArgs[arity-1], args[arity-1]) {
			return t
		}
	}
	t := types.NewOpaque(ref.Name + "<" + strings.Join(names, ", ") + ">")
	t.OpaqueArgs = args
	c.collections = append(c.collections, t)
	return t
}

func (c *checker) collectionInit(call *ast.CallExpr, dst *types.Type) bool {
	op := dom.Collection(dst)
	if op == "" || call.Pkg == nil || call.Fn == nil || call.Fn.Name != op {
		return false
	}
	b := c.quals[call.Pkg.Name]
	if b == nil || b.rune != "dom" {
		return false
	}
	b.used = true
	c.info.DOMCalls[call] = op
	c.info.Types[call] = dst
	c.checkArgs(types.NewFunc(nil, dst), call, "dom."+op)
	return true
}

func iterationType(t *types.Type) *types.Type {
	if dom.Collection(t) != "" {
		return dom.BrowserSignature("values", t).Result
	}
	return t
}
