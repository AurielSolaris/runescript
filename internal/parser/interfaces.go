package parser

import (
	"github.com/AurielSolaris/runescript/internal/ast"
	"github.com/AurielSolaris/runescript/internal/diagnostics"
	"github.com/AurielSolaris/runescript/internal/lexer"
)

func (p *parser) isInterfaceDecl() bool {
	_, visibility := visibilities[p.tok().Text]
	return visibility && p.peekTok(1).Kind == lexer.Ident && p.peekTok(1).Text == "interface" &&
		p.peekTok(2).Kind == lexer.Ident && (p.isOp(3, "<") || p.peekTok(3).Kind == lexer.LBrace)
}

func (p *parser) interfaceDecl() *ast.InterfaceDecl {
	access := p.next()
	p.next() // contextual "interface"
	name := p.tok()
	ref := p.typeRef("interface variant")
	if ref.Func != nil || ref.Pkg != nil || len(ref.Args) != 1 {
		p.fail(diagnostics.ParseUnexpected, ref.Span, "an interface declaration must name one concrete variant, e.g. Drawable<int>")
	}
	d := &ast.InterfaceDecl{
		Visibility: visibilities[access.Text],
		Name:       &ast.Ident{Name: name.Text, Span: name.Span},
		Selector:   ref.Args[0],
	}
	p.expect(lexer.LBrace, "'{' to begin the interface")
	for !p.is(lexer.RBrace, "") {
		start := p.tok().Span
		if vis, ok := visibilities[p.tok().Text]; ok && p.tok().Kind == lexer.Keyword {
			p.next()
			if vis != ast.VisPublic {
				p.fail(diagnostics.ParseUnexpected, start, "interface methods are public")
			}
		}
		fn := &ast.FuncDecl{Visibility: ast.VisPublic, Result: p.typeRef("method result type")}
		fn.Name = p.ident("method name")
		p.funcRest(fn, start, true)
		if fn.Body != nil {
			p.fail(diagnostics.ParseUnexpected, fn.Body.Span, "interface methods declare a signature and end with ';'")
		}
		d.Methods = append(d.Methods, fn)
	}
	d.Span = span(access.Span, p.next().Span)
	return d
}
