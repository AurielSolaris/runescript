package loader

import (
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/AurielSolaris/runescript/internal/ast"
	"github.com/AurielSolaris/runescript/internal/diagnostics"
)

func (l *loader) lowerAndroidTemplates(file *ast.File, src *diagnostics.Source) {
	for _, use := range file.Uses {
		if use.Path != "rune:android" {
			continue
		}
		q := "android"
		if use.Alias != nil {
			q = use.Alias.Name
		}
		var lower func(*ast.FuncDecl)
		lower = func(f *ast.FuncDecl) {
			if f.Body == nil {
				return
			}
			for i, s := range f.Body.Stmts {
				if child, ok := s.(*ast.FuncDecl); ok {
					lower(child)
				}
				template, ok := s.(*ast.TemplateStmt)
				if !ok || f.Result.Pkg == nil || f.Result.Pkg.Name != q || f.Result.Name != "View" {
					continue
				}
				if i != len(f.Body.Stmts)-1 {
					l.errorf(diagnostics.TmplPlacement, template.Span, "an Android template must end its function")
					continue
				}
				c := androidMarkup{uiTemplate: uiTemplate{loader: l, qualifier: q}, src: src}
				node := c.view(template.Root, nil)
				f.Body.Stmts[i] = &ast.ReturnStmt{Value: node, Span: template.Span}
			}
		}
		for _, f := range file.Funcs {
			lower(f)
		}
		for _, d := range file.Classes {
			for _, f := range d.Methods {
				lower(f)
			}
		}
		for _, d := range file.Structs {
			for _, f := range d.Methods {
				lower(f)
			}
		}
	}
}

type androidMarkup struct {
	uiTemplate
	src    *diagnostics.Source
	scoped []androidRules
}
type androidRules struct {
	from  int
	rules []uiCSSRule
}

var paddingUnits = regexp.MustCompile(`(?i)(padding\s*:\s*[0-9]+)dp\b`)
var textUnits = regexp.MustCompile(`(?i)(font-size\s*:\s*[0-9]+)sp\b`)

func androidCSS(text string) string {
	return textUnits.ReplaceAllString(paddingUnits.ReplaceAllString(text, "${1}px"), "${1}px")
}

var androidProperties = []string{"background-color", "color", "font-size", "padding", "flex-direction"}

func (c *androidMarkup) styleError(span ast.Span, format string, args ...any) {
	c.loader.errorf(diagnostics.TmplBadValue, span, format, args...)
}
func (c *androidMarkup) addRules(span ast.Span, text string, scope int) {
	rules, err := parseUIStylesheet(androidCSS(text))
	if err != nil {
		c.styleError(span, "%v", err)
		return
	}
	for _, rule := range rules {
		c.checkProperties(span, rule.values)
	}
	c.scoped = append(c.scoped, androidRules{scope, rules})
}

func (c *androidMarkup) link(el *ast.MElement, scope int) {
	var href, rel string
	for _, a := range el.Attrs {
		value, ok := uiAttrText(a)
		if !ok {
			c.styleError(a.Span, "Android stylesheet links require literal attributes")
			return
		}
		switch a.Name {
		case "href":
			href = value
		case "rel":
			rel = value
		default:
			c.styleError(a.Span, "unknown stylesheet link attribute %s", a.Name)
			return
		}
	}
	if rel != "stylesheet" || href == "" || filepath.IsAbs(href) || strings.ContainsAny(href, "\\:?#") || len(el.Children) != 0 {
		c.styleError(el.Span, "expected a project-relative stylesheet link")
		return
	}
	project := c.loader.prog.Dir
	if project == "" {
		project = "."
	}
	base := c.src.Name
	if !filepath.IsAbs(base) {
		base = filepath.Join(project, base)
	}
	name, err := filepath.Rel(project, filepath.Join(filepath.Dir(base), href))
	if err != nil {
		c.styleError(el.Span, "stylesheet %q: %v", href, err)
		return
	}
	root, err := os.OpenRoot(project)
	if err != nil {
		c.styleError(el.Span, "opening stylesheet root: %v", err)
		return
	}
	defer root.Close()
	file, err := root.Open(name)
	if err != nil {
		c.styleError(el.Span, "stylesheet %q: %v", href, err)
		return
	}
	defer file.Close()
	const max = 1 << 20
	text, err := io.ReadAll(io.LimitReader(file, max+1))
	if err != nil || len(text) > max {
		c.styleError(el.Span, "could not read stylesheet %q within the 1 MiB limit", href)
		return
	}
	c.addRules(el.Span, string(text), scope)
}

func (c *androidMarkup) view(el *ast.MElement, ancestors []uiMarkup) ast.Expr {
	saved := len(c.scoped)
	defer func() { c.scoped = c.scoped[:saved] }()
	node := uiMarkup{tag: el.Name, inherited: map[string]string{}}
	span := el.NameSpan
	attrs := map[string]*ast.MAttr{}
	for _, attr := range el.Attrs {
		name := attr.Name
		if name == "on:click" {
			name = "onClick"
		}
		if attrs[name] != nil {
			c.styleError(attr.Span, "duplicate Android attribute %q", name)
			continue
		}
		attrs[name] = attr
	}
	literal := func(name string) string {
		if a := attrs[name]; a != nil {
			if value, ok := uiAttrText(a); ok {
				return value
			}
			c.styleError(a.Span, "Android attribute %q requires a literal", name)
		}
		return ""
	}
	node.id, node.classes = literal("id"), strings.Fields(literal("class"))
	children := make([]ast.Markup, 0, len(el.Children))
	for _, child := range el.Children {
		if link, ok := child.(*ast.MElement); ok && link.Name == "link" {
			c.link(link, len(ancestors))
			continue
		}
		children = append(children, child)
	}
	if css := literal("css"); css != "" {
		c.addRules(span, css, len(ancestors))
	}
	if css := literal("css:scope"); css != "" {
		c.addRules(span, css, len(ancestors))
	}
	inline, err := parseUIDeclarations(androidCSS(literal("style")))
	if err != nil {
		c.styleError(span, "%v", err)
	} else {
		c.checkProperties(span, inline)
	}
	path := append(ancestors, node)
	values, specificity := map[string]string{}, map[string][3]int{}
	for _, group := range c.scoped {
		for _, rule := range group.rules {
			if rule.selector.matches(path[group.from:]) {
				for key, value := range rule.values {
					if uiSpecificity(rule.selector.score, specificity[key]) {
						values[key], specificity[key] = value, rule.selector.score
					}
				}
			}
		}
	}
	for key, value := range inline {
		values[key] = value
	}
	for _, key := range []string{"color", "font-size"} {
		if values[key] == "" && len(ancestors) > 0 {
			values[key] = ancestors[len(ancestors)-1].inherited[key]
		}
		node.inherited[key] = values[key]
	}
	path[len(path)-1] = node

	build := map[string]string{"Column": "column", "Row": "row", "Box": "box", "Scroll": "scroll", "Text": "text", "Button": "button", "TextField": "textField"}[el.Name]
	if build == "" {
		c.loader.errorf(diagnostics.TmplUnknownElement, span, "unknown Android component <%s>", el.Name)
		return uiIdent("invalidAndroidView", span)
	}
	viewGroup := build == "column" || build == "row" || build == "box" || build == "scroll"
	for _, attr := range el.Attrs {
		k := attr.Name
		switch k {
		case "id", "class", "style", "css", "css:scope":
		case "text":
			if viewGroup {
				c.styleError(attr.Span, "%s does not accept %s", el.Name, k)
			}
		case "on:input":
			if build != "textField" || attr.Expr == nil {
				c.styleError(attr.Span, "on:input requires a TextField and an interpolated handler")
			}
		case "onClick", "on:click":
			if build != "button" {
				c.styleError(attr.Span, "%s does not accept %s", el.Name, k)
			}
		default:
			c.styleError(attr.Span, "unknown Android attribute %q", k)
		}
	}
	var expr ast.Expr
	if viewGroup {
		if axis := values["flex-direction"]; axis != "" && (build == "column" || build == "row") {
			build = axis
		}
		var nodes []ast.Expr
		for _, child := range children {
			switch n := child.(type) {
			case *ast.MElement:
				nodes = append(nodes, c.view(n, path))
			case *ast.MInterp:
				nodes = append(nodes, n.X)
			default:
				c.styleError(child.NodeSpan(), "%s expects components or interpolated Views", el.Name)
			}
		}
		if build == "scroll" {
			if len(nodes) != 1 {
				c.styleError(span, "Scroll expects one child View; wrap multiple children in a Column")
				return uiIdent("invalidAndroidView", span)
			}
			expr = c.call(build, span, nodes[0])
		} else {
			expr = c.call(build, span, &ast.ArrayLit{Elems: nodes, Span: span})
		}
	} else {
		var text ast.Expr = &ast.StringLit{Value: "", Span: span}
		if a := attrs["text"]; a != nil {
			text = a.Expr
			if text == nil {
				text = &ast.StringLit{Value: literal("text"), Span: a.Span}
			}
		}
		if len(children) != 0 {
			if len(children) > 1 || attrs["text"] != nil {
				c.styleError(span, "%s expects a single text child or text attribute", el.Name)
			}
			switch n := children[0].(type) {
			case *ast.MText:
				text = &ast.StringLit{Value: n.Text, Span: n.Span}
			case *ast.MInterp:
				text = n.X
			default:
				c.styleError(n.NodeSpan(), "%s expects a text child", el.Name)
			}
		}
		args := []ast.Expr{text}
		if build == "button" {
			a := attrs["onClick"]
			if a == nil || a.Expr == nil {
				c.styleError(span, "Button requires onClick={{ handler }}")
				args = append(args, uiIdent("missingHandler", span))
			} else {
				args = append(args, a.Expr)
			}
		}
		expr = c.call(build, span, args...)
	}
	if a := attrs["on:input"]; a != nil && a.Expr != nil {
		expr = c.call("onInput", a.Span, expr, a.Expr)
	}
	for _, prop := range androidProperties {
		value := values[prop]
		if value == "" || prop == "flex-direction" {
			continue
		}
		if (prop == "color" || prop == "font-size") && viewGroup {
			continue
		}
		name := map[string]string{"background-color": "background", "color": "foreground", "font-size": "fontSize", "padding": "padding"}[prop]
		if rgba, ok := uiColor(value); ok && (prop == "color" || prop == "background-color") {
			argb := int(int32(uint32(rgba[3])<<24 | uint32(rgba[0])<<16 | uint32(rgba[1])<<8 | uint32(rgba[2])))
			literal := ast.Expr(uiInt(argb, span))
			if argb < 0 {
				literal = &ast.UnaryExpr{Op: "-", X: uiInt(-argb, span), Span: span}
			}
			expr = c.call(name, span, expr, literal)
		} else if dimension, ok := uiPixels(value); ok {
			expr = c.call(name, span, expr, uiInt(dimension, span))
		}
	}
	return expr
}
func (c *androidMarkup) checkProperties(span ast.Span, values map[string]string) {
	var unsupported []string
	for key := range values {
		if !containsAndroidProperty(key) {
			unsupported = append(unsupported, key)
		}
	}
	sort.Strings(unsupported)
	for _, key := range unsupported {
		c.styleError(span, "unsupported Android CSS property %q", key)
	}
}

func containsAndroidProperty(name string) bool {
	for _, p := range androidProperties {
		if name == p {
			return true
		}
	}
	return false
}
