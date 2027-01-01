package jsgen

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/AurielSolaris/runescript/internal/ir"
	"github.com/AurielSolaris/runescript/internal/types"
)

// funcDecl emits a named function as a declaration. Function declarations
// in blocks are block-scoped in strict mode, matching nested functions.
func (g *gen) funcDecl(f *ir.Func) {
	defer g.enterFunc()()
	params := g.params(f)
	g.pending = g.marker(f.Span)
	g.line("%sfunction %s(%s) {", g.asyncPrefix(f), g.funcName(f), params)
	g.indent++
	g.funcBody(f)
	g.indent--
	g.line("}")
}

// enterFunc starts the variable names of a function or lambda body, and
// returns a function that restores the enclosing function's.
func (g *gen) enterFunc() func() {
	saved := g.taken
	g.taken = map[string]int{}
	return func() { g.taken = saved }
}

// vname is the JavaScript name of variable v. A variable declared in a
// nested block may reuse the name of one in an enclosing block
// (OQ-SCOPE-01); it is renamed x$2, x$3, ... so that its initializer can
// still read the outer one (`let x = x + 1` would read the new binding).
func (g *gen) vname(v *ir.Var) string {
	if name, ok := g.vnames[v]; ok {
		return name
	}
	name := jsName(v.Name)
	g.taken[name]++
	if n := g.taken[name]; n > 1 {
		name += "$" + strconv.Itoa(n)
	}
	g.vnames[v] = name
	return name
}

func (g *gen) params(f *ir.Func) string {
	var ps []string
	for _, p := range f.Params {
		ps = append(ps, g.vname(p))
	}
	return strings.Join(append(ps, "$site"), ", ")
}

// funcBody wraps the body with call-depth accounting. $site is the caller's
// call site, passed as a trailing argument.
func (g *gen) funcBody(f *ir.Func) {
	g.line("%s($site);", g.use("enter"))
	g.line("try {")
	g.indent++
	prev := g.component
	savedReturn := g.boxReturn
	g.boxReturn = g.async != nil && g.async.functions[f]
	if g.development && f.Type.Result.Kind == types.Element {
		g.component = g.funcName(f)
		g.use("devSession")
		g.line("$dev.component(%s);", quote(g.component))
	} else {
		g.component = ""
	}
	g.stmts(f.Body.Stmts)
	g.boxReturn = savedReturn
	g.component = prev
	g.indent--
	g.line("} catch ($e) {")
	g.line("  throw %s($e, $site);", g.use("unwind"))
	g.line("} finally {")
	g.line("  %s();", g.use("leave"))
	g.line("}")
}

func (g *gen) stmts(list []ir.Stmt) {
	for _, s := range list {
		g.stmt(s)
	}
}

func (g *gen) block(b *ir.Block) {
	g.indent++
	g.stmts(b.Stmts)
	g.indent--
}

func (g *gen) stmt(s ir.Stmt) {
	if g.sourceMap {
		if span, ok := g.spans[s]; ok {
			g.pending = g.marker(span)
		}
		defer func() { g.pending = "" }()
	}
	switch s := s.(type) {
	case *ir.FuncStmt:
		if g.liveFuncs[s.Func] {
			g.funcDecl(s.Func)
		}
	case *ir.Decl, *ir.Assign, *ir.Eval, *ir.IndexSet, *ir.ObjectSet, *ir.StaticSet:
		g.line("%s;", g.simple(s))
	case *ir.Return:
		if s.Value == nil {
			g.line("return;")
		} else if g.boxReturn {
			g.line("return { value: %s };", g.expr(s.Value, precAssign))
		} else {
			g.line("return %s;", g.expr(s.Value, precLowest))
		}
	case *ir.ConstructorBody:
		g.line("$constructorBody: {")
		g.block(s.Body)
		g.line("}")
	case *ir.ConstructorReturn:
		g.line("break $constructorBody;")
	case *ir.If:
		g.line("if (%s) {", g.expr(s.Cond, precLowest))
		g.ifRest(s)
	case *ir.While:
		g.line("while (%s) {", g.expr(s.Cond, precLowest))
		g.block(s.Body)
		g.line("}")
	case *ir.For:
		var init, cond, post string
		if s.Init != nil {
			init = g.simple(s.Init)
		}
		if s.Cond != nil {
			cond = " " + g.expr(s.Cond, precLowest)
		}
		if s.Post != nil {
			post = " " + g.simple(s.Post)
		}
		g.line("for (%s;%s;%s) {", init, cond, post)
		g.block(s.Body)
		g.line("}")
	case *ir.Block:
		g.line("{")
		g.block(s)
		g.line("}")
	case *ir.Break:
		g.line("break;")
	case *ir.Continue:
		g.line("continue;")
	case *ir.Throw:
		g.line("throw %s(%s, %d);", g.use("thrown"), g.expr(s.X, precAssign), g.site(s.Site))
	case *ir.Try:
		g.try(s)
	default:
		panic(fmt.Sprintf("jsgen: unexpected statement %T", s))
	}
}

// try emits try/catch/finally. The caught value goes through $caught,
// which turns runtime errors into RuneScript errors and lets errors that
// cannot be caught pass. Catch clauses become an if chain on the error's
// type. A finally block is skipped while the program is stopping for an
// error that cannot be caught, as in the interpreter.
func (g *gen) try(s *ir.Try) {
	g.line("try {")
	g.block(s.Body)
	if len(s.Catches) > 0 {
		g.line("} catch ($e) {")
		g.indent++
		g.line("const $x = %s($e, $site);", g.use("caught"))
		for i, c := range s.Catches {
			kw := "} else if"
			if i == 0 {
				kw = "if"
			}
			g.line("%s (%s($x, %s)) {", kw, g.use("isA"), quote(c.T.Name))
			g.indent++
			g.line("const %s = $x;", g.vname(c.Var))
			g.stmts(c.Body.Stmts)
			g.indent--
		}
		g.line("} else {")
		g.line("  throw $x;")
		g.line("}")
		g.indent--
	}
	if s.Finally != nil {
		g.line("} finally {")
		g.line("  if (!%s()) {", g.use("fatal"))
		g.indent += 2
		g.stmts(s.Finally.Stmts)
		g.indent -= 2
		g.line("  }")
	}
	g.line("}")
}

// ifRest emits the body of an if whose header is already written, and its
// else-if chain.
func (g *gen) ifRest(s *ir.If) {
	g.block(s.Then)
	switch e := s.Else.(type) {
	case nil:
		g.line("}")
	case *ir.Block:
		g.line("} else {")
		g.block(e)
		g.line("}")
	case *ir.If:
		g.line("} else if (%s) {", g.expr(e.Cond, precLowest))
		g.ifRest(e)
	}
}

// simple renders a declaration, assignment, or call without its
// semicolon, so it can also appear in a for header.
func (g *gen) simple(s ir.Stmt) string {
	switch s := s.(type) {
	case *ir.Decl:
		name := g.vname(s.Var)
		init := g.expr(s.Init, precAssign)
		if _, ok := s.Init.(*ir.NewSignal); ok && g.component != "" {
			init = fmt.Sprintf("$dev.cell(%s, %s, %s)", quote(g.component+"."+name), quote(s.Var.Type.Name), init)
		}
		return fmt.Sprintf("let %s = %s", name, init)
	case *ir.Assign:
		return fmt.Sprintf("%s = %s", g.vname(s.Var), g.expr(s.Value, precAssign))
	case *ir.Eval:
		return g.expr(s.X, precLowest)
	case *ir.IndexSet:
		site := g.site(s.Site)
		if s.Compound {
			// $o is the old element (ir.IndexOld) in the value.
			helper := "aupd"
			async := g.async != nil && g.async.suspends(s.Value)
			if async {
				helper = "aupdAsync"
			}
			return withAwait(fmt.Sprintf("%s(%s, %s, %s, %d)", g.use(helper), g.expr(s.X, precAssign),
				g.expr(s.I, precAssign), g.updateCallback("$o", s.Value, async), site), async)
		}
		return fmt.Sprintf("%s(%s, %s, %s, %d)", g.use("aset"), g.expr(s.X, precAssign),
			g.expr(s.I, precAssign), g.expr(s.Value, precAssign), site)
	case *ir.StaticSet:
		helper := "staticSet"
		initAsync := g.async != nil && g.async.functions[s.Init]
		valueAsync := g.async != nil && g.async.suspends(s.Value)
		if initAsync || valueAsync {
			helper = "staticSetAsync"
		}
		return withAwait(fmt.Sprintf("%s(%s, %d, %s)", g.use(helper), g.funcName(s.Init), g.site(s.Site),
			g.updateCallback("", s.Value, valueAsync)), initAsync || valueAsync)
	case *ir.ObjectSet:
		key := fieldKey(s.X.Type().Fields[s.Index].Name)
		if s.Compound {
			// $o is the old field (ir.IndexOld) in the value.
			helper := "fupd"
			async := g.async != nil && g.async.suspends(s.Value)
			if async {
				helper = "fupdAsync"
			}
			return withAwait(fmt.Sprintf("%s(%s, %s, %s)", g.use(helper), g.expr(s.X, precAssign), quote(key),
				g.updateCallback("$o", s.Value, async)), async)
		}
		return fmt.Sprintf("%s.%s = %s", g.expr(s.X, precCall), key, g.expr(s.Value, precAssign))
	}
	panic(fmt.Sprintf("jsgen: unexpected simple statement %T", s))
}

func (g *gen) updateCallback(params string, expr ir.Expr, async bool) string {
	value := g.expr(expr, precAssign)
	if async {
		return fmt.Sprintf("async (%s) => ({ value: %s })", params, value)
	}
	return fmt.Sprintf("(%s) => %s", params, value)
}
