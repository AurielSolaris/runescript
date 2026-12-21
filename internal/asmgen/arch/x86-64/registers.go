package x64

import (
	"sort"

	"github.com/AurielSolaris/runescript/internal/ir"
	"github.com/AurielSolaris/runescript/internal/types"
)

// R12-R15 survive libc calls. RuneScript callees save the registers they
// use. Functions containing handlers save all four and keep locals in
// their frame because a throw can bypass intervening callee epilogues.
type registerPlan struct {
	locals map[*ir.Var]string
	saved  int
	bounds map[*ir.Block]ir.Expr
	active ir.Expr
}

func planRegisters(f *ir.Func) registerPlan {
	var plan registerPlan
	scores := make(map[*ir.Var]int)
	safe := ir.Walk(f.Body, func(node any) ir.WalkAction {
		switch n := node.(type) {
		case *ir.Try, *ir.StaticGet, *ir.StaticSet:
			return ir.WalkStop
		case *ir.Load:
			if types.IsInteger(n.Var.Type) {
				scores[n.Var]++
			}
		case *ir.For:
			plan.considerBound(n.Cond, n.Body, n.Post)
		case *ir.While:
			plan.considerBound(n.Cond, n.Body, nil)
		}
		return ir.WalkChildren
	})
	if !safe {
		return registerPlan{saved: 4}
	}
	// Reward repeated uses in loops, including an extra bonus per nesting level.
	ir.Walk(f.Body, func(node any) ir.WalkAction {
		var loop ir.Stmt
		switch n := node.(type) {
		case *ir.For:
			loop = n
		case *ir.While:
			loop = n
		default:
			return ir.WalkChildren
		}
		ir.Walk(loop, func(child any) ir.WalkAction {
			if load, ok := child.(*ir.Load); ok && types.IsInteger(load.Var.Type) {
				scores[load.Var] += 8
			}
			return ir.WalkChildren
		})
		return ir.WalkChildren
	})
	var vars []*ir.Var
	for v, score := range scores {
		if score >= 3 {
			vars = append(vars, v)
		}
	}
	sort.Slice(vars, func(i, j int) bool {
		a, b := vars[i], vars[j]
		if scores[a] != scores[b] {
			return scores[a] > scores[b]
		}
		return a.Slot < b.Slot
	})
	regs := []string{"r12", "r13", "r14", "r15"}
	if len(plan.bounds) > 0 {
		regs = regs[:3]
	}
	plan.locals = make(map[*ir.Var]string)
	for i, v := range vars[:min(len(regs), len(vars))] {
		plan.locals[v] = regs[i]
		plan.saved++
	}
	if len(plan.bounds) > 0 {
		plan.saved = 4
	}
	return plan
}

// Only cache an expression that is always evaluated at the first loop
// test, preceded solely by a nonthrowing integer load or constant. Never
// speculate work from the body or from a short-circuited expression.
func (p *registerPlan) considerBound(cond ir.Expr, body *ir.Block, post ir.Stmt) {
	cmp, ok := cond.(*ir.Compare)
	if !ok || !types.IsInteger(cmp.X.Type()) || !simpleOperand(cmp.X) {
		return
	}
	var array bool
	switch v := cmp.Y.(type) {
	case *ir.ArrayLen:
		array = true
	case *ir.CallNative:
		if v.Func.Package != "string" || v.Func.Name != "len" {
			return
		}
	case *ir.Arith:
		if !simpleOperand(v.X) || !simpleOperand(v.Y) {
			return
		}
	default:
		return
	}
	reads := map[int]bool{}
	if !ir.Walk(cmp.Y, func(node any) ir.WalkAction {
		if node == cmp.Y {
			return ir.WalkChildren
		}
		switch v := node.(type) {
		case *ir.Load:
			reads[v.Var.Slot] = true
		case *ir.RequireValue, *ir.IntConst:
		default:
			return ir.WalkStop
		}
		return ir.WalkChildren
	}) {
		return
	}
	unchanged := func(node any) ir.WalkAction {
		switch v := node.(type) {
		case *ir.Assign:
			if reads[v.Var.Slot] {
				return ir.WalkStop
			}
		case *ir.ArrayPush, *ir.ArrayPop, *ir.ArrayCall, *ir.CallFunc, *ir.CallValue, *ir.CallNative, *ir.CallExtern, *ir.StaticGet, *ir.StaticSet:
			if array {
				return ir.WalkStop
			}
		}
		return ir.WalkChildren
	}
	if ir.Walk(body, unchanged) && ir.Walk(post, unchanged) {
		if p.bounds == nil {
			p.bounds = make(map[*ir.Block]ir.Expr)
		}
		p.bounds[body] = cmp.Y
	}
}
