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
	root := g.telement(&b, t.Root, "", pad+"  ")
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
	fmt.Fprintf(b, "%sconst %s = %s(%t, %s);\n", pad, v, g.use("el"), e.SVG, quote(e.Tag))
	style := g.extractedStyle(e)
	for _, a := range e.Attrs {
		if style != "" && a.Name == "style" {
			fmt.Fprintf(b, "%s%s(%s, %s, %s);\n", pad, g.use("attr"), v, quote(styleAttribute), quote(style))
			continue
		}
		site := strconv.Itoa(g.site(a.Site))
		switch {
		case a.Mode == ir.AttrEvent:
			fmt.Fprintf(b, "%s%s(%s, %s, %s, %s);\n", pad, g.use("on"), v, quote(strings.TrimPrefix(a.Name, "on")), g.expr(a.Value, precAssign), site)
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
			fmt.Fprintf(b, "%s%s(%s, () => %s, (%s, $p) => {\n", pad, g.use("each"), parent, g.expr(n.X, precAssign), g.vname(n.Var))
			g.tnodes(b, n.Body, "$p", pad+"  ")
			fmt.Fprintf(b, "%s});\n", pad)
		}
	}
}

// isWide reports whether e is a wide intermediate (ir.Arith.Wide), which
// may be a BigInt or a number outside its type's range.
