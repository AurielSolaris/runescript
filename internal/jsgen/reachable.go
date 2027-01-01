package jsgen

import "github.com/AurielSolaris/runescript/internal/ir"

type reachability struct {
	funcs   map[*ir.Func]bool
	externs map[*ir.Extern]bool
	pending []*ir.Func
	async   *ir.CallNative
	browser bool
}

// reachable walks the verified IR from this module's entry. Named function
// declarations have no effects. A function reference, including a callback
// passed to opaque code, makes its body reachable even without a direct call.
func reachable(entry *ir.Func) reachability {
	r := reachability{funcs: make(map[*ir.Func]bool), externs: make(map[*ir.Extern]bool)}
	r.function(entry)
	for i := 0; i < len(r.pending); i++ {
		ir.Walk(r.pending[i].Body, r.visit)
	}
	return r
}

func (r *reachability) function(f *ir.Func) {
	if !r.funcs[f] {
		r.funcs[f] = true
		r.pending = append(r.pending, f)
	}
}

func (r *reachability) visit(node any) ir.WalkAction {
	switch n := node.(type) {
	case *ir.CallFunc:
		r.function(n.Func)
	case *ir.StaticGet:
		r.function(n.Init)
	case *ir.StaticSet:
		r.function(n.Init)
	case *ir.BoundMethod:
		r.function(n.Func)
	case *ir.FuncRef:
		r.function(n.Func)
	case *ir.Lambda:
		r.function(n.Func)
	case *ir.CallExtern:
		r.externs[n.Extern] = true
	case *ir.CallNative:
		if n.Func.Package == "async" && r.async == nil {
			r.async = n
		}
	case *ir.Template, *ir.RenderApp, *ir.BrowserCall:
		r.browser = true
	}
	return ir.WalkChildren
}
