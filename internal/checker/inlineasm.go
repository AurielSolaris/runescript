package checker

import (
	"slices"

	"github.com/AurielSolaris/runescript/internal/ast"
	"github.com/AurielSolaris/runescript/internal/diagnostics"
	"github.com/AurielSolaris/runescript/internal/inlineasm"
	"github.com/AurielSolaris/runescript/internal/types"
)

func (info *Info) InlineAsmDiagnostics(target string, supported ...inlineasm.Architecture) []*diagnostics.Diagnostic {
	var ds []*diagnostics.Diagnostic
	for e := range info.InlineAsm {
		arch := inlineasm.ParseArchitecture(e.Arch.Name)
		if !slices.Contains(supported, arch) {
			ds = append(ds, inlineasm.Unsupported(e.Arch.Span, target, arch))
		}
	}
	return diagnostics.SortByPosition(ds)
}

func (c *checker) asmExpr(e *ast.AsmExpr) *types.Type {
	switch {
	case c.topFunction != nil && c.topFunction.Name.Name == "main":
		c.errorf(diagnostics.AsmInMain, e.Keyword, "inline assembly cannot appear in 'main'").
			WithHelp("move the block to a top-level helper function and call it from main")
	case c.topFunction == nil || c.asmReturn != e:
		c.errorf(diagnostics.AsmPlacement, e.Keyword, "inline assembly must be returned from a top-level helper").
			WithHelp("return the block directly or wrap it in one explicit cast")
	case inlineasm.ParseArchitecture(e.Arch.Name) == 0:
		c.errorf(diagnostics.AsmArchitecture, e.Arch.Span, "unsupported assembly architecture '%s'", e.Arch.Name).
			WithHelp("use x86 or x86_64")
	default:
		return c.checkAsmBody(e)
	}
	return types.InvalidT
}

func (c *checker) checkAsmBody(e *ast.AsmExpr) *types.Type {
	result := c.resolveType(e.Result)
	switch {
	case result.Kind == types.Invalid:
		return result
	case !inlineasm.ValueType(result):
		c.errorf(diagnostics.AsmResult, e.Result.Span, "unsupported assembly result type '%s'", result).
			WithHelp("declare int32 or uint32")
	case !c.asmCasted && !types.Identical(c.result, result):
		c.errorf(diagnostics.AsmResult, e.Result.Span, "assembly result '%s' does not match function result '%s'", result, c.result).
			WithHelp("match the function result type or convert the block with an explicit cast")
	case len(e.Bindings) < 1 || len(e.Bindings) > 2:
		site := e.Close
		if len(e.Bindings) > 2 {
			site = e.Bindings[2].Name.Span
		}
		c.errorf(diagnostics.AsmInput, site, "inline assembly requires one or two input bindings").
			WithHelp("bind each input with name = {expression}; before the instructions")
	default:
		return c.checkAsmInstructions(e, result)
	}
	return types.InvalidT
}

func (c *checker) checkAsmInstructions(e *ast.AsmExpr, result *types.Type) *types.Type {
	inputs := make(map[string]int, len(e.Bindings))
	for i, b := range e.Bindings {
		_, duplicate := inputs[b.Name.Name]
		if duplicate || b.Name.Name == "out" {
			c.errorf(diagnostics.AsmInput, b.Name.Span, "invalid assembly input name '%s'", b.Name.Name).
				WithHelp("give each input a distinct name other than out")
			return types.InvalidT
		}
		inputs[b.Name.Name] = i
		value := c.expr(b.Value)
		switch {
		case value.typ.Kind == types.Invalid:
			return types.InvalidT
		case value.typ.Kind == types.UntypedInt:
			if !c.convertConst(b.Value, value.konst, result) {
				return types.InvalidT
			}
		case !types.Identical(value.typ, result):
			c.errorf(diagnostics.AsmInput, b.Value.NodeSpan(), "assembly input '%s' has type '%s', expected '%s'", b.Name.Name, value.typ, result).
				WithHelp("pass a value of the exact result type or use an explicit checked conversion")
			return types.InvalidT
		}
	}

	var code []inlineasm.Instruction
	for _, stmt := range e.Instructions {
		op := inlineasm.Opcode(stmt.Mnemonic.Name)
		if op.Arity() == 0 || len(stmt.Operands) != op.Arity() {
			c.errorf(diagnostics.AsmInstruction, stmt.Mnemonic.Span, "unsupported assembly instruction or operand count for '%s'", op).
				WithHelp("use mov, and, or, xor with out and an input, or not and bswap with out")
			return types.InvalidT
		}
		dst := stmt.Operands[0]
		if dst.Name != "out" {
			c.errorf(diagnostics.AsmOperand, dst.Span, "assembly instruction must write to 'out'").
				WithHelp("use out as the destination and named bindings as read-only inputs")
			return types.InvalidT
		}
		index := -1
		if len(stmt.Operands) == 2 {
			src := stmt.Operands[1]
			var ok bool
			index, ok = inputs[src.Name]
			if !ok {
				c.errorf(diagnostics.AsmOperand, src.Span, "undeclared assembly input '%s'", src.Name).
					WithHelp("declare an input with name = {expression}; before the instructions")
				return types.InvalidT
			}
		}
		inst := inlineasm.Instruction{Op: op, Input: index, Site: stmt.Mnemonic.Span}
		if !inst.Valid(len(inputs), len(code) > 0) {
			c.errorf(diagnostics.AsmOutput, dst.Span, "'out' is read before initialization").
				WithHelp("initialize it with mov out, inputName;")
			return types.InvalidT
		}
		code = append(code, inst)
	}
	if len(code) == 0 {
		c.errorf(diagnostics.AsmOutput, e.Close, "assembly block does not initialize 'out'").
			WithHelp("initialize it with mov out, inputName;")
		return types.InvalidT
	}
	c.info.InlineAsm[e] = code
	return result
}
