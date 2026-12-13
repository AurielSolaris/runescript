package asmgen

import "github.com/AurielSolaris/runescript/internal/ir"

func (g *generator) block(block *ir.Block) {
	freshSlot := -1
	for i, stmt := range block.Stmts {
		if g.err != nil {
			return
		}
		assign, ok := stmt.(*ir.Assign)
		if !ok {
			freshSlot = -1
			g.stmt(stmt)
			continue
		}
		update, ok := assign.Value.(*ir.WithField)
		slot := assign.Var.Slot
		if !ok || !loadsSlot(update.X, slot) {
			freshSlot = -1
			g.stmt(stmt)
			continue
		}

		// A local initialized immediately before the update can keep its old
		// representation if no code observes the replacement. Still evaluate
		// the receiver and value so their faults and effects are preserved.
		if i > 0 {
			if decl, ok := block.Stmts[i-1].(*ir.Decl); ok && decl.Var.Slot == slot &&
				(structUses{slot: slot, excludedField: update.Index}).stmt(g.fn.Body, assign) {
				g.expr(update.X)
				g.expr(update.Value)
				freshSlot = -1
				continue
			}
		}

		// A copy made by the immediately preceding assignment belongs only to
		// this slot. The value can read its fields, but must not expose the
		// struct itself before it is updated.
		if freshSlot == slot && (structUses{slot: slot, excludedField: -1}).expr(update.Value) {
			g.structWith(update, true)
		} else {
			g.stmt(stmt)
		}
		freshSlot = slot
	}
}

func loadsSlot(e ir.Expr, slot int) bool {
	if required, ok := e.(*ir.RequireValue); ok {
		e = required.X
	}
	load, ok := e.(*ir.Load)
	return ok && load.Var.Slot == slot
}

// structUses accepts only projections of the given frame slot. For a dead
// update, it also rejects reads of the field being changed.
type structUses struct {
	slot          int
	excludedField int
}

func (u structUses) expressions(exprs ...ir.Expr) bool {
	for _, e := range exprs {
		if !u.expr(e) {
			return false
		}
	}
	return true
}

func (u structUses) expr(e ir.Expr) bool {
	switch e := e.(type) {
	case nil, *ir.IntConst, *ir.FloatConst, *ir.BoolConst, *ir.StringConst, *ir.Null, *ir.FuncRef, *ir.Lambda:
		return true
	case *ir.Load:
		return e.Var.Slot != u.slot
	case *ir.GetField:
		if loadsSlot(e.X, u.slot) {
			return e.Index != u.excludedField
		}
		return u.expr(e.X)
	case *ir.RequireValue:
		return u.expr(e.X)
	case *ir.IsNull:
		return u.expr(e.X)
	case *ir.Not:
		return u.expr(e.X)
	case *ir.Neg:
		return u.expr(e.X)
	case *ir.Convert:
		return u.expr(e.X)
	case *ir.FloatTest:
		return u.expr(e.X)
	case *ir.Field:
		return u.expr(e.X)
	case *ir.ArrayLen:
		return u.expr(e.X)
	case *ir.Arith:
		return u.expressions(e.X, e.Y)
	case *ir.Compare:
		return u.expressions(e.X, e.Y)
	case *ir.Logic:
		return u.expressions(e.X, e.Y)
	case *ir.Index:
		return u.expressions(e.X, e.I)
	case *ir.WithField:
		return u.expressions(e.X, e.Value)
	case *ir.ArrayPush:
		return u.expressions(e.X, e.V)
	case *ir.StructLit:
		for _, field := range e.Inits {
			if !u.expr(field.Value) {
				return false
			}
		}
		return true
	case *ir.ArrayLit:
		return u.expressions(e.Elems...)
	case *ir.Concat:
		return u.expressions(e.Parts...)
	case *ir.CallFunc:
		return u.expressions(e.Args...)
	case *ir.CallValue:
		return u.expr(e.Callee) && u.expressions(e.Args...)
	case *ir.CallNative:
		return u.expressions(e.Args...)
	case *ir.Trace:
		return u.expressions(e.Args...)
	default:
		return false
	}
}

func (u structUses) stmt(s ir.Stmt, skip *ir.Assign) bool {
	if s == skip {
		return true
	}
	switch s := s.(type) {
	case nil, *ir.FuncStmt, *ir.Break, *ir.Continue:
		return true
	case *ir.Block:
		if s != nil {
			for _, child := range s.Stmts {
				if !u.stmt(child, skip) {
					return false
				}
			}
		}
		return true
	case *ir.Decl:
		return u.expr(s.Init)
	case *ir.Assign:
		return s.Var.Slot != u.slot && u.expr(s.Value)
	case *ir.Eval:
		return u.expr(s.X)
	case *ir.IndexSet:
		return u.expressions(s.X, s.I, s.Value)
	case *ir.Return:
		return u.expr(s.Value)
	case *ir.If:
		return u.expr(s.Cond) && u.stmt(s.Then, skip) && u.stmt(s.Else, skip)
	case *ir.While:
		return u.expr(s.Cond) && u.stmt(s.Body, skip)
	case *ir.For:
		return u.stmt(s.Init, skip) && u.expr(s.Cond) && u.stmt(s.Body, skip) && u.stmt(s.Post, skip)
	case *ir.Try:
		for _, c := range s.Catches {
			if !u.stmt(c.Body, skip) {
				return false
			}
		}
		return u.stmt(s.Body, skip) && u.stmt(s.Finally, skip)
	default:
		return false
	}
}
