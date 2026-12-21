package x86

import (
	"fmt"

	"github.com/AurielSolaris/runescript/internal/asmgen/abi"
	"github.com/AurielSolaris/runescript/internal/diagnostics"

	"github.com/AurielSolaris/runescript/internal/ir"
	"github.com/AurielSolaris/runescript/internal/types"
)

func (g *generator) stmt(s ir.Stmt) {
	if g.err != nil {
		return
	}
	switch s := s.(type) {
	case nil, *ir.FuncStmt:
	case *ir.Block:
		for _, child := range s.Stmts {
			g.stmt(child)
		}
	case *ir.Decl:
		g.expr(s.Init)
		g.store(s.Var)
	case *ir.StaticSet:
		g.staticGet(s.Init, s.Site)
		g.args([]ir.Expr{g.staticKey(s.Init), s.Value})
		g.host(abi.HostStaticWrite, 2, "")
	case *ir.Assign:
		g.expr(s.Value)
		g.store(s.Var)
	case *ir.Eval:
		g.expr(s.X)
	case *ir.ObjectSet:
		g.expr(s.X)
		g.push()
		if s.Compound {
			g.load("eax", 8*s.Index)
			g.push()
			old := g.old
			g.old = g.words
			g.expr(s.Value)
			g.old = old
			g.drop(1)
		} else {
			g.expr(s.Value)
		}
		g.line("    mov ecx, [esp]\n    mov [ecx+%d], eax\n    mov [ecx+%d], edx", 8*s.Index, 8*s.Index+4)
		g.drop(1)
	case *ir.IndexSet:
		g.indexSet(s)
	case *ir.Throw:
		g.expr(s.X)
		g.push()
		g.host(abi.HostThrow, 1, g.site(diagnostics.RunUncaught, s.Site, "uncaught %s"))
	case *ir.ConstructorBody:
		g.constructorEnd = g.label()
		g.stmt(s.Body)
		g.mark(g.constructorEnd)
		g.constructorEnd = 0
	case *ir.ConstructorReturn:
		if g.finally != 0 {
			g.unsupported("constructor return crossing a finally clause")
			return
		}
		g.unwind(0)
		g.jump("jmp", g.constructorEnd)
	case *ir.Try:
		g.try(s)
	case *ir.Return:
		if g.finally != 0 {
			g.unsupported("return crossing a finally clause")
			return
		}
		if s.Value == nil {
			g.line("    xor eax, eax\n    xor edx, edx")
		} else {
			g.expr(s.Value)
		}
		g.unwind(0)
		g.ret()
	case *ir.If:
		no, end := g.label(), g.label()
		g.jumpFalse(s.Cond, no)
		g.stmt(s.Then)
		g.jump("jmp", end)
		g.mark(no)
		g.stmt(s.Else)
		g.mark(end)
	case *ir.While:
		g.compileLoop(s.Cond, s.Body, nil)
	case *ir.For:
		g.stmt(s.Init)
		g.compileLoop(s.Cond, s.Body, s.Post)
	case *ir.Break:
		g.loopBranch(g.loop.end)
	case *ir.Continue:
		g.loopBranch(g.loop.next)
	default:
		g.unsupported("statement %T", s)
	}
}

func (g *generator) try(s *ir.Try) {

	if s.Finally == nil {
		g.tryCatch(s)
		return
	}
	raised, done := g.label(), g.label()
	g.pushHandler(raised)
	g.finally++
	g.tryCatch(s)
	g.popHandler()
	g.stmt(s.Finally)
	g.jump("jmp", done)
	g.mark(raised)
	// Preserve the original exception while finally runs. A replacement
	// exception raised by finally transfers directly to the outer handler.
	g.push()
	g.stmt(s.Finally)
	g.load("esp", 0)
	g.drop(1)
	g.line("    jmp raise")
	g.finally--
	g.mark(done)
}

func (g *generator) tryCatch(s *ir.Try) {
	if len(s.Catches) == 0 {
		g.stmt(s.Body)
		return
	}
	raised, done := g.label(), g.label()
	g.pushHandler(raised)
	g.stmt(s.Body)
	g.popHandler()
	g.jump("jmp", done)
	g.mark(raised)
	for _, clause := range s.Catches {
		next := g.label()
		switch clause.T {
		case types.ErrorT:
		case types.RangeErrorT:
			g.line("    cmp dword [eax+8], 1")
			g.jump("jne", next)
		case types.TypeErrorT, types.ArgumentErrorT:
			g.line("    cmp dword [eax+8], %d", abi.ErrorTypeKind(clause.T))
			g.jump("jne", next)
		default:
			g.unsupported("catch of %s", clause.T)
			return
		}
		g.store(clause.Var)
		g.stmt(clause.Body)
		g.jump("jmp", done)
		g.mark(next)
	}
	g.line("    jmp raise")
	g.mark(done)
}

func (g *generator) popHandler() {
	g.unwind(g.handlers - 1)
	g.handlers--
	g.words -= 2
}

func (g *generator) unwind(handlers int) {
	for i := g.handlers; i > handlers; i-- {
		g.line("    mov ecx, [esp+12]\n    mov [esi+handler wrt ..gotoff], ecx\n    add esp, 16")
	}
}

func (g *generator) loopBranch(target int) {
	if g.finally != g.loop.finally {
		g.unsupported("loop control crossing a finally clause")
		return
	}
	g.unwind(g.loop.handlers)
	g.jump("jmp", target)
}

func (g *generator) pushHandler(target int) {
	g.words += 2
	g.checkStack()
	g.handlers++
	g.line("    push dword [esi+handler wrt ..gotoff]")
	g.address("ecx", fmt.Sprintf("L%d", target))
	g.line("    push ecx\n    push ebp\n    push edi\n    mov [esi+handler wrt ..gotoff], esp")
}

func (g *generator) jumpFalse(e ir.Expr, target int) {
	g.expr(e)
	g.line("    test eax, eax")
	g.jump("jz", target)
}

func (g *generator) compileLoop(cond ir.Expr, body *ir.Block, post ir.Stmt) {
	old := g.loop
	g.loop = loopLabels{g.label(), g.label(), g.handlers, g.finally}
	head := g.label()
	g.mark(head)
	if cond != nil {
		g.jumpFalse(cond, g.loop.end)
	}
	g.stmt(body)
	g.mark(g.loop.next)
	g.stmt(post)
	g.jump("jmp", head)
	g.mark(g.loop.end)
	g.loop = old
}
