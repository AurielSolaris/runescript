package jsgen

import (
	"fmt"

	"github.com/AurielSolaris/runescript/internal/ir"
)

type reachability struct {
	funcs   map[*ir.Func]bool
	externs map[*ir.Extern]bool
	pending []*ir.Func
}

// reachable walks the verified IR from this module's entry. Named function
// declarations have no effects. A function reference, including a callback
// passed to opaque code, makes its body reachable even without a direct call.
func reachable(entry *ir.Func) reachability {
	r := reachability{funcs: make(map[*ir.Func]bool), externs: make(map[*ir.Extern]bool)}
	r.function(entry)
	for i := 0; i < len(r.pending); i++ {
		r.block(r.pending[i].Body)
	}
	return r
}

func (r *reachability) function(f *ir.Func) {
	if !r.funcs[f] {
		r.funcs[f] = true
		r.pending = append(r.pending, f)
	}
}

func (r *reachability) block(b *ir.Block) {
	if b != nil {
		for _, s := range b.Stmts {
			r.stmt(s)
		}
	}
}

func (r *reachability) stmt(s ir.Stmt) {
	switch s := s.(type) {
	case nil, *ir.FuncStmt, *ir.ConstructorReturn, *ir.Break, *ir.Continue:
	case *ir.Block:
		r.block(s)
	case *ir.Decl:
		r.expr(s.Init)
	case *ir.Assign:
		r.expr(s.Value)
	case *ir.Eval:
		r.expr(s.X)
	case *ir.IndexSet:
		r.exprs(s.X, s.I, s.Value)
	case *ir.ObjectSet:
		r.exprs(s.X, s.Value)
	case *ir.Return:
		r.expr(s.Value)
	case *ir.ConstructorBody:
		r.block(s.Body)
	case *ir.If:
		r.expr(s.Cond)
		r.block(s.Then)
		r.stmt(s.Else)
	case *ir.While:
		r.expr(s.Cond)
		r.block(s.Body)
	case *ir.For:
		r.stmt(s.Init)
		r.expr(s.Cond)
		r.stmt(s.Post)
		r.block(s.Body)
	case *ir.Throw:
		r.expr(s.X)
	case *ir.Try:
		r.block(s.Body)
		for _, c := range s.Catches {
			r.block(c.Body)
		}
		r.block(s.Finally)
	default:
		panic(fmt.Sprintf("jsgen reachability: unknown statement %T", s))
	}
}

func (r *reachability) exprs(exprs ...ir.Expr) {
	for _, e := range exprs {
		r.expr(e)
	}
}

func (r *reachability) expr(e ir.Expr) {
	switch e := e.(type) {
	case nil, *ir.Null, *ir.IntConst, *ir.FloatConst, *ir.StringConst, *ir.BoolConst, *ir.CharConst, *ir.Load, *ir.IndexOld:
	case *ir.IsNull:
		r.expr(e.X)
	case *ir.RequireValue:
		r.expr(e.X)
	case *ir.StructLit:
		for _, field := range e.Inits {
			r.expr(field.Value)
		}
	case *ir.GetField:
		r.expr(e.X)
	case *ir.ObjectGet:
		r.expr(e.X)
	case *ir.ObjectNew:
		r.exprs(e.Fields...)
	case *ir.WithField:
		r.exprs(e.X, e.Value)
	case *ir.ArrayLit:
		r.exprs(e.Elems...)
	case *ir.Index:
		r.exprs(e.X, e.I)
	case *ir.ArrayLen:
		r.expr(e.X)
	case *ir.ArrayPush:
		r.exprs(e.X, e.V)
	case *ir.ArrayPop:
		r.expr(e.X)
	case *ir.ArrayCall:
		r.expr(e.X)
		r.exprs(e.Args...)
	case *ir.Neg:
		r.expr(e.X)
	case *ir.Convert:
		r.expr(e.X)
	case *ir.NewError:
		r.exprs(e.Message, e.ID)
	case *ir.FloatTest:
		r.expr(e.X)
	case *ir.Field:
		r.expr(e.X)
	case *ir.FuncRef:
		r.function(e.Func)
	case *ir.Lambda:
		r.function(e.Func)
	case *ir.Arith:
		r.exprs(e.X, e.Y)
	case *ir.Bits:
		r.exprs(e.X, e.Y)
	case *ir.Complement:
		r.expr(e.X)
	case *ir.Shift:
		r.exprs(e.X, e.Count)
	case *ir.Concat:
		r.exprs(e.Parts...)
	case *ir.Compare:
		r.exprs(e.X, e.Y)
	case *ir.Logic:
		r.exprs(e.X, e.Y)
	case *ir.Not:
		r.expr(e.X)
	case *ir.CallFunc:
		r.function(e.Func)
		r.exprs(e.Args...)
	case *ir.CallValue:
		r.expr(e.Callee)
		r.exprs(e.Args...)
	case *ir.CallNative:
		r.exprs(e.Args...)
	case *ir.CallExtern:
		r.externs[e.Extern] = true
		r.exprs(e.Args...)
	case *ir.Template:
		r.nodes(e.Root)
	case *ir.NewSignal:
		r.expr(e.Init)
	case *ir.SignalGet:
		r.expr(e.X)
	case *ir.SignalSet:
		r.exprs(e.X, e.Value)
	case *ir.RenderApp:
		r.exprs(e.Component, e.Selector)
	case *ir.Trace:
		r.exprs(e.Args...)
	default:
		panic(fmt.Sprintf("jsgen reachability: unknown expression %T", e))
	}
}

func (r *reachability) nodes(nodes ...ir.TNode) {
	for _, n := range nodes {
		switch n := n.(type) {
		case *ir.TElement:
			for _, a := range n.Attrs {
				r.expr(a.Value)
			}
			r.nodes(n.Children...)
		case *ir.TText:
		case *ir.TInterp:
			r.expr(n.X)
		case *ir.TIf:
			r.exprs(n.Conds...)
			for _, branch := range n.Branches {
				r.nodes(branch...)
			}
			r.nodes(n.Else...)
		case *ir.TForEach:
			r.expr(n.X)
			r.nodes(n.Body...)
		default:
			panic(fmt.Sprintf("jsgen reachability: unknown template node %T", n))
		}
	}
}
