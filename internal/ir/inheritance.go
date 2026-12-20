package ir

import (
	"fmt"

	"github.com/AurielSolaris/runescript/internal/checker"
	"github.com/AurielSolaris/runescript/internal/types"
)

// Constructors in a hierarchy allocate just once. Each initializer then
// initializes the base and its own fields on that same receiver.
func (l *lowerer) initializer(cs *checker.MemberSet) *Func {
	if f := l.initializers[cs]; f != nil {
		return f
	}
	f := &Func{
		Name: cs.Type.Name + "$init", Pkg: cs.Pkg.Name, Span: cs.Span,
		Type: types.NewFunc(append([]*types.Type{cs.Type}, cs.Ctor.Type.Params...), types.VoidT),
	}
	l.initializers[cs] = f
	return f
}

func (l *lowerer) buildDerivedConstructor(cs *checker.MemberSet, f *Func) {
	defer l.boundary(f)()
	if cs.Ctor.Def != nil {
		for i, p := range cs.Ctor.Def.Params {
			f.Params = append(f.Params, l.declare(p.Name.Name, cs.Ctor.Type.Params[i], true))
		}
	}
	this := l.declare("this", cs.Type, false)
	values := []Expr{&IntConst{T: types.Int, Value: cs.ClassTag}}
	for _, field := range cs.Type.Fields[1:] {
		values = append(values, &Null{T: field.Type})
	}
	args := []Expr{&Load{Var: this}}
	for _, p := range f.Params {
		args = append(args, &Load{Var: p})
	}
	f.Body = &Block{Stmts: []Stmt{
		&Decl{Var: this, Init: &ObjectNew{T: cs.Type, Fields: values}},
		&Eval{X: &CallFunc{Func: l.initializer(cs), Args: args, Site: cs.Name.Span}},
		&Return{Value: &Load{Var: this}},
	}}
}

func (l *lowerer) buildInitializer(cs *checker.MemberSet) {
	f := l.initializer(cs)
	defer l.boundary(f)()
	this := l.declare("this", cs.Type, true)
	f.Params = append(f.Params, this)
	if cs.Ctor.Def != nil {
		for i, p := range cs.Ctor.Def.Params {
			f.Params = append(f.Params, l.declare(p.Name.Name, cs.Ctor.Type.Params[i], true))
		}
	}
	f.Body = &Block{}
	if cs.Base != nil {
		args := []Expr{&Load{Var: this}}
		site := cs.Name.Span
		if cs.SuperCall != nil {
			site = cs.SuperCall.Span
			for _, arg := range cs.SuperCall.Args {
				args = append(args, l.expr(arg))
			}
		}
		f.Body.Stmts = append(f.Body.Stmts, &Eval{X: &CallFunc{Func: l.initializer(cs.Base), Args: args, Site: site}})
	}
	for i := cs.OwnStart; i < len(cs.Fields); i++ {
		field := cs.Fields[i]
		if field.Init != nil {
			set := &ObjectSet{X: &Load{Var: this}, Index: i, Value: l.expr(field.Init)}
			l.recordSpan(set, field.Span)
			f.Body.Stmts = append(f.Body.Stmts, set)
		}
	}
	if cs.Ctor.Def != nil {
		body := *cs.Ctor.Def.Body
		if cs.SuperCall != nil {
			body.Stmts = body.Stmts[1:]
		}
		f.Body.Stmts = append(f.Body.Stmts, l.block(&body))
	}
	l.prog.Funcs = append(l.prog.Funcs, f)
}

// implementation finds the most-derived implementation of this particular
// method. A same-named method that does not override it is a different slot.
func implementation(cs *checker.MemberSet, method *checker.FuncSym) *checker.FuncSym {
	for ; cs != method.Owner; cs = cs.Base {
		candidate := cs.Methods[method.Name]
		for parent := candidate; parent != nil; parent = parent.Overrides {
			if parent == method {
				return candidate
			}
		}
	}
	return method
}

type dispatchCase struct {
	class  *checker.MemberSet
	method *checker.FuncSym
}

// Lower virtual calls to ordinary IR calls. The concrete tag is stored at
// the same offset in every object in a hierarchy or implementing a variant.
func (l *lowerer) dispatch(method *checker.FuncSym) *Func {
	if f := l.dispatchers[method]; f != nil {
		return f
	}
	var original *Func
	var cases []dispatchCase
	name := method.Owner.Name.Name + "$interface$" + method.Name
	signature := types.NewFunc(append([]*types.Type{method.Owner.Type}, method.Type.Params...), method.Type.Result)
	if method.Owner.Type.Interface {
		for _, cs := range l.classes {
			if types.IsSubtype(cs.Type, method.Owner.Type) {
				cases = append(cases, dispatchCase{cs, cs.Implementation(method)})
			}
		}
	} else {
		original = l.fn(method)
		name = original.Name + "$dispatch"
		signature = original.Type
		for _, cs := range l.classes {
			if cs == method.Owner || !types.IsSubtype(cs.Type, method.Owner.Type) {
				continue
			}
			if target := implementation(cs, method); target != method {
				cases = append(cases, dispatchCase{cs, target})
			}
		}
		if len(cases) == 0 {
			l.dispatchers[method] = original
			return original
		}
	}
	f := &Func{Name: name, Pkg: method.Pkg.Name, Type: signature, Span: method.Def.Span, Body: &Block{}}
	l.dispatchers[method] = f
	defer l.boundary(f)()
	for i, t := range signature.Params {
		f.Params = append(f.Params, l.declare(fmt.Sprintf("arg%d", i), t, true))
	}
	for _, entry := range cases {
		compare := &Compare{Op: OpEqual,
			X: &ObjectGet{X: &Load{Var: f.Params[0]}, Index: 0},
			Y: &IntConst{T: types.Int, Value: entry.class.ClassTag}}
		f.Body.Stmts = append(f.Body.Stmts, &If{Cond: compare,
			Then: &Block{Stmts: dispatchCall(f, l.fn(entry.method))}})
	}
	if original != nil {
		f.Body.Stmts = append(f.Body.Stmts, dispatchCall(f, original)...)
	} else {
		f.Body.Stmts = append(f.Body.Stmts, &Throw{Site: f.Span,
			X: &NewError{T: types.ErrorT, Message: &StringConst{Value: "object does not implement " + method.Owner.Type.Name}}})
	}
	l.prog.Funcs = append(l.prog.Funcs, f)
	return f
}

func dispatchCall(dispatcher, target *Func) []Stmt {
	args := make([]Expr, len(dispatcher.Params))
	for i, p := range dispatcher.Params {
		args[i] = &Load{Var: p}
	}
	if !types.IsSubtype(args[0].Type(), target.Type.Params[0]) {
		// The matching tag guarantees this narrower view is safe.
		args[0] = &Convert{X: args[0], To: target.Type.Params[0], Site: dispatcher.Span}
	}
	call := &CallFunc{Func: target, Args: args, Site: dispatcher.Span}
	if dispatcher.Type.Result == types.VoidT {
		return []Stmt{&Eval{X: call}, &Return{}}
	}
	return []Stmt{&Return{Value: call}}
}
