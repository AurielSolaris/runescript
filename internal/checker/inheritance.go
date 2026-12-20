package checker

import (
	"github.com/AurielSolaris/runescript/internal/ast"
	"github.com/AurielSolaris/runescript/internal/diagnostics"
	"github.com/AurielSolaris/runescript/internal/types"
)

// orderClasses resolves base names before laying out fields or checking overrides.
func (c *checker) orderClasses() {
	var ordered []*MemberSet
	state := map[*MemberSet]uint8{}
	var visit func(*MemberSet)
	visit = func(cs *MemberSet) {
		if state[cs] != 0 {
			return
		}
		state[cs] = 1
		if cs.BaseRef != nil {
			c.enterFile(cs.File)
			t := c.resolveType(cs.BaseRef)
			switch t.Kind {
			case types.Invalid:
			case types.Class:
				base := c.info.Members[t]
				if t.Interface {
					c.errorf(diagnostics.TypeMismatch, cs.BaseRef.Span, "%s is an interface variant; use implements", t)
				} else if state[base] == 1 {
					c.errorf(diagnostics.TypeMismatch, cs.BaseRef.Span, "inheritance cycle through class %s", t)
				} else {
					visit(base)
					cs.Base = base
					cs.Type.Super = t
				}
			default:
				c.errorf(diagnostics.TypeMismatch, cs.BaseRef.Span, "base type %s is not a class", t)
			}
		}
		state[cs] = 2
		ordered = append(ordered, cs)
	}
	for _, cs := range c.aggregates {
		visit(cs)
	}
	participants := map[*MemberSet]bool{}
	for _, cs := range ordered {
		if len(cs.InterfaceRefs) > 0 {
			participants[cs] = true
		}
		if cs.Base != nil {
			participants[cs] = true
			participants[cs.Base] = true
		}
	}
	for i, cs := range ordered {
		if participants[cs] {
			cs.ClassTag = int64(i) + 1
		}
	}
	c.aggregates = ordered
}

func (cs *MemberSet) method(name string) *FuncSym {
	for ; cs != nil; cs = cs.Base {
		if m := cs.Methods[name]; m != nil {
			return m
		}
	}
	return nil
}

func (cs *MemberSet) fieldOwner(index int) *MemberSet {
	for cs.Base != nil && index < cs.OwnStart {
		cs = cs.Base
	}
	return cs
}

func (c *checker) checkOverride(cs *MemberSet, method *FuncSym) {
	base := cs.Base.method(method.Name)
	def := method.Def
	if base == nil || base.visibility() == ast.VisPrivate || !c.canAccess(base.Owner, base.visibility()) {
		if def.Override {
			c.errorf(diagnostics.TypeMismatch, def.Name.Span, "method %q has no accessible base method to override", method.Name)
		}
		return
	}
	if !def.Override {
		c.errorf(diagnostics.NameRedeclared, def.Name.Span, "overriding method %q requires 'override'", method.Name)
	}
	if !hasInvalid(method.Type) && !hasInvalid(base.Type) && !types.Identical(method.Type, base.Type) {
		c.errorf(diagnostics.TypeMismatch, def.Name.Span, "override of %q must have type %s, found %s", method.Name, base.Type, method.Type)
	}
	if method.visibility() > base.visibility() {
		c.errorf(diagnostics.NameNotVisible, def.Name.Span, "override of %q cannot reduce its visibility", method.Name)
	}
	method.Overrides = base
}

func (c *checker) checkSuperConstructor(cs *MemberSet, span diagnostics.Span) {
	if cs.Base == nil {
		if cs.SuperCall != nil {
			c.errorf(diagnostics.TypeMismatch, cs.SuperCall.Span, "super(...) requires a base class")
		}
		return
	}
	base := cs.Base
	if cs.SuperCall == nil {
		if len(base.Ctor.Type.Params) != 0 {
			c.errorf(diagnostics.TypeArgCount, span, "constructor must begin with super(...) to pass arguments to %s", base.Type)
		}
		c.memberVisible(base, base.CtorVis, "constructor", base.Type.Name, span)
		return
	}
	call := cs.SuperCall
	c.memberVisible(base, base.CtorVis, "constructor", base.Type.Name, call.Span)
	// The receiver cannot be observed until the base constructor has run.
	previous := c.this
	c.this = nil
	c.checkArgs(base.Ctor.Type, call, "base constructor")
	c.this = previous
}

func (c *checker) isSuperReceiver() bool {
	if c.this == nil || c.this.Type.Kind != types.Class || c.quals["super"] != nil {
		return false
	}
	symbol, _ := c.lookup("super")
	return symbol == nil
}

func (c *checker) superMethod(e *ast.CallExpr, name *ast.Ident) *types.Type {
	if c.this == nil || c.this.Base == nil {
		c.errorf(diagnostics.NameUndefined, name.Span, "super method calls require a derived class")
		c.exprs(e.Args)
		return types.InvalidT
	}
	method := c.this.Base.method(name.Name)
	if method == nil {
		c.errorf(diagnostics.TypeNoField, name.Span, "base class %s has no method %q", c.this.Base.Type, name.Name)
		c.exprs(e.Args)
		return types.InvalidT
	}
	c.memberVisible(method.Owner, method.visibility(), "method", name.Name, name.Span)
	c.info.MethodCalls[e] = &MethodCall{Method: method, Super: true}
	return c.checkArgs(method.Type, e, "base method")
}
