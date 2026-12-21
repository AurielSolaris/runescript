package checker

import (
	"strings"

	"github.com/AurielSolaris/runescript/internal/ast"
	"github.com/AurielSolaris/runescript/internal/diagnostics"
	"github.com/AurielSolaris/runescript/internal/types"
)

// ComponentCall records checked properties in parameter order.
type ComponentCall struct {
	Func *FuncSym
	Args []ast.Expr
}

func (c *checker) markupComponent(e *ast.MElement, reportUnknown bool) bool {
	qualifier, name, qualified := strings.Cut(e.Name, ".")
	if !qualified {
		name = qualifier
	}
	if len(name) == 0 || name[0] < 'A' || name[0] > 'Z' {
		return false
	}
	var sym *symbol
	if qualified {
		binding := c.quals[qualifier]
		if binding != nil && binding.pkg != nil {
			binding.used = true
			sym = c.pkgs[binding.pkg].syms[name]
			if sym == nil && c.privateError(binding.pkg, name, e.NameSpan) {
				return true
			}
		}
	} else {
		sym, _ = c.lookup(name)
	}
	if sym == nil || sym.fn == nil {
		if !reportUnknown {
			return false
		}
		c.errorf(diagnostics.TmplUnknownElement, e.NameSpan, "unknown component <%s>", e.Name)
		return true
	}
	f := sym.fn
	if qualified {
		c.checkProtected(f, e.NameSpan)
	}
	if f.Type.Result.Kind != types.Element {
		c.errorf(diagnostics.TmplUnknownElement, e.NameSpan, "component %s must return Element", e.Name)
		return true
	}
	if len(e.Children) != 0 {
		c.errorf(diagnostics.TmplUnknownAttr, e.Span, "component tags take properties; pass children explicitly as an Element property")
	}
	decl := f.Def
	if decl == nil {
		decl = firstDecl(f)
	}
	slots := map[string]int{}
	for i, p := range decl.Params {
		if p.Name != nil {
			slots[p.Name.Name] = i
		}
	}
	args := make([]ast.Expr, len(f.Type.Params))
	seen := map[string]bool{}
	for _, a := range e.Attrs {
		i, ok := slots[a.Name]
		if seen[a.Name] {
			c.errorf(diagnostics.TmplDuplicateAttr, a.NameSpan, "property %q is already set on <%s>", a.Name, e.Name)
			continue
		}
		seen[a.Name] = true
		if !ok {
			c.errorf(diagnostics.TmplUnknownAttr, a.NameSpan, "component <%s> has no property %q", e.Name, a.Name)
			continue
		}
		var value ast.Expr = a.Expr
		if a.Value != nil {
			value = &ast.StringLit{Value: *a.Value, Span: a.ValueSpan}
		}
		if value == nil {
			value = &ast.BoolLit{Value: true, Span: a.Span}
		}
		args[i] = value
		c.assign(f.Type.Params[i], value, "pass")
	}
	for i, value := range args {
		if value == nil {
			c.errorf(diagnostics.TmplUnknownAttr, e.NameSpan, "component <%s> needs property %q", e.Name, paramName(decl.Params[i]))
		}
	}
	if c.info.TemplateComponents == nil {
		c.info.TemplateComponents = map[*ast.MElement]*ComponentCall{}
	}
	c.info.TemplateComponents[e] = &ComponentCall{Func: f, Args: args}
	return true
}
