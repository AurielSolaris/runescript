package jsgen

import (
	"fmt"

	"github.com/AurielSolaris/runescript/internal/diagnostics"
	"github.com/AurielSolaris/runescript/internal/ir"
	"github.com/AurielSolaris/runescript/internal/types"
)

type asyncRef struct {
	fn  *ir.Func
	typ *types.Type
}

type asyncPlan struct {
	functions map[*ir.Func]bool
	refs      []asyncRef
}

func asyncTarget(live reachability, opts Options) (*asyncPlan, *diagnostics.Diagnostic) {
	if live.async == nil {
		return nil, nil
	}
	if opts.BrowserEntry || opts.BrowserOnly || live.browser {
		return nil, diagnostics.New(diagnostics.TargetNoJavaScript, live.async.Site,
			"std:async is only available on Node.js for the JavaScript target").WithHelp("build a standalone Node.js module with --target js")
	}
	plan := &asyncPlan{functions: make(map[*ir.Func]bool)}
	for _, fn := range live.pending {
		ir.Walk(fn.Body, func(node any) ir.WalkAction {
			switch n := node.(type) {
			case *ir.FuncRef:
				plan.refs = append(plan.refs, asyncRef{n.Func, n.Type()})
			case *ir.Lambda:
				plan.refs = append(plan.refs, asyncRef{n.Func, n.Type()})
			case *ir.BoundMethod:
				plan.refs = append(plan.refs, asyncRef{n.Func, n.Type()})
			}
			return ir.WalkChildren
		})
	}
	// Propagate suspension through direct and indirect calls until both the
	// call graph and the set of suspendable function values stabilize.
	for changed := true; changed; {
		changed = false
		for _, fn := range live.pending {
			if !plan.functions[fn] && plan.suspends(fn.Body) {
				plan.functions[fn] = true
				changed = true
			}
		}
	}
	return plan, nil
}

func (p *asyncPlan) valueSuspends(e ir.Expr) bool {
	switch n := e.(type) {
	case *ir.RequireValue:
		return p.valueSuspends(n.X)
	case *ir.FuncRef:
		return p.functions[n.Func]
	case *ir.Lambda:
		return p.functions[n.Func]
	case *ir.BoundMethod:
		return p.functions[n.Func]
	case *ir.Null:
		return false
	}
	for _, ref := range p.refs {
		if p.functions[ref.fn] && types.Identical(e.Type(), ref.typ) {
			return true
		}
	}
	return false
}

func (p *asyncPlan) suspends(root any) bool {
	return !ir.Walk(root, func(node any) ir.WalkAction {
		var waits bool
		switch n := node.(type) {
		case *ir.CallFunc:
			waits = p.functions[n.Func]
		case *ir.CallValue:
			waits = p.valueSuspends(n.Callee)
		case *ir.StaticGet:
			waits = p.functions[n.Init]
		case *ir.StaticSet:
			waits = p.functions[n.Init]
		case *ir.CallNative:
			waits = n.Func.Package == "async" && n.Func.Name == "await"
		}
		if waits {
			return ir.WalkStop
		}
		return ir.WalkChildren
	})
}

func (g *gen) asyncPrefix(fn *ir.Func) string {
	if g.async != nil && g.async.functions[fn] {
		return "async "
	}
	return ""
}

func withAwait(call string, wait bool) string {
	if wait {
		return "(await " + call + ")"
	}
	return call
}

func (g *gen) awaitResult(call string, wait bool) string {
	if wait {
		return "(await " + g.use("awaitResult") + "(" + call + ")).value"
	}
	return call
}

func (g *gen) asyncCall(e *ir.CallNative) string {
	site := g.site(e.Site)
	name := quote(e.Pkg + "." + e.Func.Name)
	switch e.Func.Name {
	case "spawn", "after":
		delay, callback := "0", e.Args[len(e.Args)-1]
		if e.Func.Name == "after" {
			delay = g.expr(e.Args[0], precAssign)
		}
		return fmt.Sprintf("%s(%s, %s, %d, %s)", g.use("scheduleTask"), delay, g.expr(callback, precAssign), site, name)
	case "await":
		return withAwait(fmt.Sprintf("%s(%s, %d, %s)", g.use("awaitTask"), g.expr(e.Args[0], precAssign), site, name), true)
	}
	panic("jsgen: unknown std:async function " + e.Func.Name)
}

func (g *gen) checkSyncCallback(e ir.Expr, site ir.Span) {
	if g.async != nil && e.Type().Kind == types.Func && g.async.valueSuspends(e) {
		g.diags = append(g.diags, diagnostics.New(diagnostics.TargetNoJavaScript, site,
			"this standard-library callback must return synchronously on Node.js"))
	}
}
