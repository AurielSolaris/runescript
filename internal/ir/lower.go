package ir

import (
	"strings"

	"fmt"

	"github.com/AurielSolaris/runescript/internal/ast"
	"github.com/AurielSolaris/runescript/internal/checker"
	"github.com/AurielSolaris/runescript/internal/dom"
	"github.com/AurielSolaris/runescript/internal/inlineasm"
	"github.com/AurielSolaris/runescript/internal/types"
)

// Lower converts a program that checked without errors into IR. It
// panics if info is incomplete, which would be a checker bug, not a user
// error.
func Lower(info *checker.Info) *Program {
	return lowerProgram(info, true)
}

// LowerWithoutStatementSpans skips the statement positions used by source
// maps. Positions used for runtime diagnostics are still recorded.
func LowerWithoutStatementSpans(info *checker.Info) *Program {
	return lowerProgram(info, false)
}

func lowerProgram(info *checker.Info, statementSpans bool) *Program {
	p := &Program{EntrySite: info.Entry.Name.Span}
	if info.Board != nil {
		p.Board = info.Board.ID
	}
	if statementSpans {
		p.Spans = make(map[Stmt]Span)
	}
	l := &lowerer{info: info, prog: p, funcs: map[*ast.FuncDecl]*Func{}, syms: map[*checker.FuncSym]*Func{},
		externs: map[*checker.ExternSym]*Extern{}, aggregateOf: map[*ast.Ident]*checker.MemberSet{},
		methodOf: map[*ast.FuncDecl]*checker.MemberSet{}, ctors: map[*checker.MemberSet]*Func{},
		initializers: map[*checker.MemberSet]*Func{}, dispatchers: map[*checker.FuncSym]*Func{}, staticFields: map[*checker.StaticField]*Func{}}
	for _, cs := range info.Members {
		l.aggregateOf[cs.Name] = cs
		for _, m := range cs.Methods {
			l.methodOf[m.Def] = cs
		}
	}
	for _, file := range info.Program.Files {
		for _, d := range file.AST.Classes {
			cs := l.aggregateOf[d.Name]
			l.classes = append(l.classes, cs)
			p.ObjectTypes = append(p.ObjectTypes, cs.Type)
		}
		for _, d := range file.AST.Interfaces {
			p.ObjectTypes = append(p.ObjectTypes, l.aggregateOf[d.Name].Type)
		}
	}
	for _, file := range info.Program.Files {
		for _, fd := range file.AST.Funcs {
			if fd.Body != nil {
				f := l.funcDecl(fd)
				f.Pkg = file.Package.Name
				p.Funcs = append(p.Funcs, f)
			}
		}
	}
	// Methods and constructors are top-level functions taking the object
	// first (methods) or returning it (constructors).
	for _, file := range info.Program.Files {
		for _, d := range file.AST.Classes {
			l.lowerMembers(l.aggregateOf[d.Name])
		}
		for _, d := range file.AST.Structs {
			l.lowerMembers(l.aggregateOf[d.Name])
		}
	}
	p.Entry = l.funcs[info.Entry]
	return p
}

type lowerer struct {
	info    *checker.Info
	prog    *Program
	externs map[*checker.ExternSym]*Extern
	// funcs maps definitions to their IR function, created on first
	// reference so calls may precede definitions.
	funcs map[*ast.FuncDecl]*Func
	syms  map[*checker.FuncSym]*Func
	// scopes is the variable scope chain of the function being lowered.
	// A function boundary starts a fresh chain: functions do not capture,
	// except the runes of the functions around them (OQ-DOM-01), which are
	// found in outer, the chains of the enclosing functions.
	scopes []map[string]*Var
	outer  [][]map[string]*Var
	slots  int

	// Classes: the class of each declaration and method, the constructor
	// of each class, and, while lowering a constructor's body, its object
	// (a bare return returns it).
	aggregateOf  map[*ast.Ident]*checker.MemberSet
	methodOf     map[*ast.FuncDecl]*checker.MemberSet
	ctors        map[*checker.MemberSet]*Func
	initializers map[*checker.MemberSet]*Func
	dispatchers  map[*checker.FuncSym]*Func
	staticFields map[*checker.StaticField]*Func
	classes      []*checker.MemberSet
	ctorThis     *Var
}

func (l *lowerer) ice(format string, args ...any) {
	panic("ir: internal compiler error: " + fmt.Sprintf(format, args...))
}

func (l *lowerer) recordSpan(s Stmt, span Span) {
	if l.prog.Spans != nil {
		l.prog.Spans[s] = span
	}
}

func (l *lowerer) fn(sym *checker.FuncSym) *Func {
	if f, ok := l.syms[sym]; ok {
		return f
	}
	if sym.Def == nil {
		l.ice("function %q has no definition", sym.Name)
	}
	f := l.declOf(sym.Def)
	if f.Type == nil {
		f.Type = sym.Type // the body may not have been lowered yet
		if cs := l.methodOf[sym.Def]; cs != nil && !sym.Def.Static {
			f.Type = types.NewFunc(append([]*types.Type{cs.Type}, sym.Type.Params...), sym.Type.Result)
		}
	}
	l.syms[sym] = f
	return f
}

func (l *lowerer) declOf(fd *ast.FuncDecl) *Func {
	if f, ok := l.funcs[fd]; ok {
		return f
	}
	f := &Func{Name: fd.Name.Name, Span: fd.Span}
	if cs := l.methodOf[fd]; cs != nil {
		f.Name = cs.Type.Name + "$" + checker.MemberName(fd) // '$' cannot clash with a RuneScript name
	}
	l.funcs[fd] = f
	return f
}

func (l *lowerer) lowerMembers(cs *checker.MemberSet) {
	for _, fd := range cs.FieldDecls {
		if field := cs.StaticFields[fd.Name.Name]; field != nil && field.Decl == fd {
			l.buildStaticInitializer(field)
		}
	}
	for _, md := range cs.MethodDecls {
		if m := cs.Methods[checker.MemberName(md)]; m != nil && m.Def == md {
			f := l.funcDecl(md)
			f.Pkg = cs.Pkg.Name
			l.prog.Funcs = append(l.prog.Funcs, f)
		}
	}
	if cs.Ctor != nil {
		f := l.ctor(cs)
		if cs.ClassTag != 0 {
			l.buildDerivedConstructor(cs, f)
			l.buildInitializer(cs)
		} else {
			l.buildCtor(cs, f)
		}
		f.Pkg = cs.Pkg.Name
		l.prog.Funcs = append(l.prog.Funcs, f)
	}
}

// ctor returns the constructor function of class cs, creating it on first
// use; buildCtor gives it its body. It creates the object with every field at its initial value (the
// field's initializer, in declaration order, or its typed null), runs the
// constructor's body, and returns the object.
func (l *lowerer) ctor(cs *checker.MemberSet) *Func {
	if f, ok := l.ctors[cs]; ok {
		return f
	}
	f := &Func{Name: cs.Type.Name + "$new", Type: types.NewFunc(cs.Ctor.Type.Params, cs.Type), Span: cs.Span}
	if cs.Ctor.Def != nil {
		f.Span = cs.Ctor.Def.Span
	}
	l.ctors[cs] = f
	return f
}

// buildCtor lowers the body of f, the constructor of cs.
func (l *lowerer) buildCtor(cs *checker.MemberSet, f *Func) {
	defer l.boundary(f)()
	def := cs.Ctor.Def
	if def != nil {
		for i, p := range def.Params {
			f.Params = append(f.Params, l.declare(p.Name.Name, cs.Ctor.Type.Params[i], true))
		}
	}
	// The field values: initializers (or typed nulls) in declaration
	// order, then the constructor's prefix that sets fields before the
	// object is used (checker.MemberSet.CtorPrefix). With such a prefix,
	// each value is computed into a hidden variable first, in that order.
	body := &Block{}
	values := make([]Expr, len(cs.Fields))
	for i, fd := range cs.Fields {
		switch {
		case fd.Init != nil:
			values[i] = l.expr(fd.Init)
		default:
			values[i] = &Null{T: cs.Type.Fields[i].Type}
		}
		if cs.CtorPrefix > 0 && values[i] != nil {
			v := l.declare("init$"+fd.Name.Name, cs.Type.Fields[i].Type, false)
			d := &Decl{Var: v, Init: values[i]}
			l.recordSpan(d, fd.Span)
			body.Stmts = append(body.Stmts, d)
			values[i] = &Load{Var: v}
		}
	}
	var rest []ast.Stmt
	if def != nil {
		for _, st := range def.Body.Stmts[:cs.CtorPrefix] {
			s := st.(*ast.SetStmt)
			name := unparenAST(s.Target).(*ast.SelectorExpr).Name.Name
			i := types.FieldIndex(cs.Type, name)
			v := l.declare("set$"+name, cs.Type.Fields[i].Type, false)
			d := &Decl{Var: v, Init: l.expr(s.Value)}
			l.recordSpan(d, s.Span)
			body.Stmts = append(body.Stmts, d)
			values[i] = &Load{Var: v}
		}
		rest = def.Body.Stmts[cs.CtorPrefix:]
	}
	this := l.declare("this", cs.Type, false)
	var init Expr = &ObjectNew{T: cs.Type, Fields: values}
	if cs.Type.Kind == types.Struct {
		fields := make([]FieldInit, len(values))
		for i, value := range values {
			fields[i] = FieldInit{Index: i, Value: value}
		}
		init = &StructLit{T: cs.Type, Inits: fields}
	}
	create := &Decl{Var: this, Init: init}
	l.recordSpan(create, cs.Name.Span)
	body.Stmts = append(body.Stmts, create)
	if def != nil {
		l.ctorThis = this
		block := l.block(&ast.Block{Stmts: rest, Span: def.Body.Span})
		if cs.Type.Kind == types.Struct {
			body.Stmts = append(body.Stmts, &ConstructorBody{Body: block})
		} else {
			body.Stmts = append(body.Stmts, block)
		}
		l.ctorThis = nil
	}
	body.Stmts = append(body.Stmts, &Return{Value: &Load{Var: this}})
	f.Body = body
}

// funcDecl lowers a function definition's signature and body.
func (l *lowerer) funcDecl(fd *ast.FuncDecl) *Func {
	f := l.declOf(fd)
	var params []*types.Type
	defer l.boundary(f)()
	if cs := l.methodOf[fd]; cs != nil && !fd.Static { // a method: the object comes first
		f.Params = append(f.Params, l.declare("this", cs.Type, true))
		params = append(params, cs.Type)
	}
	for _, p := range fd.Params {
		v := l.declare(p.Name.Name, l.typeOf(p.Type), true)
		f.Params = append(f.Params, v)
		params = append(params, v.Type)
	}
	f.Type = types.NewFunc(params, l.typeOf(fd.Result))
	f.CBodies = fd.CBodies
	f.Body = l.block(fd.Body)
	return f
}

func (l *lowerer) lambda(e *ast.LambdaExpr) *Func {
	t := l.concrete(e, l.info.Types[e])
	f := &Func{Type: t, Span: e.Span}
	defer l.boundary(f)()
	for i, p := range e.Params {
		f.Params = append(f.Params, l.declare(p.Name.Name, t.Params[i], true))
	}
	if e.Body != nil {
		f.Body = l.block(e.Body)
		return f
	}
	// An expression body returns its value, or, when the lambda's result
	// is void, is evaluated for its effect.
	if t.Result.Kind == types.Void {
		f.Body = &Block{Stmts: []Stmt{&Eval{X: l.expr(e.Expr)}}}
	} else {
		f.Body = &Block{Stmts: []Stmt{&Return{Value: l.expr(e.Expr)}}}
	}
	return f
}

// typeOf resolves a written type. The checker has accepted it, so it is
// one of the built-in types or a function type over them.
func (l *lowerer) typeOf(ref *ast.TypeRef) *types.Type {
	if t, ok := l.info.TypeRefs[ref]; ok {
		return l.concreteType(ref, t)
	}
	if ref.Func != nil {
		params := make([]*types.Type, len(ref.Func.Params))
		for i, p := range ref.Func.Params {
			params[i] = l.typeOf(p)
		}
		return types.NewFunc(params, l.typeOf(ref.Func.Result))
	}
	switch ref.Name {
	case "char":
		return types.CharT
	case "Array":
		return types.NewArray(l.typeOf(ref.Args[0]))
	case "Element":
		return types.ElementT
	case "Signal":
		return types.NewSignal(l.typeOf(ref.Args[0]))
	}
	t := types.Lookup(ref.Name)
	if t == nil {
		l.ice("unknown type %q", ref.Name)
	}
	return t
}

func (l *lowerer) boundary(f *Func) (restore func()) {
	saved, this, slots := l.scopes, l.ctorThis, l.slots
	l.outer = append(l.outer, saved)
	l.scopes = []map[string]*Var{{}}
	l.ctorThis = nil // a return in a nested function returns from it
	l.slots = 0
	return func() {
		f.FrameSlots = l.slots
		l.scopes, l.ctorThis, l.slots = saved, this, slots
		l.outer = l.outer[:len(l.outer)-1]
	}
}

func (l *lowerer) declare(name string, t *types.Type, param bool) *Var {
	v := &Var{Name: name, Type: t, Param: param, Slot: l.slots}
	l.slots++
	l.scopes[len(l.scopes)-1][name] = v
	return v
}

func (l *lowerer) lookup(name string) *Var {
	for i := len(l.scopes) - 1; i >= 0; i-- {
		if v, ok := l.scopes[i][name]; ok {
			return v
		}
	}
	for j := len(l.outer) - 1; j >= 0; j-- {
		chain := l.outer[j]
		for i := len(chain) - 1; i >= 0; i-- {
			if v, ok := chain[i][name]; ok && (v.Type.Kind == types.Signal || v.Type.Kind == types.Computed || v.Type == dom.ElementRef || dom.Collection(v.Type) != "") {
				return v // a captured rune
			}
		}
	}
	l.ice("unresolved variable %q", name)
	return nil
}

// ---- statements ----

func (l *lowerer) block(b *ast.Block) *Block {
	l.scopes = append(l.scopes, map[string]*Var{})
	defer func() { l.scopes = l.scopes[:len(l.scopes)-1] }()
	out := &Block{}
	for _, s := range b.Stmts {
		if st := l.stmt(s); st != nil {
			if l.prog.Spans != nil {
				if _, ok := l.prog.Spans[st]; !ok {
					l.prog.Spans[st] = s.NodeSpan()
				}
			}
			out.Stmts = append(out.Stmts, st)
		}
	}
	return out
}

func (l *lowerer) stmt(s ast.Stmt) Stmt {
	switch s := s.(type) {
	case *ast.FuncDecl:
		if s.Body == nil {
			return nil // prototypes only matter to the checker
		}
		return &FuncStmt{Func: l.funcDecl(s)}
	case *ast.VarDecl:
		t := l.typeOf(s.Type)
		var init Expr
		if s.Init != nil {
			init = l.expr(s.Init) // the initializer cannot see the new variable
		} else {
			init = &Null{T: t}
		}
		return &Decl{Var: l.declare(s.Name.Name, t, false), Init: init}
	case *ast.AssignStmt:
		v := l.lookup(s.Target.Name)
		value := l.expr(s.Value)
		if s.Op == "+=" && v.Type.Kind == types.String {
			return &Assign{Var: v, Value: binary("+", v.Type, &Load{Var: v}, value, s.Span)}
		}
		if s.Op != "=" {
			value = binary(strings.TrimSuffix(s.Op, "="), v.Type, &Load{Var: v}, value, s.Span)
		}
		return &Assign{Var: v, Value: value}
	case *ast.SetStmt:
		value := l.expr(s.Value)
		t := l.concrete(s.Target, l.info.Types[s.Target])
		op := strings.TrimSuffix(s.Op, "=")
		return l.store(s.Target, s.Op != "=", func(old Expr) Expr {
			if s.Op == "=" {
				return value
			}
			return binary(op, t, old, value, s.Span)
		}, s.Span)
	case *ast.IncDecStmt:
		v := l.lookup(s.Target.Name)
		one := &IntConst{T: v.Type, Value: 1}
		return &Assign{Var: v, Value: binary(s.Op[:1], v.Type, &Load{Var: v}, one, s.Span)}
	case *ast.ExprStmt:
		if l.info.Board != nil && l.info.Board.Call == s.Call {
			return nil
		}
		return &Eval{X: l.expr(s.Call)}
	case *ast.ReturnStmt:
		if s.Value == nil && l.ctorThis != nil {
			if l.ctorThis.Type.Kind == types.Struct {
				return &ConstructorReturn{}
			}
			return &Return{Value: &Load{Var: l.ctorThis}} // a constructor returns its object
		}
		if s.Value == nil {
			return &Return{}
		}
		return &Return{Value: l.expr(s.Value)}
	case *ast.IfStmt:
		return l.ifStmt(s)
	case *ast.WhileStmt:
		return &While{Cond: l.value(s.Cond), Body: l.block(s.Body)}
	case *ast.ForStmt:
		l.scopes = append(l.scopes, map[string]*Var{})
		defer func() { l.scopes = l.scopes[:len(l.scopes)-1] }()
		f := &For{}
		if s.Init != nil {
			f.Init = l.stmt(s.Init)
		}
		if s.Cond != nil {
			f.Cond = l.value(s.Cond)
		}
		if s.Post != nil {
			f.Post = l.stmt(s.Post)
		}
		f.Body = l.block(s.Body)
		return f
	case *ast.ForEachStmt:
		return l.forEach(s)
	case *ast.BranchStmt:
		if s.Keyword == "break" {
			return &Break{}
		}
		return &Continue{}
	case *ast.ThrowStmt:
		return &Throw{X: l.value(s.Value), Site: s.Span}
	case *ast.TemplateStmt:
		return &Return{Value: &Template{Root: l.telement(s.Root)}}
	case *ast.TryStmt:
		t := &Try{Body: l.block(s.Body)}
		for _, cl := range s.Catches {
			l.scopes = append(l.scopes, map[string]*Var{})
			ct := l.info.CatchTypes[cl]
			c := &Catch{T: ct, Var: l.declare(cl.Name.Name, ct, false)}
			c.Body = l.block(cl.Body)
			l.scopes = l.scopes[:len(l.scopes)-1]
			t.Catches = append(t.Catches, c)
		}
		if s.Finally != nil {
			t.Finally = l.block(s.Finally)
		}
		return t
	}
	l.ice("unexpected statement %T", s)
	return nil
}

// store lowers an assignment to the place target, whose new value is
// update(old); useOld reports whether update reads old. A variable is
// assigned, an element is set with IndexSet (reading the old element
// first when it is needed), and a struct field becomes an assignment of
// a changed copy to the place holding the struct: p.a.b = v is
// p = WithField(p, a, WithField(p.a, b, v)).
func (l *lowerer) store(target ast.Expr, useOld bool, update func(old Expr) Expr, site Span) Stmt {
	switch t := unparenAST(target).(type) {
	case *ast.ThisExpr:
		v := l.lookup("this")
		return &Assign{Var: v, Value: update(&Load{Var: v})}
	case *ast.Ident:
		v := l.lookup(t.Name)
		return &Assign{Var: v, Value: update(&Load{Var: v})}
	case *ast.IndexExpr:
		set := &IndexSet{X: l.value(t.X), I: l.value(t.Index), Site: site, Compound: useOld}
		set.Value = update(&IndexOld{T: l.concrete(t, l.info.Types[t])})
		return set
	case *ast.SelectorExpr:
		if field := l.info.StaticFields[t]; field != nil {
			init := l.staticInitializer(field)
			return &StaticSet{Init: init, Value: update(&StaticGet{Init: init, Site: site}), Site: site}
		}
		if property, ok := l.info.Properties[t]; ok {
			return l.propertyStore(t, property, useOld, update, site)
		}
		st := l.concrete(t.X, l.info.Types[t.X])
		i := types.FieldIndex(st, t.Name.Name)
		if i < 0 {
			l.ice("%s has no field %s", st, t.Name.Name)
		}
		if st.Kind == types.Class { // an object: set its field in place
			set := &ObjectSet{X: l.value(t.X), Index: i, Compound: useOld}
			set.Value = update(&IndexOld{T: st.Fields[i].Type})
			return set
		}
		return l.store(t.X, true, func(old Expr) Expr {
			recv := requireValue(old, site)
			return &WithField{X: recv, Index: i, Value: update(&GetField{X: recv, Index: i})}
		}, site)
	}
	l.ice("cannot store to %T", target)
	return nil
}

func unparenAST(e ast.Expr) ast.Expr {
	for {
		p, ok := e.(*ast.ParenExpr)
		if !ok {
			return e
		}
		e = p.X
	}
}

func (l *lowerer) ifStmt(s *ast.IfStmt) *If {
	out := &If{Cond: l.value(s.Cond), Then: l.block(s.Then)}
	switch e := s.Else.(type) {
	case *ast.Block:
		out.Else = l.block(e)
	case *ast.IfStmt:
		out.Else = l.ifStmt(e)
	}
	return out
}

// ---- expressions ----

func (l *lowerer) concreteType(ref *ast.TypeRef, t *types.Type) *types.Type {
	if t.Kind == types.Invalid {
		l.ice("type %s at %s was not resolved", ref, ref.Span.Start)
	}
	return t
}

// concrete returns t, which must be a fully resolved type.
func (l *lowerer) concrete(e ast.Expr, t *types.Type) *types.Type {
	if t == nil || t.Kind == types.Invalid || t.Kind == types.UntypedInt || t.Kind == types.UntypedFloat {
		l.ice("expression at %s has no concrete type", e.NodeSpan().Start)
	}
	return t
}

func (l *lowerer) value(e ast.Expr) Expr {
	return requireValue(l.expr(e), e.NodeSpan())
}

func requireValue(e Expr, site Span) Expr {
	if knownValue(e) {
		return e
	}
	return &RequireValue{X: e, Site: site}
}

func knownValue(e Expr) bool {
	switch e.(type) {
	case *IntConst, *FloatConst, *StringConst, *BoolConst, *CharConst,
		*FuncRef, *Lambda, *ArrayLit, *SetLit, *StructLit, *ObjectNew, *NewError,
		*RequireValue, *IsNull, *Arith, *Bits, *Complement, *Shift, *Neg,
		*Not, *Logic, *Compare, *Concat, *Convert, *ArrayLen, *InlineAsm:
		return true
	}
	return false
}

func (l *lowerer) expr(e ast.Expr) Expr {
	if v, ok := l.info.StringConsts[e]; ok {
		return &StringConst{Value: v, Span: e.NodeSpan()}
	}
	if v, ok := l.info.Consts[e]; ok {
		return &IntConst{T: l.concrete(e, l.info.Types[e]), Value: v}
	}
	if v, ok := l.info.FloatConsts[e]; ok {
		return &FloatConst{T: l.concrete(e, l.info.Types[e]), Value: v}
	}
	switch e := e.(type) {
	case *ast.FloatLit:
		l.ice("float literal at %s was not given a type", e.Span.Start)
	case *ast.AsmExpr:
		inputs := make([]Expr, 0, len(e.Bindings))
		for _, binding := range e.Bindings {
			inputs = append(inputs, l.value(binding.Value))
		}
		return &InlineAsm{Arch: inlineasm.ParseArchitecture(e.Arch.Name), T: l.info.Types[e], Inputs: inputs, Code: l.info.InlineAsm[e], Site: e.Arch.Span}
	case *ast.CastExpr:
		return &Convert{X: requireValue(widen(l.expr(e.X)), e.X.NodeSpan()), To: l.concrete(e, l.info.Types[e]), Site: e.Span}
	case *ast.ThisExpr:
		return &Load{Var: l.lookup("this")}
	case *ast.NewExpr:
		if t := l.concrete(e, l.info.Types[e]); t.Kind == types.Class || t.Kind == types.Struct {
			args := make([]Expr, len(e.Args))
			for i, a := range e.Args {
				args[i] = l.expr(a)
			}
			return &CallFunc{Func: l.ctor(l.info.Members[t]), Args: args, Site: e.Span}
		}
		n := &NewError{T: l.concrete(e, l.info.Types[e])}
		if len(e.Args) > 0 {
			n.Message = l.value(e.Args[0])
		}
		if len(e.Args) > 1 {
			n.ID = l.value(e.Args[1])
		}
		return n
	case *ast.NullExpr:
		return &Null{T: l.concrete(e, l.info.Types[e])}
	case *ast.SelectorExpr:
		if field := l.info.StaticFields[e]; field != nil {
			return &StaticGet{Init: l.staticInitializer(field), Site: e.Span}
		}
		if property, ok := l.info.Properties[e]; ok {
			var receiver Expr
			if !property.Get.Def.Static {
				receiver = l.value(e.X)
			}
			return l.accessor(property.Get, receiver, e.Span)
		}
		if m := l.info.MethodValues[e]; m != nil {
			if m.Def.Static {
				return &FuncRef{Func: l.fn(m)}
			}
			receiver := l.value(e.X)
			var f *Func
			if receiver.Type().Kind == types.Class {
				f = l.dispatch(m)
			} else {
				f = l.fn(m)
			}
			return &BoundMethod{Func: f, Receiver: receiver, T: m.Type}
		}
		if sym, ok := l.info.QualRefs[e]; ok {
			return &FuncRef{Func: l.fn(sym)}
		}
		if e.Name.Name == "isNull" {
			return &IsNull{X: l.expr(e.X)}
		}
		x := l.value(e.X)
		if x.Type().Kind == types.Array {
			return &ArrayLen{X: x}
		}
		if x.Type().Kind == types.Struct {
			return &GetField{X: x, Index: types.FieldIndex(x.Type(), e.Name.Name)}
		}
		if x.Type().Kind == types.Class {
			return &ObjectGet{X: x, Index: types.FieldIndex(x.Type(), e.Name.Name)}
		}
		return &Field{X: x, Name: e.Name.Name, T: l.concrete(e, l.info.Types[e])}
	case *ast.ParenExpr:
		return l.expr(e.X)
	case *ast.StringLit:
		return &StringConst{Value: e.Value, Span: e.Span}
	case *ast.InterpString:
		var parts []Expr
		for i, x := range e.Exprs {
			if e.Parts[i] != "" {
				parts = append(parts, &StringConst{Value: e.Parts[i], Span: e.Span})
			}
			v := l.value(x)
			if v.Type().Kind != types.String {
				v = &Convert{X: v, To: types.StringT, Site: x.NodeSpan()}
			}
			parts = append(parts, v)
		}
		if last := e.Parts[len(e.Exprs)]; last != "" {
			parts = append(parts, &StringConst{Value: last, Span: e.Span})
		}
		return concat(parts...)
	case *ast.BoolLit:
		return &BoolConst{Value: e.Value}
	case *ast.CharLit:
		return &CharConst{Value: e.Value}
	case *ast.StructLit:
		lit := &StructLit{T: l.concrete(e, l.info.Types[e])}
		for _, fi := range e.Fields {
			lit.Inits = append(lit.Inits, FieldInit{Index: types.FieldIndex(lit.T, fi.Name.Name), Value: l.expr(fi.Value)})
		}
		return lit
	case *ast.ArrayLit:
		t := l.concrete(e, l.info.Types[e])
		if t.Kind == types.Set {
			lit := &SetLit{T: t, Site: e.Span}
			for _, x := range e.Elems {
				lit.Elems = append(lit.Elems, l.value(x))
			}
			return lit
		}
		lit := &ArrayLit{T: t}
		for _, x := range e.Elems {
			lit.Elems = append(lit.Elems, l.expr(x))
		}
		return lit
	case *ast.IndexExpr:
		return &Index{X: l.value(e.X), I: l.value(e.Index), Site: e.Span}
	case *ast.IntLit:
		l.ice("integer literal at %s was not given a type", e.Span.Start)
	case *ast.Ident:
		if sym, ok := l.info.FuncRefs[e]; ok {
			return &FuncRef{Func: l.fn(sym)}
		}
		return &Load{Var: l.lookup(e.Name)}
	case *ast.LambdaExpr:
		return &Lambda{Func: l.lambda(e)}
	case *ast.CallExpr:
		return l.call(e)
	case *ast.UnaryExpr:
		x := l.value(e.X)
		if e.Op == "!" {
			return &Not{X: x}
		}
		if e.Op == "~" {
			return &Complement{X: x}
		}
		t := x.Type()
		if t.Kind == types.Float {
			return &Neg{X: x}
		}
		return binary("-", t, &IntConst{T: t}, x, e.Span)
	case *ast.BinaryExpr:
		x, y := l.expr(e.X), l.expr(e.Y)
		switch e.Op {
		case "&&", "||":
			return &Logic{Op: operator(e.Op), X: requireValue(x, e.X.NodeSpan()), Y: requireValue(y, e.Y.NodeSpan())}
		case "<", "<=", ">", ">=":
			return &Compare{Op: operator(e.Op), X: requireValue(widen(x), e.X.NodeSpan()), Y: requireValue(widen(y), e.Y.NodeSpan())}
		case "==", "!=":
			return &Compare{Op: operator(e.Op), X: widen(x), Y: widen(y)}
		}
		return binary(e.Op, l.concrete(e, l.info.Types[e]), x, y, e.OpPos)
	}
	l.ice("unexpected expression %T", e)
	return nil
}

// binary is x op y for an arithmetic, bitwise, or shift operator, or + on
// strings, with result type t.
func binary(op string, t *types.Type, x, y Expr, site Span) Expr {
	if generic(t) && op != "&" && op != "|" && op != "^" && op != "<<" && op != ">>" {
		x, y = widen(x), widen(y)
	}
	x, y = requireValue(x, site), requireValue(y, site)
	switch op {
	case "&", "|", "^":
		return &Bits{Op: operator(op), T: t, X: x, Y: y}
	case "<<", ">>":
		return &Shift{Op: operator(op), X: x, Count: y, Site: site}
	case "+":
		if t.Kind == types.String {
			return concat(x, y)
		}
	}
	return &Arith{Op: operator(op), T: t, X: x, Y: y, Site: site}
}

// generic reports whether t is the generic int or uint, whose
// intermediate results widen (OQ-NUM-01, option A).
func generic(t *types.Type) bool {
	return (t.Kind == types.Signed || t.Kind == types.Unsigned) && t.Bits == 0
}

// widen marks e as an intermediate result if it is generic integer
// arithmetic (Arith.Wide). It is called on the operands of the operations
// that accept one: generic integer arithmetic, comparisons, and explicit
// conversions.
func widen(e Expr) Expr {
	if a, ok := e.(*Arith); ok && generic(a.T) {
		a.Wide = true
	}
	return e
}

// concat joins string expressions, flattening nested joins.
func concat(parts ...Expr) *Concat {
	out := &Concat{}
	for _, p := range parts {
		if c, ok := p.(*Concat); ok {
			out.Parts = append(out.Parts, c.Parts...)
		} else {
			out.Parts = append(out.Parts, p)
		}
	}
	return out
}

func (l *lowerer) call(e *ast.CallExpr) Expr {
	if method, ok := l.info.CollectionCalls[e]; ok {
		var recv Expr
		if e.Pkg != nil {
			recv = &Load{Var: l.lookup(e.Pkg.Name)}
		} else {
			recv = l.expr(e.Callee.(*ast.SelectorExpr).X)
		}
		recv = requireValue(recv, e.Span)
		if recv.Type().Kind == types.Set {
			return &SetCall{X: recv, Value: l.value(e.Args[0]), Method: method, Site: e.Span}
		}
		switch method {
		case "push":
			return &ArrayPush{X: recv, V: l.expr(e.Args[0])}
		case "pop":
			return &ArrayPop{X: recv, Site: e.Span}
		}
		call := &ArrayCall{Method: method, X: recv, Site: e.Span}
		for i, a := range e.Args {
			arg := l.expr(a)
			if method == "removeAt" || method == "slice" || method == "sort" || (method == "insert" && i == 0) {
				arg = requireValue(arg, a.NodeSpan())
			}
			call.Args = append(call.Args, arg)
		}
		return call
	}
	if mc, ok := l.info.MethodCalls[e]; ok {
		var receiver Expr
		if mc.Super {
			receiver = &Load{Var: l.lookup("this")}
		} else {
			receiver = l.value(mc.Recv)
		}
		args := []Expr{receiver}
		for _, a := range e.Args {
			args = append(args, l.expr(a))
		}
		if mc.Method != nil {
			var target *Func
			if !mc.Super && receiver.Type().Kind == types.Class {
				target = l.dispatch(mc.Method)
			} else {
				target = l.fn(mc.Method)
			}
			return &CallFunc{Func: target, Args: args, Site: e.Span}
		}
		if args[0].Type().Kind == types.Struct {
			return &CallValue{Callee: requireValue(&GetField{X: args[0], Index: mc.Field}, e.Span), Args: args[1:], Site: e.Span}
		}
		return &CallValue{Callee: requireValue(&ObjectGet{X: args[0], Index: mc.Field}, e.Span), Args: args[1:], Site: e.Span}
	}
	var callee Expr
	if e.Callee != nil && l.info.Callees[e] == nil && l.info.Natives[e] == nil && l.info.DOMCalls[e] == "" {
		callee = l.value(e.Callee) // evaluated before the arguments
	}
	args := make([]Expr, len(e.Args))
	for i, a := range e.Args {
		args[i] = l.expr(a)
	}
	if nf, ok := l.info.Natives[e]; ok {
		for i, a := range args {
			args[i] = requireValue(a, e.Args[i].NodeSpan())
		}
		pkg := nf.Package
		if e.Pkg != nil {
			pkg = e.Pkg.Name
		}
		return &CallNative{Pkg: pkg, Func: nf, Args: args, Site: e.Span}
	}
	if op, ok := l.info.Signals[e]; ok {
		switch op.Op {
		case "computed":
			return &NewSignal{T: op.T, Init: requireValue(args[0], e.Span), Site: e.Span}
		case "new":
			return &NewSignal{T: op.T, Init: args[0]}
		case "get":
			return &SignalGet{X: requireValue(l.runeOf(e), e.Span)}
		default:
			return &SignalSet{X: requireValue(l.runeOf(e), e.Span), Value: args[0]}
		}
	}
	if l.info.DOMCalls[e] == "renderApp" {
		return &RenderApp{Component: requireValue(args[0], e.Span), Selector: requireValue(args[1], e.Span), Site: e.Span}
	}
	if op := l.info.DOMCalls[e]; op != "" {
		if t := l.info.Types[e]; dom.Collection(t) == op {
			return &BrowserCall{Name: op, Result: t, Site: e.Span}
		}
		var recv *types.Type
		if strings.HasPrefix(op, ".") {
			var x Expr
			if e.Pkg != nil {
				x = l.runeOf(e)
			} else {
				x = l.expr(e.Callee.(*ast.SelectorExpr).X)
			}
			recv = x.Type()
			args = append([]Expr{x}, args...)
			op = op[1:]
		}
		for i, a := range args {
			args[i] = requireValue(a, e.Span)
		}
		return &BrowserCall{Name: op, Receiver: recv, Args: args, Result: dom.BrowserSignature(op, recv).Result, Site: e.Span}
	}
	if x, ok := l.info.Externs[e]; ok {
		return &CallExtern{Extern: l.extern(x), Args: args, Site: e.Span}
	}
	if callee != nil {
		return &CallValue{Callee: callee, Args: args, Site: e.Span}
	}
	if sym, ok := l.info.Callees[e]; ok {
		return &CallFunc{Func: l.fn(sym), Args: args, Site: e.Span}
	}
	if name, ok := l.info.Builtins[e]; ok {
		return &FloatTest{Name: name, X: requireValue(args[0], e.Span)}
	}
	if e.Fn.Name == "trace" {
		return &Trace{Args: args}
	}
	// A variable holding a function value.
	return &CallValue{Callee: requireValue(&Load{Var: l.lookup(e.Fn.Name)}, e.Span), Args: args, Site: e.Span}
}

// extern returns the IR form of an extern function, adding it to the
// program on first use.
func (l *lowerer) extern(x *checker.ExternSym) *Extern {
	if e, ok := l.externs[x]; ok {
		return e
	}
	e := &Extern{Name: x.Name, Module: x.Module, Type: x.Type, Host: x.Host}
	l.externs[x] = e
	l.prog.Externs = append(l.prog.Externs, e)
	return e
}

// runeOf is the rune a get or set call acts on: count in count() and in
// count.set(1).
func (l *lowerer) runeOf(e *ast.CallExpr) Expr {
	if e.Pkg != nil {
		return &Load{Var: l.lookup(e.Pkg.Name)}
	}
	return &Load{Var: l.lookup(e.Fn.Name)}
}

// ---- templates ----

// attrMode is the runtime behaviour of an attribute of the given kind:
// the one place where DOM metadata becomes IR.
func attrMode(k dom.Kind) AttrMode {
	switch k {
	case dom.Bool:
		return AttrBool
	case dom.URL:
		return AttrURL
	case dom.ClassToggle:
		return AttrClassToggle
	case dom.StyleProperty:
		return AttrStyleProperty
	case dom.ScopedCSS:
		return AttrScopedCSS
	case dom.Reference:
		return AttrReference
	case dom.Binding:
		return AttrBinding
	case dom.Event:
		return AttrEvent
	}
	return AttrText
}

func (l *lowerer) telement(e *ast.MElement) *TElement {
	if c := l.info.TemplateComponents[e]; c != nil {
		args := make([]Expr, len(c.Args))
		for i, a := range c.Args {
			args[i] = l.expr(a)
		}
		return &TElement{Component: &CallFunc{Func: l.fn(c.Func), Args: args, Site: e.Span}}
	}
	el := l.info.TemplateElems[e]
	if el == nil {
		l.ice("element <%s> was not resolved", e.Name)
	}
	t := &TElement{Tag: e.Name, SVG: el.Namespace == dom.SVG}
	for _, a := range e.Attrs {
		at := l.info.TemplateAttrs[a]
		if at == nil {
			l.ice("attribute %s of <%s> was not resolved", a.Name, e.Name)
		}
		ta := &TAttr{Name: a.Name, Mode: attrMode(at.Kind), Site: a.Span}
		switch {
		case a.Expr != nil:
			ta.Value = l.value(a.Expr)
			if at.Kind == dom.Enum {
				ta.Values = at.Values
			}
		case a.Value == nil, at.Kind == dom.Bool:
			ta.Present = true
		default:
			ta.Static = *a.Value
		}
		t.Attrs = append(t.Attrs, ta)
	}
	t.Children = l.tnodes(e.Children)
	return t
}

func (l *lowerer) tnodes(nodes []ast.Markup) []TNode {
	var out []TNode
	for _, n := range nodes {
		switch n := n.(type) {
		case *ast.MElement:
			out = append(out, l.telement(n))
		case *ast.MText:
			out = append(out, &TText{Text: n.Text})
		case *ast.MInterp:
			out = append(out, &TInterp{X: l.value(n.X)})
		case *ast.MIf:
			t := &TIf{}
			for i, c := range n.Conds {
				t.Conds = append(t.Conds, l.value(c))
				t.Branches = append(t.Branches, l.tnodes(n.Branches[i]))
			}
			t.Else = l.tnodes(n.Else)
			out = append(out, t)
		case *ast.MForEach:
			x := l.iterable(n.X)
			l.scopes = append(l.scopes, map[string]*Var{})
			t := &TForEach{Var: l.declare(n.Name.Name, l.typeOf(n.Type), false), X: x, Site: n.Span}
			if n.Key != nil {
				t.Key = l.expr(n.Key)
			}
			t.Body = l.tnodes(n.Body)
			l.scopes = l.scopes[:len(l.scopes)-1]
			out = append(out, t)
		}
	}
	return out
}

// forEach lowers `for each (T x in a) body` to an indexed loop over a copy
// of the reference a, evaluated once:
//
//	{ Array<E> each$a = a; for (int each$i = 0; each$i < each$a.length; each$i = each$i + 1) { T x = each$a[each$i]; body } }
//
// The length is read before every iteration, so elements pushed in the
// body are visited and popped ones are not; the index never goes out of
// range. The hidden names contain '$', so they cannot clash with names in
// the source.
func (l *lowerer) forEach(s *ast.ForEachStmt) Stmt {
	l.scopes = append(l.scopes, map[string]*Var{})
	defer func() { l.scopes = l.scopes[:len(l.scopes)-1] }()
	x := l.iterable(s.X)
	arr := l.declare("each$a", x.Type(), false)
	i := l.declare("each$i", types.Int, false)
	elem := l.declare(s.Name.Name, l.typeOf(s.Type), false)
	get := &Decl{Var: elem, Init: &Index{X: &Load{Var: arr}, I: &Load{Var: i}, Site: s.Span}}
	loop := &For{
		Init: &Decl{Var: i, Init: &IntConst{T: types.Int, Value: 0}},
		Cond: &Compare{Op: OpLess, X: &Load{Var: i}, Y: &ArrayLen{X: &Load{Var: arr}}},
		Post: &Assign{Var: i, Value: &Arith{Op: OpAdd, T: types.Int, X: &Load{Var: i}, Y: &IntConst{T: types.Int, Value: 1}, Site: s.Span}},
		Body: &Block{Stmts: []Stmt{get, l.block(s.Body)}},
	}
	init := &Decl{Var: arr, Init: x}
	for _, st := range []Stmt{get, loop, init} {
		l.recordSpan(st, s.Span)
	}
	return &Block{Stmts: []Stmt{init, loop}}
}

// Collections expose a snapshot for each iteration. In a template the
// values read also subscribes the list binding to future mutations.
func (l *lowerer) iterable(e ast.Expr) Expr {
	x := l.value(e)
	if t := x.Type(); dom.Collection(t) != "" {
		return &BrowserCall{Name: "values", Receiver: t, Args: []Expr{x}, Result: dom.BrowserSignature("values", t).Result, Site: e.NodeSpan()}
	}
	return x
}
