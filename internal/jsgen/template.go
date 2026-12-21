package jsgen

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/AurielSolaris/runescript/internal/ir"
	"github.com/AurielSolaris/runescript/internal/types"
)

// template emits an expression that builds a template's element. Static
// parts are created once; every {{ }}, bound attribute, and $if becomes a
// binding (see the runtime) that updates only its own part of the DOM.
func (g *gen) template(t *ir.Template) string {
	var b strings.Builder
	pad := strings.Repeat("  ", g.indent)
	b.WriteString("(() => {\n")
	var root string
	if g.hydrate != nil && g.hydrate.root == t.Root {
		root = g.hydrateElement(&b, t.Root, "document.querySelector("+quote(g.hydrate.selector)+").firstElementChild", pad+"  ")
	} else {
		root = g.telement(&b, t.Root, "", pad+"  ")
	}
	fmt.Fprintf(&b, "%s  return %s;\n%s})()", pad, root, pad)
	return b.String()
}

func (g *gen) tmp() string {
	g.tmps++
	return "$n" + strconv.Itoa(g.tmps)
}

// telement emits the creation of element e, appended to parent unless
// parent is "", and returns the variable holding it.
func (g *gen) telement(b *strings.Builder, e *ir.TElement, parent, pad string) string {
	v := g.tmp()
	if e.Component != nil {
		call := e.Component
		args := g.callArgs(call.Args, call.Site)
		bind := g.use("bindComponent")
		render := g.funcName(call.Func)
		if parent == "" {
			fmt.Fprintf(b, "%sconst %s = %s(document.createDocumentFragment(), () => [%s], %s);\n", pad, v, bind, args, render)
		} else {
			fmt.Fprintf(b, "%s%s(%s, () => [%s], %s);\n", pad, bind, parent, args, render)
		}
		return v
	}
	fmt.Fprintf(b, "%sconst %s = %s(%t, %s);\n", pad, v, g.use("el"), e.SVG, quote(e.Tag))
	g.attributes(b, e, v, pad, false)
	g.tnodes(b, e.Children, v, pad)
	if parent != "" {
		fmt.Fprintf(b, "%s%s.appendChild(%s);\n", pad, parent, v)
	}
	return v
}

// attrKind tells the runtime how to show a bound attribute's value.
func attrKind(a *ir.TAttr) string {
	switch {
	case a.Mode == ir.AttrBool:
		return "bool"
	case a.Mode == ir.AttrURL:
		return "url"
	case a.Value.Type().Kind == types.Float && a.Value.Type().Bits == 32:
		return "f32"
	}
	return ""
}

func (g *gen) tnodes(b *strings.Builder, nodes []ir.TNode, parent, pad string) {
	for _, n := range nodes {
		switch n := n.(type) {
		case *ir.TElement:
			g.telement(b, n, parent, pad)
		case *ir.TText:
			fmt.Fprintf(b, "%s%s(%s, %s);\n", pad, g.use("text"), parent, quote(n.Text))
		case *ir.TInterp:
			x := g.expr(n.X, precAssign)
			switch t := n.X.Type(); {
			case t.Kind == types.Element:
				fmt.Fprintf(b, "%s%s(%s, () => %s);\n", pad, g.use("bindNode"), parent, x)
			case t.Kind == types.Float && t.Bits == 32:
				fmt.Fprintf(b, "%s%s(%s, () => %s, \"f32\");\n", pad, g.use("bindText"), parent, x)
			default:
				fmt.Fprintf(b, "%s%s(%s, () => %s, \"\");\n", pad, g.use("bindText"), parent, x)
			}
		case *ir.TIf:
			// test returns the index of the branch to show, or -1.
			test := "-1"
			if n.Else != nil {
				test = strconv.Itoa(len(n.Conds))
			}
			for i := len(n.Conds) - 1; i >= 0; i-- {
				test = g.expr(n.Conds[i], precOr) + " ? " + strconv.Itoa(i) + " : " + test
			}
			fmt.Fprintf(b, "%s%s(%s, () => (%s), (i, $p) => {\n", pad, g.use("when"), parent, test)
			branches := append(append([][]ir.TNode{}, n.Branches...), n.Else)
			for i, br := range branches {
				if len(br) == 0 {
					continue
				}
				fmt.Fprintf(b, "%s  if (i === %d) {\n", pad, i)
				g.tnodes(b, br, "$p", pad+"    ")
				fmt.Fprintf(b, "%s  }\n", pad)
			}
			fmt.Fprintf(b, "%s});\n", pad)
		case *ir.TForEach:
			name := g.vname(n.Var)
			if n.Key == nil {
				fmt.Fprintf(b, "%s%s(%s, () => %s, (%s, $p) => {\n", pad, g.use("each"), parent, g.expr(n.X, precAssign), name)
			} else {
				equal := "Object.is"
				if n.Var.Type.Kind == types.Struct && types.Comparable(n.Var.Type) {
					equal = g.use("structEq")
				}
				fmt.Fprintf(b, "%s%s(%s, () => %s, %s => %s, %s, %d, (%s, $p) => {\n", pad, g.use("keyedEach"),
					parent, g.expr(n.X, precAssign), name, g.expr(n.Key, precAssign), equal, g.site(n.Site), name)
			}
			g.tnodes(b, n.Body, "$p", pad+"  ")
			fmt.Fprintf(b, "%s});\n", pad)
		}
	}
}

func (g *gen) attributes(b *strings.Builder, e *ir.TElement, v, pad string, hydrated bool) {
	style := g.extractedStyle(e)
	for _, a := range e.Attrs {
		if hydrated && a.Value == nil && a.Mode != ir.AttrScopedCSS {
			continue
		}
		if style != "" && a.Name == "style" {
			fmt.Fprintf(b, "%s%s(%s, %s, %s);\n", pad, g.use("attr"), v, quote(styleAttribute), quote(style))
			continue
		}
		site := strconv.Itoa(g.site(a.Site))
		switch {
		case a.Mode == ir.AttrClassToggle || a.Mode == ir.AttrStyleProperty:
			// Apply property bindings after static class and style attributes.
			continue
		case a.Mode == ir.AttrScopedCSS:
			fmt.Fprintf(b, "%s%s(%s, %s);\n", pad, g.use("scopedCSS"), v, quote(a.Static))
		case a.Mode == ir.AttrReference:
			fmt.Fprintf(b, "%s%s(%s, %s, %s);\n", pad, g.use("attachRef"), v, g.expr(a.Value, precAssign), site)
		case a.Mode == ir.AttrBinding:
			fmt.Fprintf(b, "%s%s(%s, %s, %s, %s);\n", pad, g.use("bindInput"), v, quote(strings.TrimPrefix(a.Name, "bind:")), g.expr(a.Value, precAssign), site)
		case a.Mode == ir.AttrEvent:
			event, opts, _ := strings.Cut(strings.TrimPrefix(a.Name, "on"), ".")
			if strings.HasPrefix(event, ":") {
				event = "rune" + event
			}
			options := ""
			if opts != "" {
				var flags []string
				for _, key := range strings.Split(opts, ".") {
					flags = append(flags, quote(key)+":true")
				}
				options = ", {" + strings.Join(flags, ", ") + "}"
			}
			fmt.Fprintf(b, "%s%s(%s, %s, %s, %s, %t%s);\n", pad, g.use("on"), v, quote(event), g.expr(a.Value, precAssign), site, len(a.Value.Type().Params) == 1, options)
		case a.Value != nil:
			values := "null"
			if a.Values != nil {
				q := make([]string, len(a.Values))
				for i, s := range a.Values {
					q[i] = quote(s)
				}
				values = "[" + strings.Join(q, ", ") + "]"
			}
			fmt.Fprintf(b, "%s%s(%s, %s, () => %s, %s, %s, %s);\n", pad, g.use("bindAttr"), v, quote(a.Name),
				g.expr(a.Value, precAssign), quote(attrKind(a)), values, site)
		case a.Present:
			fmt.Fprintf(b, "%s%s(%s, %s, true);\n", pad, g.use("attr"), v, quote(a.Name))
		default:
			fmt.Fprintf(b, "%s%s(%s, %s, %s);\n", pad, g.use("attr"), v, quote(a.Name), quote(a.Static))
		}
	}
	for _, a := range e.Attrs {
		if a.Mode == ir.AttrClassToggle || a.Mode == ir.AttrStyleProperty {
			_, name, _ := strings.Cut(a.Name, ":")
			helper := "bindClass"
			if a.Mode == ir.AttrStyleProperty {
				helper = "bindStyle"
			}
			fmt.Fprintf(b, "%s%s(%s, %s, () => %s);\n", pad, g.use(helper), v, quote(name), g.expr(a.Value, precAssign))
		}
	}
}
