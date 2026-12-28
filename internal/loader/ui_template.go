package loader

import (
	"slices"
	"strconv"
	"strings"

	"github.com/AurielSolaris/runescript/internal/ast"
	"github.com/AurielSolaris/runescript/internal/diagnostics"
)

type uiMarkup struct {
	tag, id   string
	classes   []string
	inline    map[string]string
	inherited map[string]string
}

type uiTemplate struct {
	loader    *loader
	qualifier string
	rules     []uiCSSRule
}

// Native UI templates lower to ordinary typed RuneScript calls. The same
// parsed syntax can coexist with DOM templates returning Element.
func (l *loader) lowerUITemplates(file *ast.File) {
	for _, use := range file.Uses {
		if use.Path != "rune:ui" {
			continue
		}
		qualifier := "ui"
		if use.Alias != nil {
			qualifier = use.Alias.Name
		}
		for _, fn := range file.Funcs {
			l.lowerUIFunction(fn, qualifier)
		}
		for _, class := range file.Classes {
			for _, fn := range class.Methods {
				l.lowerUIFunction(fn, qualifier)
			}
		}
		for _, structure := range file.Structs {
			for _, fn := range structure.Methods {
				l.lowerUIFunction(fn, qualifier)
			}
		}
	}
}

func (l *loader) lowerUIFunction(fn *ast.FuncDecl, qualifier string) {
	if fn.Body == nil {
		return
	}
	result := fn.Result
	for i, stmt := range fn.Body.Stmts {
		if inner, ok := stmt.(*ast.FuncDecl); ok {
			l.lowerUIFunction(inner, qualifier)
			continue
		}
		tpl, ok := stmt.(*ast.TemplateStmt)
		if !ok || result.Pkg == nil || result.Pkg.Name != qualifier || result.Name != "Node" {
			continue
		}
		if i != len(fn.Body.Stmts)-1 {
			l.errorf(diagnostics.TmplPlacement, tpl.Span, "a rune:ui template must end its function")
			continue
		}
		compiler := uiTemplate{loader: l, qualifier: qualifier}
		value := compiler.element(tpl.Root, nil)
		fn.Body.Stmts[i] = &ast.ReturnStmt{Value: value, Span: tpl.Span}
	}
}

func uiIdent(name string, span ast.Span) *ast.Ident {
	return &ast.Ident{Name: name, Span: span}
}

func uiInt(value int, span ast.Span) *ast.IntLit {
	return &ast.IntLit{Value: uint64(value), Text: strconv.Itoa(value), Span: span}
}

func (c *uiTemplate) call(name string, span ast.Span, args ...ast.Expr) *ast.CallExpr {
	return &ast.CallExpr{Pkg: uiIdent(c.qualifier, span), Fn: uiIdent(name, span), Args: args, Span: span}
}

func uiAttrText(attr *ast.MAttr) (string, bool) {
	if attr.Value != nil {
		return *attr.Value, true
	}
	if literal, ok := attr.Expr.(*ast.StringLit); ok {
		return literal.Value, true
	}
	return "", false
}

func (c *uiTemplate) element(element *ast.MElement, ancestors []uiMarkup) ast.Expr {
	tag := element.Name
	build := ""
	var properties []string
	switch tag {
	case "Row", "row":
		build = "row"
	case "Column", "column", "div":
		build = "column"
	case "Box", "box":
		build = "overlay"
	case "Text":
		build, properties = "text", []string{"text"}
	case "TextField":
		build, properties = "textField", []string{"value"}
	case "OutlinedTextField":
		build, properties = "outlinedTextField", []string{"value"}
	case "Button":
		build, properties = "button", []string{"text", "onClick"}
	case "IconButton":
		build, properties = "iconButton", []string{"icon", "onClick"}
	case "LazyColumn":
		build, properties = "lazyColumn", []string{"count", "first", "visible", "item"}
	case "LazyRow":
		build, properties = "lazyRow", []string{"count", "first", "visible", "item"}
	default:
		c.loader.errorf(diagnostics.TmplUnknownElement, element.NameSpan, "unknown rune:ui component <%s>", tag)
		return nil
	}

	node := uiMarkup{tag: tag}
	attrs := map[string]*ast.MAttr{}
	var inline map[string]string
	for _, a := range element.Attrs {
		if attrs[a.Name] != nil {
			c.loader.errorf(diagnostics.TmplDuplicateAttr, a.NameSpan, "attribute %q is already set", a.Name)
			continue
		}
		attrs[a.Name] = a
		if slices.Contains(properties, a.Name) {
			continue
		}
		switch a.Name {
		case "id", "class", "css", "style":
			value, ok := uiAttrText(a)
			if !ok {
				c.loader.errorf(diagnostics.TmplBadValue, a.Span, "rune:ui %q requires a string literal", a.Name)
				continue
			}
			var err error
			switch a.Name {
			case "id":
				node.id = value
			case "class":
				node.classes = strings.Fields(value)
			case "css":
				if len(ancestors) != 0 {
					c.loader.errorf(diagnostics.TmplUnknownAttr, a.Span, "css belongs on the root of a rune:ui template")
					continue
				}
				c.rules, err = parseUIStylesheet(value)
			case "style":
				value, err = stripUICSSComments(value)
				if err == nil {
					inline, err = parseUIDeclarations(value)
				}
			}
			if err != nil {
				c.loader.errorf(diagnostics.TmplBadValue, a.ValueSpan, "%s", err)
			}
		default:
			c.loader.errorf(diagnostics.TmplUnknownAttr, a.NameSpan, "unknown rune:ui attribute %q on <%s>", a.Name, tag)
		}
	}

	node.inline = inline
	path := append(ancestors, node)
	style := c.style(path, inline)
	node.inherited = map[string]string{}
	for _, property := range []string{"color", "font-size", "font-family"} {
		value := style[property]
		if value == "" && len(ancestors) != 0 {
			value = ancestors[len(ancestors)-1].inherited[property]
		}
		if value != "" {
			style[property] = value
			node.inherited[property] = value
		}
	}
	path[len(path)-1] = node
	if build == "row" || build == "column" {
		switch style["flex-direction"] {
		case "row":
			build = "row"
		case "column":
			build = "column"
		case "":
			if tag == "div" && style["display"] == "flex" {
				build = "row"
			}
		}
	}
	span := element.NameSpan
	opts := c.options(style, ancestors, span)
	args := []ast.Expr{opts}
	switch build {
	case "row", "column", "overlay":
		var children []ast.Expr
		for _, child := range element.Children {
			switch child := child.(type) {
			case *ast.MElement:
				children = append(children, c.element(child, path))
			case *ast.MInterp:
				children = append(children, child.X)
			default:
				c.loader.errorf(diagnostics.TmplBadInterp, child.NodeSpan(), "<%s> expects components or {{ ui.Node }} children", tag)
			}
		}
		args = append(args, &ast.ArrayLit{Elems: children, Span: span})
	default:
		// Text and Button also accept a single text child as their label.
		var label ast.Expr
		if len(element.Children) == 1 && (build == "text" || build == "button") && attrs["text"] == nil {
			switch content := element.Children[0].(type) {
			case *ast.MText:
				label = &ast.StringLit{Value: content.Text, Span: content.Span}
			case *ast.MInterp:
				label = content.X
			}
		}
		if len(element.Children) != 0 && label == nil {
			c.loader.errorf(diagnostics.TmplBadValue, element.Span, "<%s> does not accept these children", tag)
		}
		for _, property := range properties {
			if property == "text" && label != nil {
				args = append(args, label)
				continue
			}
			attr := attrs[property]
			switch {
			case attr == nil:
				c.loader.errorf(diagnostics.TmplBadValue, span, "<%s> requires %q", tag, property)
			case attr.Expr != nil:
				args = append(args, attr.Expr)
			case attr.Value != nil:
				args = append(args, &ast.StringLit{Value: *attr.Value, Span: attr.ValueSpan})
			default:
				c.loader.errorf(diagnostics.TmplBadValue, attr.Span, "attribute %q needs a value", property)
			}
		}
	}
	expr := ast.Expr(c.call(build, span, args...))
	if color, ok := uiColor(style["background-color"]); ok {
		expr = c.call("background", span, expr, c.color(color, span))
	}
	if radius, ok := uiPixels(style["border-radius"]); ok {
		expr = c.call("rounded", span, expr, uiInt(radius, span))
	}
	if value := style["overflow"]; value != "" {
		expr = c.call("clip", span, expr, &ast.BoolLit{Value: value == "hidden", Span: span})
	}
	if color, ok := uiColor(style["color"]); ok {
		expr = c.call("foreground", span, expr, c.color(color, span))
	}
	if mono, ok := uiFontFamily(style["font-family"]); ok {
		expr = c.call("fontFamily", span, expr, &ast.BoolLit{Value: mono, Span: span})
	}
	if size, ok := uiPixels(style["font-size"]); ok {
		expr = c.call("fontSize", span, expr, uiInt(size, span))
	}
	return expr
}

func (c *uiTemplate) color(color [4]int, span ast.Span) ast.Expr {
	return c.call("rgba", span, uiInt(color[0], span), uiInt(color[1], span), uiInt(color[2], span), uiInt(color[3], span))
}

func uiMatches(part uiSelectorPart, node uiMarkup) bool {
	if (part.tag != "" && part.tag != node.tag) || (part.id != "" && part.id != node.id) {
		return false
	}
	for _, class := range part.classes {
		if !slices.Contains(node.classes, class) {
			return false
		}
	}
	return true
}

func (selector uiSelector) matches(path []uiMarkup) bool {
	last := len(path) - 1
	if !uiMatches(selector.parts[len(selector.parts)-1], path[last]) {
		return false
	}
	for i := len(selector.parts) - 2; i >= 0; i-- {
		last--
		for last >= 0 && !uiMatches(selector.parts[i], path[last]) {
			last--
		}
		if last < 0 {
			return false
		}
	}
	return true
}

func uiSpecificity(left, right [3]int) bool {
	for i := range left {
		if left[i] != right[i] {
			return left[i] > right[i]
		}
	}
	return true
}

func (c *uiTemplate) style(path []uiMarkup, inline map[string]string) map[string]string {
	values := map[string]string{}
	scores := map[string][3]int{}
	for _, rule := range c.rules {
		if !rule.selector.matches(path) {
			continue
		}
		for key, value := range rule.values {
			if uiSpecificity(rule.selector.score, scores[key]) {
				values[key], scores[key] = value, rule.selector.score
			}
		}
	}
	for key, value := range inline {
		values[key] = value
	}
	return values
}

func (c *uiTemplate) options(style map[string]string, ancestors []uiMarkup, span ast.Span) ast.Expr {
	alignMain, _ := uiAlign(style["justify-content"])
	alignCross, _ := uiAlign(style["align-items"])
	padding, _ := uiPixels(style["padding"])
	gap, _ := uiPixels(style["gap"])
	growAxis := ""
	if style["flex-grow"] == "1" && len(ancestors) != 0 {
		parent := ancestors[len(ancestors)-1]
		dir := parent.tag == "Row" || parent.tag == "row" || parent.tag == "LazyRow"
		if parentStyle := c.style(ancestors, parent.inline); parentStyle["flex-direction"] != "" {
			dir = parentStyle["flex-direction"] == "row"
		} else if parent.tag == "div" && parentStyle["display"] == "flex" {
			dir = true
		}
		growAxis = "height"
		if dir {
			growAxis = "width"
		}
	}
	makeDim := func(axis string) ast.Expr {
		minimum, _ := uiPixels(style["min-"+axis])
		maximum, ok := uiPixels(style["max-"+axis])
		if !ok {
			maximum = 32768
		}
		if minimum > maximum {
			c.loader.errorf(diagnostics.TmplBadValue, span, "min-%s exceeds max-%s", axis, axis)
			maximum = minimum
		}

		if fixed, ok := uiPixels(style[axis]); ok {
			return c.call("fixed", span, uiInt(min(maximum, max(minimum, fixed)), span))
		}
		lo, hi := uiInt(minimum, span), uiInt(maximum, span)
		if pct, ok := uiPercent(style[axis]); ok {
			return c.call("percent", span, uiInt(pct, span), lo, hi)
		}
		if axis == growAxis {
			return c.call("grow", span, lo, hi)
		}
		return c.call("fit", span, lo, hi)
	}
	field := func(name string, value ast.Expr) *ast.FieldInit {
		return &ast.FieldInit{Name: uiIdent(name, span), Value: value}
	}
	return &ast.StructLit{Pkg: uiIdent(c.qualifier, span), Name: uiIdent("LayoutOptions", span), Span: span,
		Fields: []*ast.FieldInit{
			field("width", makeDim("width")), field("height", makeDim("height")),
			field("padding", uiInt(padding, span)), field("gap", uiInt(gap, span)),
			field("mainAlign", uiInt(alignMain, span)), field("crossAlign", uiInt(alignCross, span)),
		}}
}
