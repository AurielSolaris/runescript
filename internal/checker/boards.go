package checker

import (
	"strings"

	"github.com/AurielSolaris/runescript/internal/ast"
	"github.com/AurielSolaris/runescript/internal/boards"
	"github.com/AurielSolaris/runescript/internal/diagnostics"
)

type BoardSelection struct {
	ID   string
	Site diagnostics.Span
	Call *ast.CallExpr
}

func (c *checker) boardSelection() {
	var first *ast.CallExpr
	if body := c.info.Entry.Body; len(body.Stmts) != 0 {
		if stmt, ok := body.Stmts[0].(*ast.ExprStmt); ok {
			first = stmt.Call
		}
	}
	for call, f := range c.info.Natives {
		if f.Package != "boards" || f.Name != "compile" {
			continue
		}
		if call != first {
			c.errorf(diagnostics.TargetBoard, call.Span, "boards.compile must appear once as the first statement of main")
			continue
		}
		arg := unparen(call.Args[0])
		id, ok := c.info.StringConsts[arg]
		if literal, isLiteral := arg.(*ast.StringLit); isLiteral {
			id, ok = literal.Value, true
		}
		if !ok {
			c.errorf(diagnostics.TargetBoard, arg.NodeSpan(), "boards.compile requires a constant board ID")
			continue
		}
		if _, ok := boards.Lookup(id); !ok {
			c.errorf(diagnostics.TargetBoard, arg.NodeSpan(), "unknown board %q (supported: %s)", id, strings.Join(boards.IDs(), ", "))
			continue
		}
		c.info.Board = &BoardSelection{ID: id, Site: call.Span, Call: call}
	}
}

// NonBoardDiagnostics rejects hardware operations before a host backend runs.
func (info *Info) NonBoardDiagnostics() []*diagnostics.Diagnostic {
	if info.Board != nil {
		return []*diagnostics.Diagnostic{diagnostics.New(diagnostics.TargetBoard, info.Board.Site,
			"program declares board target %q", info.Board.ID).WithHelp("compile with `runescript build --target board`")}
	}
	var ds []*diagnostics.Diagnostic
	for call, f := range info.Natives {
		if f.BoardOnly {
			ds = append(ds, diagnostics.New(diagnostics.TargetBoard, call.Span,
				"%s.%s requires a board build", f.Package, f.Name).
				WithHelp("compile with `runescript build --target board --board <id>`"))
		}
	}
	return diagnostics.SortByPosition(ds)
}
