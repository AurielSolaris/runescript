package jsgen

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/AurielSolaris/runescript/internal/ir"
	"golang.org/x/net/html"
)

// A prerendered tree keeps JS only for dynamic attributes and leaf contents.
// Paths count elements, so whitespace and adjacent text nodes don't shift them.
type hydration struct {
	root     *ir.TElement
	selector string
	active   map[*ir.TElement]bool
	slots    map[ir.TNode]bool
}

// Only a single, unconditional mount of a single-use component is eligible.
// Unknown effects (including extern module initialization) keep the JS entry.
func (g *gen) prerender(p *ir.Program, opts Options) bool {
	if opts.MountHTML == nil || opts.Development || len(p.Externs) != 0 || len(p.Entry.Body.Stmts) != 2 {
		return false
	}
	stmts := p.Entry.Body.Stmts
	call, ok := stmts[0].(*ir.Eval)
	if !ok {
		return false
	}
	mount, ok := call.X.(*ir.RenderApp)
	if !ok {
		return false
	}
	ret, ok := stmts[1].(*ir.Return)
	if !ok {
		return false
	}
	code, ok := ret.Value.(*ir.IntConst)
	if !ok || code.Value != 0 {
		return false
	}
	selector, ok := mount.Selector.(*ir.StringConst)
	if !ok {
		return false
	}
	ref, ok := mount.Component.(*ir.FuncRef)
	if !ok {
		return false
	}
	body := ref.Func.Body.Stmts
	if len(body) == 0 {
		return false
	}
	last, ok := body[len(body)-1].(*ir.Return)
	if !ok {
		return false
	}
	tpl, ok := last.Value.(*ir.Template)
	if !ok {
		return false
	}
	for f := range g.liveFuncs {
		if f == p.Entry {
			continue
		}
		if !ir.Walk(f.Body, func(n any) ir.WalkAction {
			switch x := n.(type) {
			case *ir.FuncRef:
				if x.Func == ref.Func || x.Func == p.Entry {
					return ir.WalkStop
				}
			case *ir.CallFunc:
				if x.Func == ref.Func || x.Func == p.Entry {
					return ir.WalkStop
				}
			case *ir.RenderApp:
				return ir.WalkStop
			}
			return ir.WalkChildren
		}) {
			return false
		}
	}
	h := &hydration{tpl.Root, selector.Value, map[*ir.TElement]bool{}, map[ir.TNode]bool{}}
	node := h.build(g, tpl.Root)
	if node == nil || !opts.MountHTML(selector.Value, node) {
		return false
	}
	g.hydrate = h
	return !h.active[tpl.Root] && len(body) == 1
}

func staticText(x ir.Expr) (string, bool) {
	switch v := x.(type) {
	case *ir.StringConst:
		return v.Value, true
	case *ir.IntConst:
		return strconv.FormatInt(v.Value, 10), true
	case *ir.BoolConst:
		return strconv.FormatBool(v.Value), true
	}
	return "", false
}

func (h *hydration) build(g *gen, e *ir.TElement) *html.Node {
	if e.Component != nil || e.SVG || strings.Contains(e.Tag, "-") {
		return nil
	}
	switch strings.ToLower(e.Tag) {
	case "script", "style", "noscript", "template", "textarea", "iframe", "title", "xmp", "plaintext", "noembed", "noframes", "listing", "pre":
		return nil
	}
	node := &html.Node{Type: html.ElementNode, Data: e.Tag}
	style := g.extractedStyle(e)
	for _, a := range e.Attrs {
		if a.Value != nil || a.Mode == ir.AttrScopedCSS {
			h.active[e] = true
			continue
		}
		name, value := a.Name, a.Static
		if strings.HasPrefix(strings.ToLower(name), "on") {
			return nil
		}
		if name == "style" && style != "" {
			name, value = styleAttribute, style
		}
		node.Attr = append(node.Attr, html.Attribute{Key: name, Val: value})
	}
	for i, child := range e.Children {
		switch x := child.(type) {
		case *ir.TElement:
			if x.Component != nil {
				break
			}
			sub := h.build(g, x)
			if sub == nil {
				return nil
			}
			node.AppendChild(sub)
			if h.active[x] {
				h.active[e] = true
			}
			continue
		case *ir.TText:
			node.AppendChild(&html.Node{Type: html.TextNode, Data: x.Text})
			continue
		case *ir.TInterp:
			if s, ok := staticText(x.X); ok {
				node.AppendChild(&html.Node{Type: html.TextNode, Data: s})
				continue
			}
		}
		h.active[e] = true
		h.slots[child] = true
		// Trailing bindings can append directly. Earlier bindings need a stable
		// insertion point that won't introduce a visible wrapper in the page.
		if i < len(e.Children)-1 {
			node.AppendChild(&html.Node{Type: html.ElementNode, Data: "template"})
		}
	}
	return node
}

func (g *gen) hydrateElement(b *strings.Builder, e *ir.TElement, path, pad string) string {
	v := g.tmp()
	fmt.Fprintf(b, "%sconst %s = %s;\n", pad, v, path)
	g.attributes(b, e, v, pad, true)
	children := v + ".children"
	index := 0
	for i, child := range e.Children {
		if sub, ok := child.(*ir.TElement); ok && sub.Component == nil {
			if g.hydrate.active[sub] {
				g.hydrateElement(b, sub, fmt.Sprintf("%s[%d]", children, index), pad)
			}
			index++
		} else if g.hydrate.slots[child] {
			if i == len(e.Children)-1 {
				g.tnodes(b, []ir.TNode{child}, v, pad)
				continue
			}
			// Snapshot before any replacement changes the live HTMLCollection.
			if children == v+".children" {
				children = g.tmp()
				fmt.Fprintf(b, "%sconst %s = Array.from(%s.children);\n", pad, children, v)
			}
			frag := g.tmp()
			fmt.Fprintf(b, "%sconst %s = document.createDocumentFragment();\n", pad, frag)
			g.tnodes(b, []ir.TNode{child}, frag, pad)
			fmt.Fprintf(b, "%s%s[%d].replaceWith(%s);\n", pad, children, index, frag)
			index++
		}
	}
	return v
}
