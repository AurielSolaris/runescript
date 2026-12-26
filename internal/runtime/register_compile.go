package runtime

import (
	"github.com/AurielSolaris/runescript/internal/inlineasm"
	"github.com/AurielSolaris/runescript/internal/ir"
	"github.com/AurielSolaris/runescript/internal/types"
)

type registerCompiler struct {
	registerCode
	ok   bool
	loop *registerLoop
}

type registerLoop struct {
	breaks, continues []int
}

// compileRegisters lowers a verified scalar function, or returns nil so the
// whole function can use the closure engine. Direct callees are selected
// independently at runtime.
func compileRegisters(fn *ir.Func) *registerCode {
	if !registerSignature(fn.Type) {
		return nil
	}
	c := registerCompiler{ok: true}
	c.types = make([]*types.Type, fn.FrameSlots)
	for _, p := range fn.Params {
		c.types[p.Slot] = p.Type
	}
	c.stmt(fn.Body)
	if !c.ok {
		return nil
	}
	// Void functions may fall through, as may an unreachable exit.
	c.emit(regInstruction{op: regReturn, x: -1})
	return &c.registerCode
}

func registerType(t *types.Type) bool {
	switch t.Kind {
	case types.Signed, types.Unsigned, types.Bool, types.Float, types.Char:
		return true
	default:
		return false
	}
}

func registerSignature(t *types.Type) bool {
	if t.Result.Kind != types.Void && !registerType(t.Result) {
		return false
	}
	for _, p := range t.Params {
		if !registerType(p) {
			return false
		}
	}
	return true
}

func (c *registerCompiler) emit(i regInstruction) int {
	pc := len(c.ops)
	c.ops = append(c.ops, i)
	return pc
}

func (c *registerCompiler) store(v *ir.Var, e ir.Expr) {
	if !registerType(v.Type) {
		c.ok = false
		return
	}
	c.types[v.Slot] = v.Type
	x := c.expr(e)
	c.emit(regInstruction{op: regCopy, dst: v.Slot, x: x})
}

func (c *registerCompiler) stmt(s ir.Stmt) {
	if !c.ok {
		return
	}
	switch s := s.(type) {
	case nil, *ir.FuncStmt:
	case *ir.Block:
		for _, child := range s.Stmts {
			c.stmt(child)
		}
	case *ir.Decl:
		c.store(s.Var, s.Init)
	case *ir.Assign:
		c.store(s.Var, s.Value)
	case *ir.Eval:
		c.expr(s.X)
	case *ir.Return:
		x := -1
		if s.Value != nil {
			x = c.expr(s.Value)
		}
		c.emit(regInstruction{op: regReturn, x: x})
	case *ir.If:
		x := c.expr(s.Cond)
		otherwise := c.emit(regInstruction{op: regJumpFalse, x: x})
		c.stmt(s.Then)
		if s.Else != nil {
			done := c.emit(regInstruction{op: regJump})
			c.ops[otherwise].dst = len(c.ops)
			c.stmt(s.Else)
			c.ops[done].dst = len(c.ops)
		} else {
			c.ops[otherwise].dst = len(c.ops)
		}
	case *ir.While:
		c.compileLoop(s.Cond, s.Body, nil)
	case *ir.For:
		c.stmt(s.Init)
		c.compileLoop(s.Cond, s.Body, s.Post)
	case *ir.Break:
		c.loop.breaks = append(c.loop.breaks, c.emit(regInstruction{op: regJump}))
	case *ir.Continue:
		c.loop.continues = append(c.loop.continues, c.emit(regInstruction{op: regJump}))
	default:
		c.ok = false
	}
}

func (c *registerCompiler) compileLoop(cond ir.Expr, body *ir.Block, post ir.Stmt) {
	outer := c.loop
	loop := &registerLoop{}
	c.loop = loop
	head := len(c.ops)
	if cond != nil {
		x := c.expr(cond)
		loop.breaks = append(loop.breaks, c.emit(regInstruction{op: regJumpFalse, x: x}))
	}
	c.stmt(body)
	for _, pc := range loop.continues {
		c.ops[pc].dst = len(c.ops)
	}
	c.stmt(post)
	c.emit(regInstruction{op: regJump, dst: head})
	for _, pc := range loop.breaks {
		c.ops[pc].dst = len(c.ops)
	}
	c.loop = outer
}

func (c *registerCompiler) expr(e ir.Expr) int {
	t := e.Type()
	if !c.ok || (t.Kind != types.Void && !registerType(t)) {
		c.ok = false
		return -1
	}
	switch e := e.(type) {
	case *ir.Load:
		return e.Var.Slot
	case *ir.RequireValue:
		x := c.expr(e.X)
		c.emit(regInstruction{op: regRequire, x: x, expr: e})
		return x
	}
	dst := -1
	if t.Kind != types.Void {
		dst = len(c.types)
		c.types = append(c.types, t)
	}
	i := regInstruction{dst: dst}
	switch e := e.(type) {
	case *ir.IntConst:
		i.op, i.literal = regLiteral, scalar{bits: e.Value}
	case *ir.FloatConst:
		i.op, i.literal = regLiteral, packScalar(Value{Kind: types.Float, F: e.Value})
	case *ir.BoolConst:
		i.op, i.literal = regLiteral, packScalar(boolean(e.Value))
	case *ir.CharConst:
		i.op, i.literal = regLiteral, scalar{bits: int64(e.Value)}
	case *ir.Null:
		i.op, i.literal = regLiteral, scalar{null: true}
	case *ir.InlineAsm:
		panic(inlineasm.Unsupported(e.Site, "the Go VM", e.Arch))
	case *ir.Arith:
		i.x, i.y, i.expr = c.expr(e.X), c.expr(e.Y), e
		switch {
		case t.Kind == types.Float:
			i.op = regFloatArith
		case t.Bits == 0:
			i.op = regGenericArith
		default:
			i.op = regIntegerArith
		}
	case *ir.Neg:
		i.op, i.x = regNeg, c.expr(e.X)
	case *ir.Compare:
		i.op, i.x, i.y, i.expr = regCompare, c.expr(e.X), c.expr(e.Y), e
	case *ir.Convert:
		i.op, i.x, i.expr = regConvert, c.expr(e.X), e
	case *ir.IsNull:
		i.op, i.x = regIsNull, c.expr(e.X)
	case *ir.Not:
		i.op, i.x = regNot, c.expr(e.X)
	case *ir.Logic:
		x := c.expr(e.X)
		c.emit(regInstruction{op: regCopy, dst: dst, x: x})
		op := regJumpFalse
		if e.Op == ir.OpOr {
			op = regJumpTrue
		}
		skip := c.emit(regInstruction{op: op, x: dst})
		y := c.expr(e.Y)
		c.emit(regInstruction{op: regCopy, dst: dst, x: y})
		c.ops[skip].dst = len(c.ops)
		return dst
	case *ir.CallFunc:
		if !registerSignature(e.Func.Type) {
			c.ok = false
			return -1
		}
		args := make([]int, 0, len(e.Args))
		for _, a := range e.Args {
			args = append(args, c.expr(a))
		}
		i.op, i.x = regCall, len(c.calls)
		c.calls = append(c.calls, regCallSite{fn: e.Func, args: args, site: e.Site})
	default:
		c.ok = false
		return -1
	}
	c.emit(i)
	return dst
}
