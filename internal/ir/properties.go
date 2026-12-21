package ir

import (
	"github.com/AurielSolaris/runescript/internal/ast"
	"github.com/AurielSolaris/runescript/internal/checker"
	"github.com/AurielSolaris/runescript/internal/types"
)

func (*StaticSet) stmt()               {}
func (e *StaticGet) Type() *types.Type { return e.Init.Type.Result }

type StaticGet struct {
	Init *Func
	Site Span
}

type StaticSet struct {
	Init  *Func
	Value Expr
	Site  Span
}

func (l *lowerer) staticInitializer(field *checker.StaticField) *Func {
	if f := l.staticFields[field]; f != nil {
		return f
	}
	f := &Func{Name: field.Owner.Type.Name + "$static$" + field.Decl.Name.Name,
		Pkg: field.Owner.Pkg.Name, Span: field.Decl.Span, Type: types.NewFunc(nil, field.Type)}
	l.staticFields[field] = f
	return f
}

func (l *lowerer) buildStaticInitializer(field *checker.StaticField) {
	f := l.staticInitializer(field)
	defer l.boundary(f)()
	var init Expr = &Null{T: field.Type}
	if field.Decl.Init != nil {
		init = l.expr(field.Decl.Init)
	}
	f.Body = &Block{Stmts: []Stmt{&Return{Value: init}}}
	l.prog.Funcs = append(l.prog.Funcs, f)
}

func (l *lowerer) accessor(method *checker.FuncSym, receiver Expr, site Span, args ...Expr) *CallFunc {
	if method == nil {
		l.ice("missing accessor")
	}
	var f *Func
	if method.Def.Static {
		f = l.fn(method)
	} else {
		f = l.dispatch(method)
		args = append([]Expr{receiver}, args...)
	}
	return &CallFunc{Func: f, Args: args, Site: site}
}

func (l *lowerer) propertyStore(t *ast.SelectorExpr, property checker.PropertyAccess, useOld bool,
	update func(Expr) Expr, site Span) Stmt {
	var block Block
	var receiver Expr
	if !property.Set.Def.Static {
		x := l.value(t.X)
		temp := l.declare("$receiver", x.Type(), false)
		block.Stmts = append(block.Stmts, &Decl{Var: temp, Init: x})
		receiver = &Load{Var: temp}
	}
	var old Expr
	if useOld {
		getter := l.accessor(property.Get, receiver, site)
		temp := l.declare("$property", getter.Type(), false)
		block.Stmts = append(block.Stmts, &Decl{Var: temp, Init: getter})
		old = &Load{Var: temp}
	}
	block.Stmts = append(block.Stmts, &Eval{X: l.accessor(property.Set, receiver, site, update(old))})
	return &block
}
