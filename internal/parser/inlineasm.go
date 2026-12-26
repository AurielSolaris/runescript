package parser

import (
	"github.com/AurielSolaris/runescript/internal/ast"
	"github.com/AurielSolaris/runescript/internal/diagnostics"
	"github.com/AurielSolaris/runescript/internal/lexer"
)

func (p *parser) asmStart() bool {
	return p.is(lexer.Ident, "asm") && p.peekTok(1).Kind == lexer.Ident && p.peekTok(2).Kind == lexer.LParen
}

func (p *parser) asmExpr() ast.Expr {
	start := p.next()
	e := &ast.AsmExpr{Arch: p.ident("assembly architecture"), Keyword: start.Span}
	p.expect(lexer.LParen, "'(' before assembly result type")
	e.Result = p.typeRef("assembly result type")
	p.expect(lexer.RParen, "')' after assembly result type")
	p.expect(lexer.LBrace, "'{' before assembly body")
	for !p.is(lexer.RBrace, "") {
		name := p.ident("input binding or instruction")
		if p.is(lexer.Assign, "") {
			if len(e.Instructions) != 0 {
				p.failHelp(diagnostics.ParseUnexpected, name.Span, "move the input binding before the first instruction",
					"assembly input bindings must precede instructions")
			}
			p.next()
			p.expect(lexer.LBrace, "'{' before the RuneScript input expression")
			value := p.expr()
			p.expect(lexer.RBrace, "'}' after the RuneScript input expression")
			p.expect(lexer.Semicolon, "';' after assembly input binding")
			e.Bindings = append(e.Bindings, ast.AsmBinding{Name: name, Value: value})
			continue
		}
		instruction := ast.AsmInstruction{Mnemonic: name}
		if p.is(lexer.Ident, "") {
			instruction.Operands = append(instruction.Operands, p.ident("assembly operand"))
			for p.is(lexer.Comma, "") {
				p.next()
				instruction.Operands = append(instruction.Operands, p.ident("assembly operand"))
			}
		}
		p.expect(lexer.Semicolon, "';' after assembly instruction")
		e.Instructions = append(e.Instructions, instruction)
	}
	e.Close = p.next().Span
	e.Span = span(start.Span, e.Close)
	return e
}
