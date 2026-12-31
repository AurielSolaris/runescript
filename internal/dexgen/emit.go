// Package dexgen emits standalone DEX 035 from a restricted subset of verified IR.
package dexgen

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/AurielSolaris/runescript/internal/diagnostics"
	"github.com/AurielSolaris/runescript/internal/ir"
	"github.com/AurielSolaris/runescript/internal/types"
)

const (
	programClass = "Lrunescript/generated/Program;"
	maxArgs      = 5  // argument words in invoke-static format 35c
	registers    = 16 // all registers fit in the first instruction forms
)

type method struct {
	name     string
	params   int
	outgoing int
	code     []uint16
}

func Emit(p *ir.Program) ([]byte, error) {
	if err := ir.Verify(p); err != nil {
		return nil, err
	}
	if len(p.Funcs) > 1<<16 {
		return nil, unsupported(p.EntrySite, "more than 65,536 functions")
	}

	// This slice admits only top-level methods. Nonnull integer arguments
	// enter through compiled callers, since only the zero-argument main is
	// public, and no supported value-producing node creates a null.
	names := make(map[*ir.Func]string, len(p.Funcs))
	functions := slices.Clone(p.Funcs)
	for i, f := range functions {
		if f == p.Entry {
			names[f] = "main"
		} else {
			names[f] = fmt.Sprintf("rune$%05d", i)
		}
	}
	slices.SortFunc(functions, func(a, b *ir.Func) int {
		return strings.Compare(names[a], names[b])
	})
	ids := make(map[*ir.Func]uint16, len(functions))
	for i, f := range functions {
		ids[f] = uint16(i)
	}
	methods := make([]method, len(functions))
	for i, f := range functions {
		if f.Pkg == "" || len(f.CBodies) != 0 || len(f.Params) > maxArgs || !intType(f.Type.Result) {
			return nil, unsupported(f.Span, "function %q must be a top-level int function with at most %d parameters", f.Name, maxArgs)
		}
		for _, param := range f.Params {
			if !intType(param.Type) {
				return nil, unsupported(f.Span, "parameter %q of %q must have type int", param.Name, f.Name)
			}
		}
		if f.FrameSlots != len(f.Params) {
			return nil, unsupported(f.Span, "local variables in %q", f.Name)
		}
		c := compiler{ids: ids, spans: p.Spans, site: f.Span, params: len(f.Params)}
		returns, err := c.statement(f.Body)
		if err != nil {
			return nil, err
		}
		if !returns {
			return nil, unsupported(f.Span, "a path in %q falls through without returning", f.Name)
		}
		methods[i] = method{name: names[f], params: c.params, outgoing: c.outgoing, code: c.code}
	}
	return writeFile(methods)
}

func intType(t *types.Type) bool {
	return types.Identical(t, types.Int) || types.Identical(t, types.Int32)
}

func unsupported(site ir.Span, format string, args ...any) error {
	return diagnostics.New(diagnostics.TargetDEX, site, "DEX target does not support "+format, args...)
}

type compiler struct {
	ids      map[*ir.Func]uint16
	spans    map[ir.Stmt]ir.Span
	site     ir.Span
	params   int
	next     uint16
	outgoing int
	code     []uint16
}

func (c *compiler) statement(s ir.Stmt) (returns bool, err error) {
	previous := c.site
	if span, ok := c.spans[s]; ok {
		c.site = span
	}
	defer func() { c.site = previous }()
	c.next = 0 // expression temporaries never live past a statement
	switch s := s.(type) {
	case *ir.Block:
		for _, child := range s.Stmts {
			returns, err = c.statement(child)
			if err != nil || returns {
				return returns, err
			}
		}
		return false, nil
	case *ir.Return:
		reg, err := c.value(s.Value)
		if err != nil {
			return false, err
		}
		c.code = append(c.code, 0x0f|reg<<8) // return vAA
		return true, nil
	case *ir.If:
		return c.branch(s)
	default:
		return false, unsupported(c.site, "statement %T", s)
	}
}

func (c *compiler) branch(s *ir.If) (bool, error) {
	falsePC, err := c.branchWhenFalse(s.Cond)
	if err != nil {
		return false, err
	}
	thenReturns, err := c.statement(s.Then)
	if err != nil {
		return false, err
	}
	if s.Else == nil {
		return false, c.patchConditional(falsePC)
	}
	var skipElse int
	if !thenReturns {
		skipElse = len(c.code)
		c.code = append(c.code, 0x2a, 0, 0) // goto/32
	}
	if err := c.patchConditional(falsePC); err != nil {
		return false, err
	}
	elseReturns, err := c.statement(s.Else)
	if err != nil {
		return false, err
	}
	if !thenReturns {
		offset := len(c.code) - skipElse
		if offset > math.MaxInt32 {
			return false, unsupported(c.site, "branch span overflows goto/32")
		}
		c.code[skipElse+1] = uint16(offset)
		c.code[skipElse+2] = uint16(offset >> 16)
	}
	return thenReturns && elseReturns, nil
}

func (c *compiler) patchConditional(pc int) error {
	offset := len(c.code) - pc
	if offset > math.MaxInt16 {
		return unsupported(c.site, "conditional branch span exceeds 32,767 code units")
	}
	c.code[pc+1] = uint16(offset)
	return nil
}

func (c *compiler) branchWhenFalse(cond ir.Expr) (int, error) {
	switch cond := cond.(type) {
	case *ir.BoolConst:
		bits := int64(0)
		if cond.Value {
			bits = 1
		}
		reg, err := c.constant(bits)
		if err != nil {
			return 0, err
		}
		pc := len(c.code)
		c.code = append(c.code, 0x38|reg<<8, 0) // if-eqz
		return pc, nil
	case *ir.Compare:
		a, err := c.value(cond.X)
		if err != nil {
			return 0, err
		}
		b, err := c.value(cond.Y)
		if err != nil {
			return 0, err
		}
		var op uint16
		switch cond.Op {
		case ir.OpEqual:
			op = 0x33 // if-ne
		case ir.OpNotEqual:
			op = 0x32 // if-eq
		case ir.OpLess:
			op = 0x35 // if-ge
		case ir.OpLessEqual:
			op = 0x36 // if-gt
		case ir.OpGreater:
			op = 0x37 // if-le
		case ir.OpGreaterEqual:
			op = 0x34 // if-lt
		default:
			return 0, unsupported(c.site, "comparison %s", cond.Op)
		}
		pc := len(c.code)
		c.code = append(c.code, op|a<<8|b<<12, 0)
		return pc, nil
	default:
		return 0, unsupported(c.site, "condition %T", cond)
	}
}

func (c *compiler) temporary() (uint16, error) {
	if int(c.next) >= registers-c.params {
		return 0, unsupported(c.site, "expression exceeds the available DEX scratch registers")
	}
	reg := c.next
	c.next++
	return reg, nil
}

func (c *compiler) constant(n int64) (uint16, error) {
	reg, err := c.temporary()
	if err != nil {
		return 0, err
	}
	c.code = append(c.code, 0x14|reg<<8, uint16(n), uint16(n>>16)) // const vAA, #+BBBBBBBB
	return reg, nil
}

func (c *compiler) value(expr ir.Expr) (uint16, error) {
	if expr == nil || !intType(expr.Type()) {
		return 0, unsupported(c.site, "only int values in return expressions, comparisons, and call arguments")
	}
	switch expr := expr.(type) {
	case *ir.IntConst:
		return c.constant(expr.Value)
	case *ir.Load:
		if expr.Var.Param {
			return uint16(registers - c.params + expr.Var.Slot), nil
		}
	case *ir.RequireValue:
		// value accepts only expressions that always produce present ints.
		return c.value(expr.X)
	case *ir.CallFunc:
		return c.call(expr)
	}
	return 0, unsupported(c.site, "integer expression %T", expr)
}

func (c *compiler) call(call *ir.CallFunc) (uint16, error) {
	idx, ok := c.ids[call.Func]
	if !ok || len(call.Args) > maxArgs {
		return 0, unsupported(call.Site, "call to %q", call.Func.Name)
	}
	var args [maxArgs]uint16
	for i, arg := range call.Args {
		reg, err := c.value(arg)
		if err != nil {
			return 0, err
		}
		args[i] = reg
	}
	c.outgoing = max(c.outgoing, len(call.Args))
	result, err := c.temporary()
	if err != nil {
		return 0, err
	}
	c.code = append(c.code,
		0x71|uint16(len(call.Args))<<12|args[4]<<8, // invoke-static 35c
		idx, args[0]|args[1]<<4|args[2]<<8|args[3]<<12,
		0x0a|result<<8, // move-result must follow the invoke
	)
	return result, nil
}
