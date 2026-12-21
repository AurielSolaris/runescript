package abi

import (
	"github.com/AurielSolaris/runescript/internal/ir"
	"github.com/AurielSolaris/runescript/internal/types"
)

// ArraySort builds private RuneScript procedures for stable merge sort.
// Keeping comparator calls on the RuneScript stack preserves error
// handling, GC roots, and the comparison order of the VM and JS runtime.
func ArraySort(e *ir.ArrayCall) *ir.CallFunc {
	array, site := e.X.Type(), e.Site
	params := []*types.Type{array}
	mergeParams := []*types.Type{array, array, types.Int, types.Int}
	if len(e.Args) != 0 {
		params = append(params, e.Args[0].Type())
		mergeParams = append(mergeParams, e.Args[0].Type())
	}

	load := func(v *ir.Var) ir.Expr { return &ir.Load{Var: v} }
	number := func(n int64) ir.Expr { return &ir.IntConst{T: types.Int, Value: n} }
	arith := func(op ir.Operator, x, y ir.Expr) ir.Expr {
		return &ir.Arith{Op: op, T: types.Int, X: x, Y: y, Site: site}
	}
	less := func(x, y ir.Expr) ir.Expr { return &ir.Compare{Op: ir.OpLess, X: x, Y: y} }
	block := func(stmts ...ir.Stmt) *ir.Block { return &ir.Block{Stmts: stmts} }
	read := func(a, i ir.Expr) ir.Expr { return &ir.Index{X: a, I: i, Site: site} }
	write := func(a, i, value ir.Expr) ir.Stmt {
		return &ir.IndexSet{X: a, I: i, Value: value, Site: site}
	}
	inc := func(i *ir.Var) ir.Stmt {
		return &ir.Assign{Var: i, Value: arith(ir.OpAdd, load(i), number(1))}
	}

	merge := &ir.Func{Name: "$arrayMergeSort", Type: types.NewFunc(mergeParams, types.VoidT), Span: site}
	a := sortVar(merge, "work", array, true)
	tmp := sortVar(merge, "scratch", array, true)
	lo := sortVar(merge, "start", types.Int, true)
	hi := sortVar(merge, "end", types.Int, true)
	var fn *ir.Var
	if len(e.Args) != 0 {
		fn = sortVar(merge, "less", e.Args[0].Type(), true)
	}
	mid := sortVar(merge, "midpoint", types.Int, false)
	i := sortVar(merge, "left", types.Int, false)
	j := sortVar(merge, "right", types.Int, false)
	k := sortVar(merge, "output", types.Int, false)
	size := arith(ir.OpSub, load(hi), load(lo))

	call := func(start, end *ir.Var) ir.Stmt {
		args := []ir.Expr{load(a), load(tmp), load(start), load(end)}
		if fn != nil {
			args = append(args, load(fn))
		}
		return &ir.Eval{X: &ir.CallFunc{Func: merge, Args: args, Site: site}}
	}
	require := func(x ir.Expr) ir.Expr { return &ir.RequireValue{X: x, Site: site} }
	left, right := read(load(a), load(i)), read(load(a), load(j))
	var compare ir.Expr
	if fn != nil {
		compare = require(&ir.CallValue{Callee: require(load(fn)), Args: []ir.Expr{right, left}, Site: site})
	} else {
		compare = less(require(right), require(left))
	}
	move := func(from *ir.Var, value ir.Expr) *ir.Block {
		return block(write(load(tmp), load(k), value), inc(from))
	}
	copyRest := func(from, end *ir.Var) ir.Stmt {
		return &ir.While{Cond: less(load(from), load(end)),
			Body: block(write(load(tmp), load(k), read(load(a), load(from))), inc(from), inc(k))}
	}
	merge.Body = block(
		&ir.If{Cond: less(size, number(2)), Then: block(&ir.Return{})},
		&ir.Decl{Var: mid, Init: arith(ir.OpAdd, load(lo), arith(ir.OpDiv, size, number(2)))},
		call(lo, mid), call(mid, hi),
		&ir.Decl{Var: i, Init: load(lo)}, &ir.Decl{Var: j, Init: load(mid)}, &ir.Decl{Var: k, Init: load(lo)},
		&ir.While{Cond: &ir.Logic{Op: ir.OpAnd, X: less(load(i), load(mid)), Y: less(load(j), load(hi))},
			Body: block(&ir.If{Cond: compare, Then: move(j, right), Else: move(i, left)}, inc(k))},
		copyRest(i, mid), copyRest(j, hi),
		&ir.Assign{Var: k, Value: load(lo)},
		&ir.While{Cond: less(load(k), load(hi)), Body: block(
			write(load(a), load(k), read(load(tmp), load(k))), inc(k))},
	)

	sort := &ir.Func{Name: "$arraySort", Type: types.NewFunc(params, types.VoidT), Span: site}
	target := sortVar(sort, "target", array, true)
	var comparator *ir.Var
	if fn != nil {
		comparator = sortVar(sort, "less", fn.Type, true)
	}
	work := sortVar(sort, "work", array, false)
	scratch := sortVar(sort, "scratch", array, false)
	length := sortVar(sort, "length", types.Int, false)
	slice := func(v *ir.Var) ir.Expr {
		return &ir.ArrayCall{Method: "slice", X: load(v), Args: []ir.Expr{number(0), load(length)}, Site: site}
	}
	args := []ir.Expr{load(work), load(scratch), number(0), load(length)}
	if comparator != nil {
		args = append(args, load(comparator))
	}
	sort.Body = block(
		&ir.Decl{Var: length, Init: &ir.ArrayLen{X: load(target)}},
		&ir.Decl{Var: work, Init: slice(target)},
		&ir.Decl{Var: scratch, Init: slice(work)},
		&ir.Eval{X: &ir.CallFunc{Func: merge, Args: args, Site: site}},
		&ir.Eval{X: &ir.ArrayCall{Method: "$replace", X: load(target), Args: []ir.Expr{load(work)}, Site: site}},
	)
	return &ir.CallFunc{Func: sort, Args: append([]ir.Expr{e.X}, e.Args...), Site: site}
}

func sortVar(f *ir.Func, name string, t *types.Type, param bool) *ir.Var {
	v := &ir.Var{Name: name, Type: t, Param: param, Slot: f.FrameSlots}
	f.FrameSlots++
	if param {
		f.Params = append(f.Params, v)
	}
	return v
}
