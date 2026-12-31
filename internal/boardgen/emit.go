// Package boardgen compiles verified RuneScript IR for freestanding boards.
package boardgen

import (
	"fmt"
	"strings"

	"github.com/AurielSolaris/runescript/internal/boards"
	"github.com/AurielSolaris/runescript/internal/diagnostics"
	"github.com/AurielSolaris/runescript/internal/ir"
	"github.com/AurielSolaris/runescript/internal/types"
)

type emitter struct {
	board       boards.Board
	program     *ir.Program
	functions   map[*ir.Func]string
	active      map[*ir.Func]bool
	definitions strings.Builder
}

type function struct {
	*emitter
	code       strings.Builder
	site       diagnostics.Span
	serial     int
	continueAt string
}

func emit(p *ir.Program, board boards.Board) (string, error) {
	if err := ir.Verify(p); err != nil {
		return "", err
	}
	if p.Board != "" && p.Board != board.ID {
		return "", boardError(p.EntrySite, "IR board target %q does not match %q", p.Board, board.ID)
	}
	e := emitter{board: board, program: p, functions: map[*ir.Func]string{}, active: map[*ir.Func]bool{}}
	if _, err := e.compile(p.Entry, p.EntrySite); err != nil {
		return "", err
	}
	return e.definitions.String(), nil
}

func (e *emitter) compile(fn *ir.Func, site diagnostics.Span) (string, error) {
	if e.active[fn] {
		return "", boardError(site, "recursion through %q is unsupported on %s because firmware stack use must be bounded", fn.Name, e.board.ID)
	}
	if name := e.functions[fn]; name != "" {
		return name, nil
	}
	name := fmt.Sprintf("rune_fn_%d", len(e.functions))
	if fn == e.program.Entry {
		name = "rune_main"
	}
	result := cType(fn.Type.Result)
	if result == "" {
		return "", boardError(site, "return type %s is unsupported on %s", fn.Type.Result, e.board.ID)
	}
	var params []string
	for _, p := range fn.Params {
		t := cType(p.Type)
		if t == "" {
			return "", boardError(site, "parameter %q has unsupported type %s on %s", p.Name, p.Type, e.board.ID)
		}
		params = append(params, t+" "+varName(p))
	}
	if len(params) == 0 {
		params = append(params, "void")
	}
	e.functions[fn], e.active[fn] = name, true
	f := function{emitter: e, site: site}
	f.line("static __attribute__((noinline)) %s %s(%s) {", result, name, strings.Join(params, ", "))
	if err := f.stmt(fn.Body); err != nil {
		return "", err
	}
	f.line("}")
	e.definitions.WriteString(f.code.String())
	delete(e.active, fn)
	return name, nil
}

func cType(t *types.Type) string {
	switch {
	case types.Identical(t, types.Int), types.Identical(t, types.Int32):
		return "int32_t"
	case types.Identical(t, types.Uint), types.Identical(t, types.Uint32):
		return "uint32_t"
	case t.Kind == types.Bool:
		return "_Bool"
	case t.Kind == types.Void:
		return "void"
	default:
		return ""
	}
}

func varName(v *ir.Var) string { return fmt.Sprintf("v%d", v.Slot) }

func (f *function) line(format string, args ...any) {
	fmt.Fprintf(&f.code, format+"\n", args...)
}

func (f *function) next(prefix string) string {
	f.serial++
	return fmt.Sprintf("%s%d", prefix, f.serial)
}

func boardError(site diagnostics.Span, format string, args ...any) error {
	return diagnostics.New(diagnostics.TargetBoard, site, format, args...)
}

func (f *function) stmt(s ir.Stmt) error {
	if site, ok := f.program.Spans[s]; ok {
		previous := f.site
		f.site = site
		defer func() { f.site = previous }()
	}
	switch s := s.(type) {
	case nil, *ir.FuncStmt:
		return nil
	case *ir.Block:
		f.line("{")
		for _, child := range s.Stmts {
			if err := f.stmt(child); err != nil {
				return err
			}
		}
		f.line("}")
	case *ir.Decl:
		t := cType(s.Var.Type)
		if t == "" {
			return boardError(f.site, "local %q has unsupported type %s on %s", s.Var.Name, s.Var.Type, f.board.ID)
		}
		x, err := f.value(s.Init)
		if err != nil {
			return err
		}
		f.line("%s %s = %s;", t, varName(s.Var), x)
	case *ir.Assign:
		x, err := f.value(s.Value)
		if err != nil {
			return err
		}
		f.line("%s = %s;", varName(s.Var), x)
	case *ir.Eval:
		x, err := f.expr(s.X)
		if err != nil {
			return err
		}
		f.line("(void)(%s);", x)
	case *ir.Return:
		if s.Value == nil {
			f.line("return;")
		} else {
			x, err := f.value(s.Value)
			if err != nil {
				return err
			}
			f.line("return %s;", x)
		}
	case *ir.If:
		x, err := f.value(s.Cond)
		if err != nil {
			return err
		}
		f.line("if (%s)", x)
		if err := f.stmt(s.Then); err != nil {
			return err
		}
		if s.Else != nil {
			f.line("else {")
			if err := f.stmt(s.Else); err != nil {
				return err
			}
			f.line("}")
		}
	case *ir.While:
		return f.loop(nil, s.Cond, nil, s.Body)
	case *ir.For:
		return f.loop(s.Init, s.Cond, s.Post, s.Body)
	case *ir.Break:
		f.line("break;")
	case *ir.Continue:
		if f.continueAt == "" {
			f.line("continue;")
		} else {
			f.line("goto %s;", f.continueAt)
		}
	default:
		return boardError(f.site, "statement %T is unsupported on %s", s, f.board.ID)
	}
	return nil
}

func (f *function) loop(init ir.Stmt, cond ir.Expr, post ir.Stmt, body *ir.Block) error {
	outer := f.continueAt
	defer func() { f.continueAt = outer }()
	f.continueAt = ""
	if post != nil {
		f.continueAt = f.next("post")
	}
	f.line("{")
	if err := f.stmt(init); err != nil {
		return err
	}
	f.line("while (1) {")
	if cond != nil {
		x, err := f.value(cond)
		if err != nil {
			return err
		}
		f.line("if (!%s) break;", x)
	}
	if err := f.stmt(body); err != nil {
		return err
	}
	if post != nil {
		f.line("%s: ;", f.continueAt)
		if err := f.stmt(post); err != nil {
			return err
		}
	}
	f.line("} }")
	return nil
}

// value materializes each operand in RuneScript's evaluation order.
func (f *function) value(e ir.Expr) (string, error) {
	t := cType(e.Type())
	if wide(e) {
		t = "int64_t"
	}
	if t == "" || t == "void" {
		return "", boardError(f.site, "value of type %s is unsupported on %s", e.Type(), f.board.ID)
	}
	x, err := f.expr(e)
	if err != nil {
		return "", err
	}
	tmp := f.next("t")
	f.line("%s %s = %s;", t, tmp, x)
	return tmp, nil
}

func wide(e ir.Expr) bool {
	a, ok := e.(*ir.Arith)
	return ok && a.Wide
}

func (f *function) expr(e ir.Expr) (string, error) {
	switch e := e.(type) {
	case *ir.RequireValue:
		// The supported scalar subset rejects every producer of null.
		return f.expr(e.X)
	case *ir.Null, *ir.IsNull:
		return "", boardError(f.site, "typed nulls are unsupported on %s", f.board.ID)
	case *ir.IntConst:
		if t := cType(e.T); t != "" {
			return fmt.Sprintf("(%s)%dLL", t, e.Value), nil
		}
	case *ir.BoolConst:
		if e.Value {
			return "1", nil
		}
		return "0", nil
	case *ir.Load:
		return varName(e.Var), nil
	case *ir.Not:
		x, err := f.value(e.X)
		return "!" + x, err
	case *ir.Compare:
		return f.binary(e.Op.String(), e.X, e.Y)
	case *ir.Bits:
		return f.binary(e.Op.String(), e.X, e.Y)
	case *ir.Complement:
		x, err := f.value(e.X)
		return "~" + x, err
	case *ir.Logic:
		x, err := f.value(e.X)
		if err != nil {
			return "", err
		}
		test := x
		if e.Op == ir.OpOr {
			test = "!" + x
		}
		f.line("if (%s) {", test)
		y, err := f.value(e.Y)
		if err != nil {
			return "", err
		}
		f.line("%s = %s; }", x, y)
		return x, nil
	case *ir.Arith:
		return f.arith(e)
	case *ir.CallFunc:
		name, err := f.compile(e.Func, e.Site)
		if err != nil {
			return "", err
		}
		args := make([]string, len(e.Args))
		for i, arg := range e.Args {
			if args[i], err = f.value(arg); err != nil {
				return "", err
			}
		}
		return name + "(" + strings.Join(args, ", ") + ")", nil
	case *ir.CallNative:
		return f.native(e)
	case *ir.CallExtern:
		return "", boardError(e.Site, "JavaScript extern %q is unsupported on %s", e.Extern.Name, f.board.ID)
	case *ir.Trace:
		return "", boardError(f.site, "trace is unsupported on %s (no console runtime)", f.board.ID)
	}
	return "", boardError(f.site, "expression %T is unsupported on %s", e, f.board.ID)
}

func (f *function) binary(op string, a, b ir.Expr) (string, error) {
	x, err := f.value(a)
	if err != nil {
		return "", err
	}
	y, err := f.value(b)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%s %s %s", x, op, y), nil
}

func (f *function) arith(e *ir.Arith) (string, error) {
	if cType(e.T) == "" || (e.Op != ir.OpAdd && e.Op != ir.OpSub) {
		return "", boardError(e.Site, "arithmetic %s on %s is unsupported on %s", e.Op, e.T, f.board.ID)
	}
	x, err := f.value(e.X)
	if err != nil {
		return "", err
	}
	y, err := f.value(e.Y)
	if err != nil {
		return "", err
	}
	op := "add"
	if e.Op == ir.OpSub {
		op = "sub"
	}
	tmp := f.next("ar")
	f.line("int64_t %s;", tmp)
	f.line("if (__builtin_%s_overflow((int64_t)%s, (int64_t)%s, &%s)) rune_fault(1);", op, x, y, tmp)
	if e.Wide {
		return tmp, nil
	}
	if e.T.Kind == types.Signed {
		f.line("if (%s < -2147483648LL || %s > 2147483647LL) rune_fault(1);", tmp, tmp)
	} else {
		f.line("if (%s < 0 || %s > 4294967295LL) rune_fault(1);", tmp, tmp)
	}
	return fmt.Sprintf("(%s)%s", cType(e.T), tmp), nil
}
