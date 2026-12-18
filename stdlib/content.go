package stdlib

import (
	"github.com/AurielSolaris/runescript/internal/types"
	"github.com/AurielSolaris/runescript/stdlib/html"
	"github.com/AurielSolaris/runescript/stdlib/markdown"
	"github.com/AurielSolaris/runescript/stdlib/url"
)

func init() {
	s := types.StringT
	unary := func(name string, f func(string) string) *Func {
		return fn(name, s, func(a []any) any { return f(a[0].(string)) }, s)
	}
	h := &Package{Path: "html", Qualifier: "html"}
	h.add(unary("escape", html.Escape), unary("attribute", html.Attribute), unary("paragraph", html.Paragraph), unary("code", html.Code))
	register(h)
	md := &Package{Path: "markdown", Qualifier: "markdown"}
	md.add(unary("html", markdown.HTML), unary("text", markdown.Text),
		fn("headings", types.NewArray(s), func(a []any) any { return markdown.Extract(a[0].(string), true) }, s))
	register(md)

	checked := func(value string, ok bool) string {
		if !ok {
			argFault("invalid UTF-8 or percent escape in URL component")
		}
		return value
	}
	u := &Package{Path: "url", Qualifier: "url"}
	u.add(unary("encode", url.Encode),
		unary("decode", func(s string) string { return checked(url.Decode(s)) }),
		unary("scheme", func(s string) string { return url.Parse(s).Scheme }),
		unary("authority", func(s string) string { return url.Parse(s).Authority }),
		unary("path", func(s string) string { return url.Parse(s).Path }),
		unary("query", func(s string) string { return url.Parse(s).Query }),
		unary("fragment", func(s string) string { return url.Parse(s).Fragment }),
		fn("param", s, func(a []any) any { return checked(url.Param(a[0].(string), a[1].(string))) }, s, s))
	register(u)
}
