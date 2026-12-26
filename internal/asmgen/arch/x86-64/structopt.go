package x64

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
				(structUses{slot: slot, excludedField: update.Index}).check(g.fn.Body, assign) {
				g.expr(update.X)
				g.expr(update.Value)
				freshSlot = -1
				continue
			}
		}

		// A copy made by the immediately preceding assignment belongs only to
		// this slot. The value can read its fields, but must not expose the
		// struct itself before it is updated.
		if freshSlot == slot && (structUses{slot: slot, excludedField: -1}).check(update.Value, nil) {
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

func (u structUses) check(root any, skip *ir.Assign) bool {
	return ir.Walk(root, func(node any) ir.WalkAction {
		switch n := node.(type) {
		case *ir.Assign:
			if n == skip {
				return ir.WalkSkip
			}
			if n.Var.Slot == u.slot {
				return ir.WalkStop
			}
		case *ir.Load:
			if n.Var.Slot == u.slot {
				return ir.WalkStop
			}
		case *ir.GetField:
			if loadsSlot(n.X, u.slot) {
				if n.Index == u.excludedField {
					return ir.WalkStop
				}
				return ir.WalkSkip
			}
		// Keep this optimization limited to the previously analyzed
		// subset, even when the shared walker understands more nodes.
		case *ir.ObjectSet, *ir.ConstructorBody, *ir.ConstructorReturn, *ir.Throw,
			*ir.CharConst, *ir.IndexOld, *ir.ObjectGet, *ir.ObjectNew,
			*ir.ArrayPop, *ir.ArrayCall, *ir.NewError, *ir.Bits, *ir.Complement, *ir.Shift,
			*ir.CallExtern, *ir.InlineAsm, *ir.Template, *ir.NewSignal, *ir.SignalGet, *ir.SignalSet, *ir.RenderApp:
			return ir.WalkStop
		}
		return ir.WalkChildren
	})
}
