package jsgen

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/AurielSolaris/runescript/internal/diagnostics"
	"github.com/AurielSolaris/runescript/internal/ir"
	"github.com/AurielSolaris/runescript/internal/types"
	"github.com/AurielSolaris/runescript/stdlib"
)

// ---- expressions ----

// JavaScript precedence levels used here, lowest first.
const (
	precLowest = iota
	precAssign // also arrow functions
	precOr
	precAnd
	precEquality
	precRelational
	precUnary
	precCall // calls and primary expressions
)

var compareOps = map[string]struct {
	js   string
	prec int
}{
	"==": {"===", precEquality}, "!=": {"!==", precEquality},
	"<": {"<", precRelational}, "<=": {"<=", precRelational},
	">": {">", precRelational}, ">=": {">=", precRelational},
}

var arithHelpers = map[string]string{"+": "add", "-": "sub", "*": "mul", "/": "div", "%": "mod"}

// expr renders e, parenthesized if its precedence is below min.
func (g *gen) expr(e ir.Expr, min int) string {
	s, prec := g.exprPrec(e)
	if prec < min {
		return "(" + s + ")"
	}
	return s
}

func (g *gen) exprPrec(e ir.Expr) (string, int) {
	switch e := e.(type) {
	case *ir.Null:
		return "null", precCall
	case *ir.IsNull:
		return "(" + g.expr(e.X, precAssign) + " === null)", precCall
	case *ir.RequireValue:
		return fmt.Sprintf("%s(%s, %d)", g.use("requireValue"), g.expr(e.X, precAssign), g.site(e.Site)), precCall
	case *ir.IntConst:
		s := types.Big(e.T, e.Value).String()
		if types.IsWide(e.T) {
			s += "n" // a BigInt
		}
		if strings.HasPrefix(s, "-") {
			return s, precUnary
		}
		return s, precCall
	case *ir.StringConst:
		if !utf8.ValidString(e.Value) {
			// The lexer accepts only UTF-8 source, and no operation makes
			// a string invalid.
			panic(fmt.Sprintf("jsgen: internal compiler error: string at %s is not valid UTF-8", e.Span.Start))
		}
		return quote(e.Value), precCall
	case *ir.BoolConst:
		return strconv.FormatBool(e.Value), precCall
	case *ir.StructLit:
		// Keys in source order, so the values are evaluated in that order.
		parts := make([]string, len(e.Inits))
		for i, in := range e.Inits {
			parts[i] = fieldKey(e.T.Fields[in.Index].Name) + ": " + g.expr(in.Value, precAssign)
		}
		return "({" + strings.Join(parts, ", ") + "})", precCall
	case *ir.GetField:
		return g.expr(e.X, precCall) + "." + fieldKey(e.X.Type().Fields[e.Index].Name), precCall
	case *ir.ObjectGet:
		return g.expr(e.X, precCall) + "." + fieldKey(e.X.Type().Fields[e.Index].Name), precCall
	case *ir.ObjectNew:
		parts := make([]string, len(e.Fields))
		for i, x := range e.Fields {
			parts[i] = g.expr(x, precAssign)
		}
		return "new " + g.class(e.T) + "(" + strings.Join(parts, ", ") + ")", precCall
	case *ir.WithField:
		return fmt.Sprintf("%s(%s, %s, %s)", g.use("withField"), g.expr(e.X, precAssign),
			quote(fieldKey(e.X.Type().Fields[e.Index].Name)), g.expr(e.Value, precAssign)), precCall
	case *ir.SetLit:
		parts := make([]string, len(e.Elems))
		for i, x := range e.Elems {
			parts[i] = g.expr(x, precAssign)
		}
		return fmt.Sprintf("%s([%s], %d)", g.use("setNew"), strings.Join(parts, ", "), g.site(e.Site)), precCall
	case *ir.SetCall:
		if e.Method == "append" {
			return fmt.Sprintf("%s(%s, %s, %d)", g.use("setAppend"), g.expr(e.X, precAssign), g.expr(e.Value, precAssign), g.site(e.Site)), precCall
		}
		return g.expr(e.X, precCall) + ".has(" + g.expr(e.Value, precAssign) + ")", precCall
	case *ir.ArrayLit:
		parts := make([]string, len(e.Elems))
		for i, x := range e.Elems {
			parts[i] = g.expr(x, precAssign)
		}
		return "[" + strings.Join(parts, ", ") + "]", precCall
	case *ir.Index:
		return fmt.Sprintf("%s(%s, %s, %d)", g.use("aget"), g.expr(e.X, precAssign), g.expr(e.I, precAssign), g.site(e.Site)), precCall
	case *ir.IndexOld:
		return "$o", precCall
	case *ir.ArrayLen:
		return g.expr(e.X, precCall) + ".length", precCall
	case *ir.ArrayPush:
		return g.expr(e.X, precCall) + ".push(" + g.expr(e.V, precAssign) + ")", precCall
	case *ir.ArrayPop:
		return fmt.Sprintf("%s(%s, %d)", g.use("apop"), g.expr(e.X, precAssign), g.site(e.Site)), precCall
	case *ir.ArrayCall:
		return g.arrayCall(e), precCall
	case *ir.CharConst:
		// A char is its code point; the comment shows the character.
		return fmt.Sprintf("%d /* %s */", e.Value, charComment(e.Value)), precCall
	case *ir.FloatConst:
		var s string
		switch {
		case math.IsNaN(e.Value):
			return "NaN", precCall
		case math.IsInf(e.Value, 1):
			return "Infinity", precCall
		case math.IsInf(e.Value, -1):
			s = "-Infinity"
		default:
			s = strconv.FormatFloat(e.Value, 'g', -1, 64) // exact: the shortest decimal that reads back
		}
		if strings.HasPrefix(s, "-") {
			return s, precUnary
		}
		return s, precCall
	case *ir.Neg:
		x := g.expr(e.X, precUnary)
		if strings.HasPrefix(x, "-") {
			x = "(" + x + ")"
		}
		return "-" + x, precUnary
	case *ir.Convert:
		if e.To.Kind == types.Class {
			return g.expr(e.X, precAssign), precAssign
		}
		return fmt.Sprintf("%s(%s, %s, %s, %s, %d)", g.use("cast"), g.expr(e.X, precAssign),
			quote(kindCode(e.X.Type())), quote(kindCode(e.To)), quote(e.To.Name), g.site(e.Site)), precCall
	case *ir.NewError:
		msg, id := `""`, "0"
		if e.Message != nil {
			msg = g.expr(e.Message, precAssign)
		}
		if e.ID != nil {
			id = g.expr(e.ID, precAssign)
		}
		return fmt.Sprintf("%s(%s, %s, %s)", g.use("newError"), quote(e.T.Name), msg, id), precCall
	case *ir.FloatTest:
		// Through the runtime: a user function may be called isNaN.
		return g.use(e.Name) + "(" + g.expr(e.X, precAssign) + ")", precCall
	case *ir.Field:
		if e.X.Type().Kind == types.Opaque {
			switch e.Name {
			case "detail", "touchCount", "changedTouchCount", "text", "message", "filename":
				return g.use("eventDetail") + "(" + g.expr(e.X, precAssign) + ", " + quote(e.Name) + ")", precCall
			case "value", "checked", "selectionStart", "selectionEnd":
				fallback := map[string]string{"value": `""`, "checked": "false", "selectionStart": "-1", "selectionEnd": "-1"}[e.Name]
				return g.use("inputField") + "(" + g.expr(e.X, precAssign) + ", " + quote(e.Name) + ", " + fallback + ")", precCall
			}
		}

		return g.expr(e.X, precCall) + "." + e.Name, precCall
	case *ir.Load:
		return g.vname(e.Var), precCall
	case *ir.StaticGet:
		helper := "staticGet"
		waits := g.async != nil && g.async.functions[e.Init]
		if waits {
			helper = "staticGetAsync"
		}
		call := fmt.Sprintf("%s(%s, %d)", g.use(helper), g.funcName(e.Init), g.site(e.Site))
		if waits {
			return "(await " + call + ").value", precCall
		}
		return call, precCall
	case *ir.BoundMethod:
		return g.funcName(e.Func) + ".bind(null, " + g.expr(e.Receiver, precAssign) + ")", precCall
	case *ir.FuncRef:
		return g.funcName(e.Func), precCall
	case *ir.Lambda:
		return g.lambda(e.Func), precAssign
	case *ir.Arith:
		if e.T.Kind == types.Float {
			// JavaScript's own IEEE arithmetic; float32 rounds the result.
			op := g.expr(e.X, precUnary) + " " + e.Op.String() + " " + g.expr(e.Y, precUnary)
			if e.T.Bits == 32 {
				return "Math.fround(" + op + ")", precCall
			}
			return "(" + op + ")", precCall
		}
		if e.T.Bits != 0 { // an explicit width: numbers, or BigInts for 64 bits
			h := "arN"
			if types.IsWide(e.T) {
				h = "arW"
			}
			return fmt.Sprintf("%s(%s, %s, %s, %s, %d)", g.use(h), quote(e.Op.String()), g.expr(e.X, precAssign), g.expr(e.Y, precAssign),
				quote(kindCode(e.T)), g.site(e.Site)), precCall
		}
		if e.Wide || isWide(e.X) || isWide(e.Y) {
			// An intermediate result, or an operation on one (OQ-NUM-01).
			k := "w"
			if !e.Wide {
				k = kindCode(e.T)
			}
			return fmt.Sprintf("%s(%s, %s, %s, %s, %d)", g.use("ga"), quote(e.Op.String()), g.expr(e.X, precAssign), g.expr(e.Y, precAssign),
				quote(k), g.site(e.Site)), precCall
		}
		suffix := "I"
		if e.T.Kind == types.Unsigned {
			suffix = "U"
		}
		h := g.use(arithHelpers[e.Op.String()] + suffix)
		return fmt.Sprintf("%s(%s, %s, %d)", h, g.expr(e.X, precAssign), g.expr(e.Y, precAssign), g.site(e.Site)), precCall
	case *ir.Bits:
		// & | ^ on numbers work on 32-bit two's complement, which keeps
		// signed values of every width in range; unsigned 32-bit results
		// need >>> 0. BigInts (64-bit) are exact.
		s := g.expr(e.X, precUnary) + " " + e.Op.String() + " " + g.expr(e.Y, precUnary)
		if e.T.Kind == types.Unsigned && types.IntBits(e.T) == 32 {
			return "((" + s + ") >>> 0)", precCall
		}
		return "(" + s + ")", precCall
	case *ir.Complement:
		t := e.X.Type()
		x := "~" + g.expr(e.X, precUnary)
		switch bits := types.IntBits(t); {
		case t.Kind == types.Signed:
			return x, precUnary
		case bits == 64:
			return "(" + x + " & 0xFFFFFFFFFFFFFFFFn)", precCall
		case bits == 32:
			return "(" + x + " >>> 0)", precCall
		default:
			return fmt.Sprintf("(%s & 0x%X)", x, 1<<bits-1), precCall
		}
	case *ir.Shift:
		return fmt.Sprintf("%s(%s, %s, %s, %s, %d)", g.use("shift"), quote(e.Op.String()), g.expr(e.X, precAssign), g.expr(e.Count, precAssign),
			quote(kindCode(e.X.Type())), g.site(e.Site)), precCall
	case *ir.Concat:
		// Every part is a string, so JavaScript's + concatenates.
		parts := make([]string, len(e.Parts))
		for i, p := range e.Parts {
			parts[i] = g.expr(p, precUnary)
		}
		if len(parts) == 1 {
			return parts[0], precUnary
		}
		return "(" + strings.Join(parts, " + ") + ")", precCall
	case *ir.Compare:
		if e.X.Type().Kind == types.Struct {
			eq := g.use("structEq") + "(" + g.expr(e.X, precAssign) + ", " + g.expr(e.Y, precAssign) + ")"
			if e.Op == ir.OpNotEqual {
				return "!" + eq, precUnary
			}
			return eq, precCall
		}
		op := compareOps[e.Op.String()]
		// Both sides use op.prec+1, so a chain such as a == b == c keeps
		// explicit parentheses.
		return g.expr(e.X, op.prec+1) + " " + op.js + " " + g.expr(e.Y, op.prec+1), op.prec
	case *ir.Logic:
		prec := precAnd
		if e.Op == ir.OpOr {
			prec = precOr
		}
		return g.expr(e.X, prec) + " " + e.Op.String() + " " + g.expr(e.Y, prec+1), prec
	case *ir.Not:
		return "!" + g.expr(e.X, precUnary), precUnary
	case *ir.CallFunc:
		return g.awaitResult(g.funcName(e.Func)+g.args(e.Args, e.Site), g.async != nil && g.async.functions[e.Func]), precCall
	case *ir.CallValue:
		return g.awaitResult(g.expr(e.Callee, precCall)+g.args(e.Args, e.Site), g.async != nil && g.async.valueSuspends(e.Callee)), precCall
	case *ir.CallNative:
		if e.Func.Package == "async" {
			return g.asyncCall(e), precCall
		}
		if pkg := stdlib.Lookup(e.Func.Package); pkg != nil && pkg.NoJavaScript {
			g.diags = append(g.diags, diagnostics.New(diagnostics.TargetNoJavaScript, e.Site,
				"std:%s is unavailable on JavaScript and web targets", pkg.Path).WithHelp("run this program with runescript run"))
			return "null", precCall
		}
		if e.Func.Package == "markdown" {
			lit, ok := e.Args[0].(*ir.StringConst)
			if !ok {
				g.diags = append(g.diags, diagnostics.New(diagnostics.TargetNeedsLiteral, e.Site, "markdown.%s requires a string literal on JavaScript and web targets", e.Func.Name).WithHelp("pass the Markdown source directly or use runescript run for dynamic input"))
				return "null", precCall
			}
			// Execute the same pure renderer as the VM. Emit only its result.
			switch value := e.Func.Impl([]any{lit.Value}).(type) {
			case string:
				return quote(value), precCall
			case []string:
				for i, s := range value {
					value[i] = quote(s)
				}
				return "[" + strings.Join(value, ", ") + "]", precCall
			default:
				panic("unsupported Markdown result")
			}
		}
		g.native(e.Func.Name)
		switch e.Func.JSName {
		case "streamOpen", "streamReadFile", "streamClose":
			g.stdPkgs["fs"] = true
		}
		// The runtime range-checks int and uint (32-bit) results, as the
		// interpreter does. A 64-bit result is a BigInt that cannot be out
		// of range; no std function returns another explicit width.
		result := "null"
		switch r := e.Func.Result; {
		case r.Kind == types.Signed && (r.Bits == 0 || r.Bits == 32):
			result = `"int"`
		case r.Kind == types.Unsigned && (r.Bits == 0 || r.Bits == 32):
			result = `"uint"`
		case (r.Kind == types.Signed || r.Kind == types.Unsigned) && r.Bits != 64:
			panic(fmt.Sprintf("jsgen: no range check for %s.%s's result type %s", e.Pkg, e.Func.Name, r))
		}
		parts := []string{strconv.Itoa(g.site(e.Site)), quote(e.Pkg + "." + e.Func.Name), result,
			g.use("std") + "." + e.Func.Package + "." + e.Func.JSName}
		g.stdPkgs[e.Func.Package] = true
		g.stdMethods[e.Func.Package+"."+e.Func.JSName] = true
		site := g.site(e.Site)
		for _, a := range e.Args {
			if a.Type().Kind == types.Func {
				g.checkSyncCallback(a, e.Site)
				// A RuneScript function value takes a trailing call site;
				// the library calls it with the character only.
				parts = append(parts, fmt.Sprintf("%s((%s), %d)", g.use("nativeCallback"), g.expr(a, precAssign), site))
				continue
			}
			parts = append(parts, g.expr(a, precAssign))
		}
		return g.use("native") + "(" + strings.Join(parts, ", ") + ")", precCall
	case *ir.CallExtern:
		x := e.Extern
		if x.Type.Result.Kind == types.Class {
			check := fmt.Sprintf("(value, bad) => %s(value, %d, bad)", g.use("externObjectResult"), g.objectTypeIDs[x.Type.Result])
			return g.externCall(e, check), precCall
		}
		kind := "v"
		switch r := x.Type.Result; r.Kind {
		case types.Void:
		case types.Error:
			kind = r.Name
		default:
			kind = kindCode(r)
		}
		return g.externCall(e, quote(kind)), precCall
	case *ir.Template:
		return g.template(e), precCall
	case *ir.NewSignal:
		if e.T.Kind == types.Computed {
			return g.use("computed") + "(" + g.expr(e.Init, precAssign) + ", " + strconv.Itoa(g.site(e.Site)) + ")", precCall
		}
		return g.use("signal") + "(" + g.expr(e.Init, precAssign) + ")", precCall
	case *ir.SignalGet:
		return g.expr(e.X, precCall) + ".get()", precCall
	case *ir.SignalSet:
		return g.expr(e.X, precCall) + ".set(" + g.expr(e.Value, precAssign) + ")", precCall
	case *ir.BrowserCall:
		var args []string
		for i, a := range e.Args {
			if i == 0 && e.Receiver != nil {
				continue
			}
			args = append(args, g.expr(a, precAssign))
		}
		if e.Receiver != nil {
			if e.Name == "get" || len(e.Receiver.OpaqueArgs) > 0 {
				args = append(args, strconv.Itoa(g.site(e.Site)))
			}
			return g.expr(e.Args[0], precCall) + "." + e.Name + "(" + strings.Join(args, ", ") + ")", precCall
		}
		args = append(args, strconv.Itoa(g.site(e.Site)))
		return g.use(e.Name) + "(" + strings.Join(args, ", ") + ")", precCall
	case *ir.RenderApp:
		return g.use("renderApp") + "(" + g.expr(e.Component, precAssign) + ", " + g.expr(e.Selector, precAssign) + ", " +
			strconv.Itoa(g.site(e.Site)) + ")", precCall
	case *ir.Trace:
		parts := make([]string, len(e.Args))
		for i, a := range e.Args {
			parts[i] = g.expr(a, precAssign)
			if t := a.Type(); t.Kind == types.Float && t.Bits == 32 {
				parts[i] = g.use("showNullable") + "(" + parts[i] + ", " + g.use("f32str") + ")"
			} else if t.Kind == types.Char {
				parts[i] = g.use("showNullable") + "(" + parts[i] + ", String.fromCodePoint)"
			} else if t.Kind == types.Struct {
				parts[i] = g.formatter(t) + "(" + parts[i] + ")"
			} else if t.Kind == types.Class {
				parts[i] = g.use("showNullable") + "(" + parts[i] + ", () => " + quote("[object "+t.Name+"]") + ")"
			}
		}
		return g.use("trace") + "(" + strings.Join(parts, ", ") + ")", precCall
	}
	panic(fmt.Sprintf("jsgen: unexpected expression %T", e))
}

// args renders a RuneScript call's argument list: the arguments, then the
// call site.
func (g *gen) args(args []ir.Expr, site ir.Span) string {
	return "(" + g.callArgs(args, site) + ")"
}

func (g *gen) callArgs(args []ir.Expr, site ir.Span) string {
	parts := make([]string, 0, len(args)+1)
	for _, a := range args {
		parts = append(parts, g.expr(a, precAssign))
	}
	parts = append(parts, strconv.Itoa(g.site(site)))
	return strings.Join(parts, ", ")
}

// native records which Unicode tables a standard library call needs.
func (g *gen) native(name string) {
	switch name {
	case "toUpper":
		g.tables["upper"] = true
	case "toLower":
		g.tables["lower"] = true
	case "toTitle":
		g.tables["title"] = true
	case "equalFold":
		g.tables["fold"] = true
	}
}

// lambda renders an arrow function. Its body is emitted at the current
// indentation, so the arrow spans several lines.

func (g *gen) lambda(f *ir.Func) string {
	defer g.enterFunc()()
	ps := g.params(f)
	saved, pending := g.b, g.pending
	g.b, g.pending = strings.Builder{}, ""
	g.indent++
	g.funcBody(f)
	g.indent--
	body := g.b.String()
	g.b, g.pending = saved, pending
	return fmt.Sprintf("%s(%s) => {\n%s%s}", g.asyncPrefix(f), ps, body, strings.Repeat("  ", g.indent))
}

func isWide(e ir.Expr) bool {
	a, ok := e.(*ir.Arith)
	return ok && a.Wide
}

// arrayCall emits an array method (ir.ArrayCall) as a call of its runtime
// helper: the array, then the arguments, then the site.
func (g *gen) arrayCall(e *ir.ArrayCall) string {
	args := []string{g.expr(e.X, precAssign)}
	for _, a := range e.Args {
		if e.Method == "sort" {
			g.checkSyncCallback(a, e.Site)
		}
		args = append(args, g.expr(a, precAssign))
	}
	elem := e.X.Type().Elem
	helper := map[string]string{
		"insert": "ainsert", "removeAt": "aremove", "slice": "aslice",
		"indexOf": "aindex", "contains": "aindex", "reverse": "areverse", "sort": "asort",
	}[e.Method]
	switch e.Method {
	case "indexOf", "contains":
		eq := "null" // ===
		if elem.Kind == types.Struct {
			eq = g.use("structEq")
		}
		args = append(args, eq)
	case "sort":
		if len(e.Args) == 0 {
			less := "null" // <
			if elem.Kind == types.String {
				less = g.use("strLess")
			}
			args = append(args, less)
		}
	}
	call := g.use(helper) + "(" + strings.Join(append(args, strconv.Itoa(g.site(e.Site))), ", ") + ")"
	if e.Method == "contains" {
		return "(" + call + " >= 0)"
	}
	return call
}
