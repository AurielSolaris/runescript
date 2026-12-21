package checker

import (
	"github.com/AurielSolaris/runescript/internal/ast"
	"github.com/AurielSolaris/runescript/internal/diagnostics"
	"github.com/AurielSolaris/runescript/internal/types"
)

type StaticField struct {
	Owner *MemberSet
	Decl  *ast.MemberField
	Type  *types.Type
}

type PropertyAccess struct {
	Get, Set *FuncSym
}

func MemberName(d *ast.FuncDecl) string {
	name := d.Name.Name
	if d.Accessor != "" {
		name = d.Accessor + "$" + name
	}
	if d.Static {
		name = "static$" + name
	}
	return name
}

func (c *checker) checkProperties(cs *MemberSet) {
	for _, d := range cs.MethodDecls {
		if d.Accessor == "" {
			continue
		}
		m := cs.Methods[MemberName(d)]
		if m == nil || m.Def != d {
			continue
		}
		if d.Accessor == "get" {
			if len(m.Type.Params) != 0 || m.Type.Result.Kind == types.Void {
				c.errorf(diagnostics.TypeMismatch, d.Name.Span, "getter %q must take no arguments and return a value", d.Name.Name)
			}
		} else if len(m.Type.Params) != 1 || m.Type.Result.Kind != types.Void {
			c.errorf(diagnostics.TypeMismatch, d.Name.Span, "setter %q must take one argument and return void", d.Name.Name)
		}
		p := cs.property(d.Name.Name, d.Static)
		if p.Get != nil && p.Set != nil && len(p.Set.Type.Params) == 1 &&
			(d.Accessor == "set" || p.Set.Owner != cs) &&
			!types.Identical(p.Get.Type.Result, p.Set.Type.Params[0]) {
			c.errorf(diagnostics.TypeMismatch, d.Name.Span, "getter and setter for %q must use the same type", d.Name.Name)
		}
	}
}

func (c *checker) requirePropertyGetter(e ast.Expr) {
	sel, ok := unparen(e).(*ast.SelectorExpr)
	if !ok {
		return
	}
	if p, ok := c.info.Properties[sel]; ok {
		if p.Get == nil {
			c.errorf(diagnostics.TypeNoField, sel.Name.Span, "updating property %q requires a getter", sel.Name.Name)
		} else {
			c.memberVisible(p.Get.Owner, p.Get.visibility(), "getter", sel.Name.Name, sel.Name.Span)
		}
	}
}

func (cs *MemberSet) property(name string, static bool) PropertyAccess {
	prefix := ""
	if static {
		prefix = "static$"
	}
	return PropertyAccess{cs.method(prefix + "get$" + name), cs.method(prefix + "set$" + name)}
}

func (c *checker) propertyPlace(e *ast.SelectorExpr, p PropertyAccess, write bool) *types.Type {
	m := p.Get
	if write {
		m = p.Set
	}
	if m == nil {
		c.errorf(diagnostics.TypeNoField, e.Name.Span, "property %q has no %s", e.Name.Name, map[bool]string{false: "getter", true: "setter"}[write])
		return types.InvalidT
	}
	c.memberVisible(m.Owner, m.visibility(), "property", e.Name.Name, e.Name.Span)
	c.info.Properties[e] = p
	if write {
		if len(m.Type.Params) != 1 {
			return types.InvalidT
		}
		return m.Type.Params[0]
	}
	return m.Type.Result
}

// staticClass recognizes a class name in the receiver position only. A
// variable with the same name continues to be an ordinary receiver.
func (c *checker) staticClass(e ast.Expr) *MemberSet {
	switch x := unparen(e).(type) {
	case *ast.Ident:
		sym, _ := c.lookup(x.Name)
		if sym != nil {
			return sym.cl
		}
	case *ast.SelectorExpr:
		id, ok := x.X.(*ast.Ident)
		if !ok || c.isVariable(id.Name) {
			return nil
		}
		b := c.quals[id.Name]
		if b == nil || b.pkg == nil {
			return nil
		}
		if sym := c.pkgs[b.pkg].syms[x.Name.Name]; sym != nil && sym.cl != nil {
			b.used = true
			if sym.cl.Visibility == ast.VisProtected && sym.cl.Pkg != c.file.Package {
				c.memberVisible(sym.cl, sym.cl.Visibility, "class", sym.cl.Name.Name, x.Span)
			}
			return sym.cl
		}
	}
	return nil
}

func (c *checker) staticSelection(e *ast.SelectorExpr, cs *MemberSet, write bool) *types.Type {
	if p := cs.property(e.Name.Name, true); p.Get != nil || p.Set != nil {
		return c.propertyPlace(e, p, write)
	}
	for t := cs; t != nil; t = t.Base {
		if field := t.StaticFields[e.Name.Name]; field != nil {
			c.memberVisible(t, field.Decl.Visibility, "static field", e.Name.Name, e.Name.Span)
			c.info.StaticFields[e] = field
			return field.Type
		}
	}
	if m := cs.method("static$" + e.Name.Name); m != nil && !write {
		c.memberVisible(m.Owner, m.visibility(), "static method", e.Name.Name, e.Name.Span)
		c.info.MethodValues[e] = m
		return m.Type
	}
	c.errorf(diagnostics.TypeNoField, e.Name.Span, "class %s has no static member %q", cs.Type, e.Name.Name)
	return types.InvalidT
}

func (c *checker) staticCall(e *ast.CallExpr, cs *MemberSet, name *ast.Ident) *types.Type {
	if m := cs.method("static$" + name.Name); m != nil {
		c.memberVisible(m.Owner, m.visibility(), "static method", name.Name, name.Span)
		c.info.Callees[e] = m
		return c.checkArgs(m.Type, e, "static method")
	}
	sel := e.Callee.(*ast.SelectorExpr)
	t := c.staticSelection(sel, cs, false)
	c.info.Types[sel] = t
	return c.callValue(t, e, "static member "+name.Name)
}
