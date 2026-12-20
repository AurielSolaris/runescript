package checker

import (
	"github.com/AurielSolaris/runescript/internal/ast"
	"github.com/AurielSolaris/runescript/internal/diagnostics"
	"github.com/AurielSolaris/runescript/internal/types"
)

type interfaceVariant struct {
	*MemberSet
	Selector  *ast.TypeRef
	Argument  *types.Type
	resolving bool
}

func (c *checker) declareInterface(d *ast.InterfaceDecl) {
	name := d.Name.Name
	switch name {
	case "Array", "Set", "Signal", "Computed", "SignalArray", "SignalMap", "SignalSet", "Element", "ElementRef":
		c.errorf(diagnostics.NameRedeclared, d.Name.Span, "'%s' is a built-in type name", name)
		return
	}
	if types.Lookup(name) != nil {
		c.errorf(diagnostics.NameRedeclared, d.Name.Span, "'%s' is a built-in type name", name)
		return
	}
	t := types.NewClass(name)
	t.Interface = true
	// An interface value is a reference to an implementing object. The tag
	// has the same position in all implementing classes.
	t.Fields = []*types.Field{{Name: "$class", Type: types.Int}}
	cs := &MemberSet{Type: t, Name: d.Name, Span: d.Span, Visibility: d.Visibility,
		File: c.file, Pkg: c.file.Package, MethodDecls: d.Methods, Methods: map[string]*FuncSym{}}
	v := &interfaceVariant{MemberSet: cs, Selector: d.Selector}
	families := c.interfaceFamilies[cs.Pkg]
	if families == nil {
		families = map[string][]*interfaceVariant{}
		c.interfaceFamilies[cs.Pkg] = families
	}
	families[name] = append(families[name], v)
	c.interfaceVariants = append(c.interfaceVariants, v)
	c.info.Members[t] = cs
}

func (c *checker) resolveVariant(v *interfaceVariant) {
	if v.Argument != nil || v.resolving {
		return
	}
	v.resolving = true
	file, scopes, quals, broken, dom := c.file, c.scopes, c.quals, c.broken, c.dom
	c.enterFile(v.File)
	v.Argument = c.resolveType(v.Selector)
	if v.Argument.Kind != types.Invalid && !types.IsElemType(v.Argument) {
		c.errorf(diagnostics.TypeArgs, v.Selector.Span, "interface variant requires a concrete value type, found %s", v.Argument)
		v.Argument = types.InvalidT
	}
	v.Type.Name = v.Name.Name + "<" + v.Argument.String() + ">"
	v.resolving = false
	c.file, c.scopes, c.quals, c.broken, c.dom = file, scopes, quals, broken, dom
}

// interfaceType returns nil when the name is not an applicable family.
// Selection compares resolved types, so aliases cannot create extra variants.
func (c *checker) interfaceType(ref *ast.TypeRef) *types.Type {
	pkg := c.file.Package
	if ref.Pkg != nil {
		b := c.quals[ref.Pkg.Name]
		if b == nil || b.pkg == nil {
			return nil
		}
		pkg = b.pkg
	}
	variants := c.interfaceFamilies[pkg][ref.Name]
	if len(variants) == 0 {
		return nil
	}
	if len(ref.Args) == 0 {
		if ref.Pkg == nil {
			if sym, _ := c.lookup(ref.Name); sym != nil && (sym.cl != nil || sym.st != nil) {
				return nil
			}
		} else if sym := c.pkgs[pkg].syms[ref.Name]; sym != nil && (sym.cl != nil || sym.st != nil) {
			return nil
		}
	}
	if ref.Pkg != nil {
		c.quals[ref.Pkg.Name].used = true
	}
	if len(ref.Args) != 1 {
		c.errorf(diagnostics.TypeArgs, ref.Span, "interface %q needs one declared concrete variant", ref.Name)
		return types.InvalidT
	}
	argument := c.resolveType(ref.Args[0])
	if argument.Kind == types.Invalid {
		return types.InvalidT
	}
	var hidden *interfaceVariant
	for _, variant := range variants {
		c.resolveVariant(variant)
		if variant.Argument == nil || !types.Identical(argument, variant.Argument) {
			continue
		}
		if c.canAccess(variant.MemberSet, variant.Visibility) {
			return variant.Type
		}
		hidden = variant
	}
	if hidden != nil {
		c.memberVisible(hidden.MemberSet, hidden.Visibility, "interface variant", ref.String(), ref.Span)
	} else {
		c.errorf(diagnostics.TypeArgs, ref.Span, "no interface variant %s is declared", ref)
	}
	return types.InvalidT
}

func (c *checker) interfaceSignatures() {
	for _, v := range c.interfaceVariants {
		c.resolveVariant(v)
	}
	for _, v := range c.interfaceVariants {
		c.enterFile(v.File)
		if v.Argument.Kind != types.Invalid {
			for _, prior := range c.interfaceFamilies[v.Pkg][v.Name.Name] {
				if prior == v {
					break
				}
				if types.Identical(v.Argument, prior.Argument) &&
					(prior.File == v.File || prior.Visibility != ast.VisPrivate || v.Visibility != ast.VisPrivate) {
					c.errorf(diagnostics.NameRedeclared, v.Name.Span, "interface variant %s is already declared", v.Type)
					break
				}
			}
		}
		for _, md := range v.MethodDecls {
			t := c.funcType(md)
			name := md.Name.Name
			if v.Methods[name] != nil {
				c.errorf(diagnostics.NameRedeclared, md.Name.Span, "interface variant %s already has a method %q", v.Type, name)
				continue
			}
			v.Methods[name] = &FuncSym{Name: name, Type: t, Def: md, File: v.File, Pkg: v.Pkg, Owner: v.MemberSet}
		}
	}
}

func (c *checker) checkImplementations() {
	for _, cs := range c.aggregates {
		c.enterFile(cs.File)
		seen := map[*types.Type]bool{}
		for _, ref := range cs.InterfaceRefs {
			t := c.resolveType(ref)
			if t.Kind == types.Invalid {
				continue
			}
			if !t.Interface {
				c.errorf(diagnostics.TypeMismatch, ref.Span, "%s is not an interface variant", t)
				continue
			}
			if seen[t] {
				c.errorf(diagnostics.NameRedeclared, ref.Span, "class %s lists %s more than once", cs.Type, t)
				continue
			}
			seen[t] = true
			cs.Type.Implements = append(cs.Type.Implements, t)
			contract := c.info.Members[t]
			for _, decl := range contract.MethodDecls {
				required := contract.Methods[decl.Name.Name]
				if required.Def != decl {
					continue
				}
				method := cs.method(required.Name)
				if method == nil || method.visibility() != ast.VisPublic {
					c.errorf(diagnostics.TypeMismatch, ref.Span, "class %s must provide a public method %q to implement %s", cs.Type, required.Name, t)
					continue
				}
				if !hasInvalid(method.Type) && !hasInvalid(required.Type) && !types.Identical(method.Type, required.Type) {
					c.errorf(diagnostics.TypeMismatch, ref.Span, "method %q of %s must have type %s to implement %s, found %s",
						required.Name, cs.Type, required.Type, t, method.Type)
				}
			}
		}
	}
}

// Implementation returns the public method that satisfied contract on this
// concrete class or its first declaring base. Subsequent classes can replace
// it only by overriding the same signature.
func (cs *MemberSet) Implementation(contract *FuncSym) *FuncSym {
	for current := cs; current != nil; current = current.Base {
		if method := current.Methods[contract.Name]; method != nil && method.visibility() == ast.VisPublic &&
			types.Identical(method.Type, contract.Type) {
			return method
		}
	}
	return nil
}
