// Package jsgen compiles RuneScript IR to a JavaScript module. The module
// uses only ES2015 plus BigInt, ??, and ES modules (OQ-JS-07).
//
// Type safety is preserved in two layers:
//
//   - Static: the checker accepted the program, and ir.Verify re-checks the
//     IR's types before anything is emitted. Types are then erased: a
//     well-typed program cannot store a value of the wrong type, so the
//     generated code needs no tag checks on variables or parameters.
//   - Dynamic: wherever JavaScript's semantics differ from RuneScript's,
//     the generated code calls the runtime (runtime.js) instead of using
//     the JavaScript operator: integer arithmetic is range-checked and
//     traps instead of producing doubles, division truncates, division by
//     zero is an error, call depth is limited, and std:string works in
//     UTF-8 byte offsets.
//   - Boundary: values returned by extern (JavaScript) functions are
//     checked against their declared types when they cross into
//     RuneScript, since JavaScript code is not type-checked.
//
// Runtime errors carry the same diagnostic codes, messages, and source
// positions as the interpreter's.
package jsgen

import (
	"crypto/sha256"
	_ "embed"
	"encoding/json"
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/AurielSolaris/runescript/internal/conv"
	"github.com/AurielSolaris/runescript/internal/diagnostics"
	"github.com/AurielSolaris/runescript/internal/ir"
	"github.com/AurielSolaris/runescript/internal/jshost"
	"github.com/AurielSolaris/runescript/internal/runtime"
	"github.com/AurielSolaris/runescript/internal/types"
)

//go:embed runtime.js
var runtimeJS string

// Options configures code generation.
type Options struct {
	// Version is the compiler version recorded in the output's header.
	Version string
	// SourceMap asks for a source map (see GenerateMap). The module then
	// ends with a sourceMappingURL comment naming MapURL, or holding the
	// map itself when MapURL is "".
	SourceMap bool
	MapURL    string
	// File is the generated file's name, recorded in the map.
	File string
	// SourcePath, if not nil, turns a source file's name (as diagnostics
	// show it) into the path the map records, e.g. relative to the map.
	SourcePath func(name string) string
	// RuntimePrefix imports a separate runtime module from this URL prefix.
	// An empty prefix keeps the runtime inline.
	RuntimePrefix string
	// ImportPath remaps extern module specifiers when relocating the output.
	ImportPath func(specifier string) string
	// BrowserEntry starts the program in the browser and omits the Node launcher.
	BrowserEntry bool
	ExtractCSS   bool
}

// Output is a generated module and, if asked for, its source map.
type Output struct {
	JS          []byte
	Map         []byte
	RuntimeFile string
	Runtime     []byte
	CSS         []byte
}

// Generate compiles p to a JavaScript module. Diagnostics report programs
// the JavaScript target cannot represent; err reports an internal compiler
// error.
func Generate(p *ir.Program, opts Options) (out []byte, diags []*diagnostics.Diagnostic, err error) {
	o, diags, err := GenerateMap(p, opts)
	return o.JS, diags, err
}

// GenerateMap is Generate, also returning the source map when
// opts.SourceMap is set. The map points each generated statement and
// function at the RuneScript source it came from.
func GenerateMap(p *ir.Program, opts Options) (out Output, diags []*diagnostics.Diagnostic, err error) {
	if err := ir.Verify(p); err != nil {
		return Output{}, nil, err
	}
	live := reachable(p.Entry)
	g := &gen{indent: 1, liveFuncs: live.funcs, sites: map[diagnostics.Pos]int{}, files: map[*diagnostics.Source]int{},
		helpers: map[string]bool{}, tables: map[string]bool{}, stdPkgs: map[string]bool{}, stdMethods: map[string]bool{},
		formatters: map[*types.Type]string{}, classes: map[*types.Type]string{}, vnames: map[*ir.Var]string{}}
	pkgs := map[string]bool{}
	for _, f := range p.Funcs {
		pkgs[f.Pkg] = true
	}
	if opts.SourceMap {
		g.sourceMap, g.spans = true, p.Spans
	}
	if opts.ExtractCSS {
		g.styles = map[string]string{}
	}
	g.name(p.Funcs, len(pkgs) > 1)
	g.externNames(p.Externs, live.externs)
	for _, f := range p.Funcs {
		if live.funcs[f] {
			g.funcDecl(f)
		}
	}
	if len(g.diags) > 0 {
		return Output{}, g.diags, nil
	}
	entrySite := g.site(p.EntrySite)
	runtime := g.runtimeSource()
	if opts.RuntimePrefix != "" {
		runtime += "\nexport { createRuntime, RuneScriptError };\n"
		hash := sha256.Sum256([]byte(runtime))
		out.RuntimeFile = fmt.Sprintf("runtime-%x.js", hash[:12])
		out.Runtime = []byte(runtime)
	}
	js := g.module(p, opts, entrySite, runtime, out.RuntimeFile)
	out.CSS = []byte(g.css.String())
	if !opts.SourceMap {
		out.JS = []byte(js)
		return out, nil, nil
	}
	js, maps := unmark(js, g.marks)
	m := buildMap(maps, opts.File, opts.SourcePath)
	url := opts.MapURL
	if url == "" {
		url = inlineMapURL(m)
	}
	out.JS, out.Map = []byte(js+"//# sourceMappingURL="+url+"\n"), m
	return out, nil, nil
}

// Runtime returns the runtime with every section and table present. It is
// used to test the runtime directly.
func Runtime() string {
	return fillRuntime(map[string]bool{"upper": true, "lower": true, "title": true, "fold": true},
		sections(runtimeJS, sectionNames)) + "\nconst $rt = createRuntime();\n"
}

// helperSections names the optional runtime section (runtime.js,
// `//@section`) each helper lives in. A program gets a section only if it
// uses one of its helpers, so scripts carry no DOM or extern code: the web
// support is a layer on top of the scripting language, not part of it.
var helperSections = map[string]string{
	"ext":    "extern",
	"signal": "dom", "el": "dom", "text": "dom", "attr": "dom", "bindText": "dom",
	"bindNode": "dom", "bindAttr": "dom", "on": "dom", "when": "dom", "each": "dom", "renderApp": "dom",
}

// sections removes the optional runtime sections not in keep, and the
// section markers themselves.
func sections(src string, keep map[string]bool) string {
	var out strings.Builder
	skip, open := false, false
	for _, line := range strings.SplitAfter(src, "\n") {
		t := strings.TrimSpace(line)
		switch {
		case strings.HasPrefix(t, "//@section "):
			if open {
				panic("jsgen: nested runtime section")
			}
			name := strings.TrimPrefix(t, "//@section ")
			if _, ok := sectionNames[name]; !ok {
				panic("jsgen: unknown runtime section " + name)
			}
			skip, open = !keep[name], true
		case t == "//@end":
			skip, open = false, false
		case !skip:
			out.WriteString(line)
		}
	}
	if open {
		panic("jsgen: unterminated runtime section")
	}
	return out.String()
}

var sectionNames = map[string]bool{"extern": true, "dom": true, "string": true, "math": true,
	"host": true, "io": true, "process": true, "fs": true, "path": true, "json": true,
	"csv": true, "matrix": true, "semver": true}

// hostPackages are the std packages that use the program's environment,
// in the runtime's host section.
var hostPackages = []string{"io", "process", "fs", "path"}

type gen struct {
	b          strings.Builder
	indent     int
	sites      map[diagnostics.Pos]int
	order      []diagnostics.Pos
	files      map[*diagnostics.Source]int // index in the module's file table
	names      []string                    // the file table
	liveFuncs  map[*ir.Func]bool
	fnames     map[*ir.Func]string // JavaScript names of top-level functions
	helpers    map[string]bool     // runtime members used, e.g. "addI"
	tables     map[string]bool     // Unicode tables used, e.g. "upper"
	stdMethods map[string]bool     // selected standard-library JS methods
	stdPkgs    map[string]bool     // standard library packages called, e.g. "string"
	// formatters are the trace formatters of struct types, and classes the
	// JavaScript classes of RuneScript classes, defined in fmts.
	formatters map[*types.Type]string
	classes    map[*types.Type]string
	fmts       strings.Builder
	styles     map[string]string
	css        strings.Builder
	tmps       int // template node variables so far
	diags      []*diagnostics.Diagnostic

	// imports are the JavaScript modules the program imports, in order,
	// with the namespace each is imported as. externs maps each extern to
	// the expression naming its function.
	imports []jsImport
	externs map[*ir.Extern]string
	// adapters are the host-neutral modules used, with the namespace of
	// the host module their functions are written against.
	adapters []*adapter

	// vnames are the JavaScript names of variables, and taken counts the
	// variables of the current function that have each name.
	vnames map[*ir.Var]string
	taken  map[string]int

	// Source maps: spans locates IR statements in the source, marks are
	// the positions markers refer to, and pending is the marker that the
	// next line written starts with (see sourcemap.go).
	sourceMap bool
	spans     map[ir.Stmt]diagnostics.Span
	marks     []diagnostics.Pos
	pending   string
}

type jsImport struct {
	module, ns string
	bound      bool // a reachable call uses the namespace
}

type adapter struct {
	module *jshost.Module
	name   string // the adapter object, e.g. "$r0"
	host   string // the imported host module's namespace, e.g. "$h0"
	funcs  []*jshost.Func
}

func (g *gen) line(format string, args ...any) {
	g.b.WriteString(strings.Repeat("  ", g.indent))
	g.b.WriteString(g.pending)
	g.pending = ""
	fmt.Fprintf(&g.b, format, args...)
	g.b.WriteByte('\n')
}

// site returns the index of span's start in the site table.
func (g *gen) site(span diagnostics.Span) int {
	if i, ok := g.sites[span.Start]; ok {
		return i
	}
	i := len(g.order)
	g.sites[span.Start] = i
	g.order = append(g.order, span.Start)
	if f := span.Start.File; f != nil {
		if _, ok := g.files[f]; !ok {
			g.files[f] = len(g.names)
			g.names = append(g.names, f.Name)
		}
	}
	return i
}

// name chooses the JavaScript names of top-level functions. When the
// program has several packages they are named pkg$name (org$x$geom$area).
// Private functions of different files may share a name; the second one
// becomes name$2, and so on. RuneScript names never contain '$', so these
// names cannot collide with each other or with nested functions and
// variables.
func (g *gen) name(funcs []*ir.Func, qualify bool) {
	g.fnames = map[*ir.Func]string{}
	used := map[string]int{}
	for _, f := range funcs {
		name := jsName(f.Name)
		if qualify {
			name = strings.ReplaceAll(f.Pkg, ".", "$") + "$" + f.Name
		}
		used[name]++
		if n := used[name]; n > 1 {
			name += "$" + strconv.Itoa(n)
		}
		g.fnames[f] = name
	}
}

// funcName is f's JavaScript name.
func (g *gen) funcName(f *ir.Func) string {
	if name, ok := g.fnames[f]; ok {
		return name
	}
	return jsName(f.Name)
}

func (g *gen) use(helper string) string {
	g.helpers[helper] = true
	return "$" + helper
}

// ---- module ----

func (g *gen) module(p *ir.Program, opts Options, entrySite int, runtime, runtimeFile string) string {
	var m strings.Builder
	fmt.Fprintf(&m, "// Generated by runescript %s from %s. Do not edit.\n", opts.Version, entryFile(p))
	if opts.BrowserEntry {
		m.WriteString("// Browser entry module.\n\n")
	} else {
		m.WriteString("// An ES module (ES2015 + BigInt and ??): `node <this file>` runs it;\n")
		m.WriteString("// browsers and other modules call the exported run().\n\n")
	}
	for _, im := range g.imports {
		spec := im.module
		if opts.ImportPath != nil {
			spec = opts.ImportPath(spec)
		}
		if im.bound {
			fmt.Fprintf(&m, "import * as %s from %s;\n", im.ns, quote(spec))
		} else {
			fmt.Fprintf(&m, "import %s;\n", quote(spec))
		}
	}
	if len(g.imports) > 0 {
		m.WriteString("\n")
	}
	if runtimeFile == "" {
		m.WriteString(runtime)
	} else {
		fmt.Fprintf(&m, "import { createRuntime, RuneScriptError } from %s;\n", quote(opts.RuntimePrefix+runtimeFile))
	}
	m.WriteString("\nconst $rt = createRuntime();\n")
	m.WriteString("\n// ---- program ----\n\n")
	m.WriteString("const $program = (($rt) => {\n")
	m.WriteString("  \"use strict\";\n")
	if len(g.helpers) > 0 {
		var names []string
		for h := range g.helpers {
			names = append(names, h+": $"+h)
		}
		sort.Strings(names)
		fmt.Fprintf(&m, "  const { %s } = $rt;\n", strings.Join(names, ", "))
	}
	for _, a := range g.adapters {
		fmt.Fprintf(&m, "  // %s on Node.js\n", a.module.Name)
		fmt.Fprintf(&m, "  const %s = {\n", a.name)
		for _, f := range a.funcs {
			fmt.Fprintf(&m, "    %s: %s,\n", f.Name, strings.ReplaceAll(f.Node, "$host", a.host))
		}
		m.WriteString("  };\n")
	}
	m.WriteString("\n")
	m.WriteString(g.fmts.String())
	m.WriteString(g.b.String())
	m.WriteString("\n  return {\n")
	quoted := make([]string, len(g.names))
	for i, name := range g.names {
		quoted[i] = quote(name)
	}
	fmt.Fprintf(&m, "    files: [%s],\n", strings.Join(quoted, ", "))
	m.WriteString("    // Source positions of runtime errors, as [file, line, column].\n")
	m.WriteString("    sites: [")
	for i, pos := range g.order {
		if i > 0 {
			m.WriteString(", ")
		}
		fmt.Fprintf(&m, "[%d, %d, %d]", g.files[pos.File], pos.Line, pos.Col)
	}
	m.WriteString("],\n")
	fmt.Fprintf(&m, "    main: %s,\n", g.funcName(p.Entry))
	fmt.Fprintf(&m, "    entrySite: %d,\n", entrySite)
	m.WriteString("  };\n")
	m.WriteString("})($rt);\n\n")
	if g.sourceMap {
		m.WriteString(unmapped) // the footer is not RuneScript code
	}
	m.WriteString(moduleAPI)
	if opts.BrowserEntry {
		m.WriteString("\nif (typeof document !== \"undefined\") run();\n")
	} else {
		m.WriteString(nodeLauncher)
	}
	return m.String()
}

func (g *gen) runtimeSource() string {
	keep := map[string]bool{}
	for pkg := range g.stdPkgs {
		keep[pkg] = true
	}
	for _, pkg := range hostPackages {
		if keep[pkg] {
			keep["host"] = true
		}
	}
	for h := range g.helpers {
		if sec, ok := helperSections[h]; ok {
			keep[sec] = true
		}
	}
	return fillRuntime(g.tables, linkRuntime(keep, g.helpers, g.stdMethods))
}

const moduleAPI = `export { RuneScriptError };

// RSError is the class of RuneScript error values. JavaScript called
// through extern functions receives errors as RSError objects, and may
// return or throw them: new RSError("RangeError", "message", errorID).
export const RSError = $rt.RSError;

// run executes main and returns the exit code: main's int result. A
// runtime error is thrown as a RuneScriptError. The options are the
// program's environment, all optional: stdout(text) and stderr(text), or
// trace(line) for each line of output (default: console.log);
// stdoutBytes(bytes) for binary output; stdin(),
// returning Uint8Array chunks of input and then null; args, env, cwd(),
// platform, color, fs (a Node.js-style fs module), and tempDir(). See the
// runtime's run for details.
export function run(options = {}) {
  return $rt.run($program, options);
}
`

const nodeLauncher = `
// readStdin reads the next chunk of Node.js's standard input, or null at
// its end.
function readStdin(fs) {
  const buf = new Uint8Array(65536);
  for (;;) {
    try {
      const n = fs.readSync(0, buf, 0, buf.length, null);
      return n === 0 ? null : buf.subarray(0, n);
    } catch (e) {
      if (e.code === "EOF") return null;
      if (e.code !== "EAGAIN") throw e;
      Atomics.wait(new Int32Array(new SharedArrayBuffer(4)), 0, 0, 10); // not ready yet
    }
  }
}

// Write a complete chunk in order, including when a pipe applies backpressure.
function writeStdout(fs, bytes) {
  let offset = 0;
  while (offset < bytes.length) {
    try {
      const n = fs.writeSync(1, bytes, offset, bytes.length - offset);
      if (n === 0) throw new Error("short write");
      offset += n;
    } catch (e) {
      if (e.code !== "EAGAIN") throw e;
      Atomics.wait(new Int32Array(new SharedArrayBuffer(4)), 0, 0, 10);
    }
  }
}

if (import.meta.main) {
  const fs = process.getBuiltinModule("node:fs");
  const os = process.getBuiltinModule("node:os");
  const encoder = new TextEncoder();
  try {
    process.exitCode = run({
      stdout: (text) => writeStdout(fs, encoder.encode(text)),
      stdoutBytes: (bytes) => writeStdout(fs, bytes),
      stderr: (text) => process.stderr.write(text),
      stdin: () => readStdin(fs),
      args: process.argv.slice(2),
      env: process.env,
      cwd: () => process.cwd(),
      platform: process.platform,
      color: Boolean(process.stderr.isTTY) && !process.env.NO_COLOR && process.env.TERM !== "dumb",
      fs,
      tempDir: () => os.tmpdir(),
    });
  } catch (e) {
    if (!(e instanceof RuneScriptError)) throw e;
    process.stderr.write(e.message + "\n");
    process.exitCode = 1;
  }
}
`

func fillRuntime(tables map[string]bool, source string) string {
	codes, _ := json.Marshal(map[string]string{
		"callDepth":     diagnostics.RunCallDepth.String(),
		"overflow":      diagnostics.RunOverflow.String(),
		"divideByZero":  diagnostics.RunDivideByZero.String(),
		"nativeFailed":  diagnostics.RunNativeFailed.String(),
		"uncaught":      diagnostics.RunUncaught.String(),
		"conversion":    diagnostics.RunConversion.String(),
		"externResult":  diagnostics.RunExternResult.String(),
		"externThrew":   diagnostics.RunExternThrew.String(),
		"noMountTarget": diagnostics.RunNoMountTarget.String(),
		"domValue":      diagnostics.RunDOMValue.String(),
		"index":         diagnostics.RunIndex.String(),
		"nullValue":     diagnostics.RunNullValue.String(),
		"shift":         diagnostics.RunShift.String(),
	})
	table := func(name string, runs func() []int64) string {
		if !tables[name] {
			return "[]"
		}
		return ints(runs())
	}
	return strings.NewReplacer(
		"/*@CODES@*/", string(codes),
		"/*@MAX_DEPTH@*/", strconv.Itoa(runtime.MaxCallDepth),
		"/*@UPPER@*/", table("upper", upperRuns),
		"/*@LOWER@*/", table("lower", lowerRuns),
		"/*@TITLE@*/", table("title", titleRuns),
		"/*@FOLD@*/", table("fold", foldRuns),
		"/*@SPACE@*/", ints(spaces()),
		"/*@F32STR@*/", conv.Float32JS,
	).Replace(source)
}

func ints(v []int64) string {
	parts := make([]string, len(v))
	for i, n := range v {
		parts[i] = strconv.FormatInt(n, 10)
	}
	return "[" + strings.Join(parts, ",") + "]"
}

// ---- functions and statements ----

// funcDecl emits a named function as a declaration. Function declarations
// in blocks are block-scoped in strict mode, matching nested functions.
func (g *gen) funcDecl(f *ir.Func) {
	defer g.enterFunc()()
	params := g.params(f)
	g.pending = g.marker(f.Span)
	g.line("function %s(%s) {", g.funcName(f), params)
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
	g.stmts(f.Body.Stmts)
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
	case *ir.Decl, *ir.Assign, *ir.Eval, *ir.IndexSet, *ir.ObjectSet:
		g.line("%s;", g.simple(s))
	case *ir.Return:
		if s.Value == nil {
			g.line("return;")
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
		return fmt.Sprintf("let %s = %s", g.vname(s.Var), g.expr(s.Init, precAssign))
	case *ir.Assign:
		return fmt.Sprintf("%s = %s", g.vname(s.Var), g.expr(s.Value, precAssign))
	case *ir.Eval:
		return g.expr(s.X, precLowest)
	case *ir.IndexSet:
		site := g.site(s.Site)
		if s.Compound {
			// $o is the old element (ir.IndexOld) in the value.
			return fmt.Sprintf("%s(%s, %s, ($o) => %s, %d)", g.use("aupd"), g.expr(s.X, precAssign),
				g.expr(s.I, precAssign), g.expr(s.Value, precAssign), site)
		}
		return fmt.Sprintf("%s(%s, %s, %s, %d)", g.use("aset"), g.expr(s.X, precAssign),
			g.expr(s.I, precAssign), g.expr(s.Value, precAssign), site)
	case *ir.ObjectSet:
		key := fieldKey(s.X.Type().Fields[s.Index].Name)
		if s.Compound {
			// $o is the old field (ir.IndexOld) in the value.
			return fmt.Sprintf("%s(%s, %s, ($o) => %s)", g.use("fupd"), g.expr(s.X, precAssign), quote(key), g.expr(s.Value, precAssign))
		}
		return fmt.Sprintf("%s.%s = %s", g.expr(s.X, precCall), key, g.expr(s.Value, precAssign))
	}
	panic(fmt.Sprintf("jsgen: unexpected simple statement %T", s))
}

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
		return g.expr(e.X, precCall) + "." + e.Name, precCall
	case *ir.Load:
		return g.vname(e.Var), precCall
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
		return g.funcName(e.Func) + g.args(e.Args, e.Site), precCall
	case *ir.CallValue:
		return g.expr(e.Callee, precCall) + g.args(e.Args, e.Site), precCall
	case *ir.CallNative:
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
		kind := "v"
		switch r := x.Type.Result; r.Kind {
		case types.Void:
		case types.Error:
			kind = r.Name
		default:
			kind = kindCode(r)
		}
		parts := []string{strconv.Itoa(g.site(e.Site)), quote(x.Name), quote(x.Module), quote(kind), quote(x.Type.Result.Name), g.externs[x]}
		for _, a := range e.Args {
			parts = append(parts, g.expr(a, precAssign))
		}
		return g.use("ext") + "(" + strings.Join(parts, ", ") + ")", precCall
	case *ir.Template:
		return g.template(e), precCall
	case *ir.NewSignal:
		return g.use("signal") + "(" + g.expr(e.Init, precAssign) + ")", precCall
	case *ir.SignalGet:
		return g.expr(e.X, precCall) + ".get()", precCall
	case *ir.SignalSet:
		return g.expr(e.X, precCall) + ".set(" + g.expr(e.Value, precAssign) + ")", precCall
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
	parts := make([]string, 0, len(args)+1)
	for _, a := range args {
		parts = append(parts, g.expr(a, precAssign))
	}
	parts = append(parts, strconv.Itoa(g.site(site)))
	return "(" + strings.Join(parts, ", ") + ")"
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
	return fmt.Sprintf("(%s) => {\n%s%s}", ps, body, strings.Repeat("  ", g.indent))
}

// ---- names and literals ----

// reserved lists JavaScript reserved words and the names strict mode does
// not allow as bindings. RuneScript identifiers cannot contain '$', so
// appending one never collides with another RuneScript name or with the
// generator's own '$'-prefixed names.
var reserved = map[string]bool{}

func init() {
	for _, w := range strings.Fields(`await break case catch class const continue
		debugger default delete do else enum export extends false finally for
		function if implements import in instanceof interface let new null
		package private protected public return static super switch this throw
		true try typeof var void while with yield arguments eval undefined NaN
		Infinity`) {
		reserved[w] = true
	}
}

// kindCode names a conversion operand or destination for the runtime's
// cast: i(nt), u(int), f(loat or float64), f32, s(tring), or b(ool).
func kindCode(t *types.Type) string {
	switch t.Kind {
	case types.Signed:
		if t.Bits != 0 {
			return "i" + strconv.Itoa(t.Bits)
		}
		return "i"
	case types.Unsigned:
		if t.Bits != 0 {
			return "u" + strconv.Itoa(t.Bits)
		}
		return "u"
	case types.Float:
		if t.Bits == 32 {
			return "f32"
		}
		return "f"
	case types.String:
		return "s"
	case types.Bool:
		return "b"
	case types.Char:
		return "c"
	}
	panic("jsgen: conversion of " + t.Name)
}

// fieldKey is the property name of a struct field in JavaScript. A field
// named __proto__ would set the object's prototype, so it is renamed.
func fieldKey(name string) string {
	if name == "__proto__" {
		return "$__proto__"
	}
	return name
}

// formatter returns the name of a function that shows a struct of type t
// as trace does, Point{x: 1, name: "a"}, defining it on first use.
func (g *gen) formatter(t *types.Type) string {
	if name, ok := g.formatters[t]; ok {
		return name
	}
	name := "$show" + strconv.Itoa(len(g.formatters)) + "_" + t.Name
	g.formatters[t] = name
	var parts []string
	for i, f := range t.Fields {
		v := "v." + fieldKey(f.Name)
		switch ft := f.Type; {
		case ft.Kind == types.String:
			v = `'"' + ` + v + ` + '"'`
		case ft.Kind == types.Char:
			v = `"'" + String.fromCodePoint(` + v + `) + "'"`
		case ft.Kind == types.Float && ft.Bits == 32:
			v = g.use("f32str") + "(" + v + ")"
		case ft.Kind == types.Struct:
			v = g.formatter(ft) + "(" + v + ")"
		case ft.Kind == types.Class:
			v = quote("[object " + ft.Name + "]")
		default:
			v = "String(" + v + ")"
		}
		sep := ", "
		if i == 0 {
			sep = ""
		}
		parts = append(parts, quote(sep+f.Name+": ")+" + (v."+fieldKey(f.Name)+" === null ? \"null\" : "+v+")")
	}
	body := quote(t.Name + "{")
	for _, p := range parts {
		body += " + " + p
	}
	body += ` + "}"`
	fmt.Fprintf(&g.fmts, "  const %s = (v) => v === null ? \"null\" : %s;\n", name, body)
	return name
}

// class returns the name of the JavaScript class whose instances are the
// objects of class t, defining it on first use. Its constructor takes the
// fields' values in declaration order.
func (g *gen) class(t *types.Type) string {
	if name, ok := g.classes[t]; ok {
		return name
	}
	name := "$class" + strconv.Itoa(len(g.classes)) + "_" + t.Name
	g.classes[t] = name
	params := make([]string, len(t.Fields))
	sets := make([]string, len(t.Fields))
	for i, f := range t.Fields {
		params[i] = "f" + strconv.Itoa(i)
		sets[i] = " this." + fieldKey(f.Name) + " = " + params[i] + ";"
	}
	fmt.Fprintf(&g.fmts, "  class %s extends %s { constructor(%s) { super();%s } }\n", name, g.use("Obj"), strings.Join(params, ", "), strings.Join(sets, ""))
	return name
}

// charComment renders a char constant for a comment: the character
// itself if it is printable and cannot end the comment, else U+XXXX.
func charComment(r rune) string {
	if unicode.IsPrint(r) && r != '*' && r != '/' {
		return "'" + string(r) + "'"
	}
	return fmt.Sprintf("U+%04X", r)
}

// entryFile is the name of the file declaring main.
func entryFile(p *ir.Program) string {
	if f := p.EntrySite.Start.File; f != nil {
		return f.Name
	}
	return "<input>"
}

func jsName(name string) string {
	if reserved[name] {
		return name + "$"
	}
	return name
}

// quote renders s as a JavaScript string literal. s is valid UTF-8, and
// non-ASCII characters are written as themselves.
func quote(s string) string {
	var b strings.Builder
	b.WriteByte('"')
	for _, r := range s {
		switch {
		case r == '"':
			b.WriteString(`\"`)
		case r == '\\':
			b.WriteString(`\\`)
		case r == '\n':
			b.WriteString(`\n`)
		case r == '\r':
			b.WriteString(`\r`)
		case r == '\t':
			b.WriteString(`\t`)
		case r < 0x20 || r == 0x7F || r == 0x2028 || r == 0x2029 || r == utf8.RuneError:
			fmt.Fprintf(&b, `\u%04x`, r)
		default:
			b.WriteRune(r)
		}
	}
	b.WriteByte('"')
	return b.String()
}

// externNames decides how each extern function is reached: a function of
// an imported module ($m0["readFileSync"]), or of the adapter object of a
// host-neutral module ($r0.readFile), whose functions use the host's own
// module.
func (g *gen) externNames(externs []*ir.Extern, live map[*ir.Extern]bool) {
	g.externs = map[*ir.Extern]string{}
	nss := map[string]int{}
	// Preserve import evaluation order, including modules only referenced
	// by dead functions. Only live calls need a namespace binding.
	importNS := func(module, prefix string, bound bool) string {
		if i, ok := nss[module]; ok {
			g.imports[i].bound = g.imports[i].bound || bound
			return g.imports[i].ns
		}
		ns := prefix + strconv.Itoa(len(g.imports))
		nss[module] = len(g.imports)
		g.imports = append(g.imports, jsImport{module: module, ns: ns, bound: bound})
		return ns
	}
	adapters := map[*jshost.Module]*adapter{}
	for _, x := range externs {
		if x.Host == nil {
			ns := importNS(x.Module, "$m", live[x])
			if live[x] {
				g.externs[x] = ns + "[" + quote(x.Name) + "]"
			}
			continue
		}
		m := jshost.Lookup(x.Module)
		host := importNS(m.Node, "$h", live[x])
		if !live[x] {
			continue
		}
		a := adapters[m]
		if a == nil {
			a = &adapter{module: m, name: "$r" + strconv.Itoa(len(g.adapters)), host: host}
			adapters[m] = a
			g.adapters = append(g.adapters, a)
		}
		a.funcs = append(a.funcs, x.Host)
		g.externs[x] = a.name + "." + x.Host.Name
	}
}

// ---- templates (rune:dom) ----

// template emits an expression that builds a template's element. Static
// parts are created once; every {{ }}, bound attribute, and $if becomes a
// binding (see the runtime) that updates only its own part of the DOM.
func (g *gen) template(t *ir.Template) string {
	var b strings.Builder
	pad := strings.Repeat("  ", g.indent)
	b.WriteString("(() => {\n")
	root := g.telement(&b, t.Root, "", pad+"  ")
	fmt.Fprintf(&b, "%s  return %s;\n%s})()", pad, root, pad)
	return b.String()
}

func (g *gen) tmp() string {
	g.tmps++
	return "$n" + strconv.Itoa(g.tmps)
}

// telement emits the creation of element e, appended to parent unless
// parent is "", and returns the variable holding it.
func (g *gen) telement(b *strings.Builder, e *ir.TElement, parent, pad string) string {
	v := g.tmp()
	fmt.Fprintf(b, "%sconst %s = %s(%t, %s);\n", pad, v, g.use("el"), e.SVG, quote(e.Tag))
	style := g.extractedStyle(e)
	for _, a := range e.Attrs {
		if style != "" && a.Name == "style" {
			fmt.Fprintf(b, "%s%s(%s, %s, %s);\n", pad, g.use("attr"), v, quote(styleAttribute), quote(style))
			continue
		}
		site := strconv.Itoa(g.site(a.Site))
		switch {
		case a.Mode == ir.AttrEvent:
			fmt.Fprintf(b, "%s%s(%s, %s, %s, %s);\n", pad, g.use("on"), v, quote(strings.TrimPrefix(a.Name, "on")), g.expr(a.Value, precAssign), site)
		case a.Value != nil:
			values := "null"
			if a.Values != nil {
				q := make([]string, len(a.Values))
				for i, s := range a.Values {
					q[i] = quote(s)
				}
				values = "[" + strings.Join(q, ", ") + "]"
			}
			fmt.Fprintf(b, "%s%s(%s, %s, () => %s, %s, %s, %s);\n", pad, g.use("bindAttr"), v, quote(a.Name),
				g.expr(a.Value, precAssign), quote(attrKind(a)), values, site)
		case a.Present:
			fmt.Fprintf(b, "%s%s(%s, %s, true);\n", pad, g.use("attr"), v, quote(a.Name))
		default:
			fmt.Fprintf(b, "%s%s(%s, %s, %s);\n", pad, g.use("attr"), v, quote(a.Name), quote(a.Static))
		}
	}
	g.tnodes(b, e.Children, v, pad)
	if parent != "" {
		fmt.Fprintf(b, "%s%s.appendChild(%s);\n", pad, parent, v)
	}
	return v
}

// attrKind tells the runtime how to show a bound attribute's value.
func attrKind(a *ir.TAttr) string {
	switch {
	case a.Mode == ir.AttrBool:
		return "bool"
	case a.Mode == ir.AttrURL:
		return "url"
	case a.Value.Type().Kind == types.Float && a.Value.Type().Bits == 32:
		return "f32"
	}
	return ""
}

func (g *gen) tnodes(b *strings.Builder, nodes []ir.TNode, parent, pad string) {
	for _, n := range nodes {
		switch n := n.(type) {
		case *ir.TElement:
			g.telement(b, n, parent, pad)
		case *ir.TText:
			fmt.Fprintf(b, "%s%s(%s, %s);\n", pad, g.use("text"), parent, quote(n.Text))
		case *ir.TInterp:
			x := g.expr(n.X, precAssign)
			switch t := n.X.Type(); {
			case t.Kind == types.Element:
				fmt.Fprintf(b, "%s%s(%s, () => %s);\n", pad, g.use("bindNode"), parent, x)
			case t.Kind == types.Float && t.Bits == 32:
				fmt.Fprintf(b, "%s%s(%s, () => %s, \"f32\");\n", pad, g.use("bindText"), parent, x)
			default:
				fmt.Fprintf(b, "%s%s(%s, () => %s, \"\");\n", pad, g.use("bindText"), parent, x)
			}
		case *ir.TIf:
			// test returns the index of the branch to show, or -1.
			test := "-1"
			if n.Else != nil {
				test = strconv.Itoa(len(n.Conds))
			}
			for i := len(n.Conds) - 1; i >= 0; i-- {
				test = g.expr(n.Conds[i], precOr) + " ? " + strconv.Itoa(i) + " : " + test
			}
			fmt.Fprintf(b, "%s%s(%s, () => (%s), (i, $p) => {\n", pad, g.use("when"), parent, test)
			branches := append(append([][]ir.TNode{}, n.Branches...), n.Else)
			for i, br := range branches {
				if len(br) == 0 {
					continue
				}
				fmt.Fprintf(b, "%s  if (i === %d) {\n", pad, i)
				g.tnodes(b, br, "$p", pad+"    ")
				fmt.Fprintf(b, "%s  }\n", pad)
			}
			fmt.Fprintf(b, "%s});\n", pad)
		case *ir.TForEach:
			fmt.Fprintf(b, "%s%s(%s, () => %s, (%s, $p) => {\n", pad, g.use("each"), parent, g.expr(n.X, precAssign), g.vname(n.Var))
			g.tnodes(b, n.Body, "$p", pad+"  ")
			fmt.Fprintf(b, "%s});\n", pad)
		}
	}
}

// isWide reports whether e is a wide intermediate (ir.Arith.Wide), which
// may be a BigInt or a number outside its type's range.
func isWide(e ir.Expr) bool {
	a, ok := e.(*ir.Arith)
	return ok && a.Wide
}

// arrayCall emits an array method (ir.ArrayCall) as a call of its runtime
// helper: the array, then the arguments, then the site.
func (g *gen) arrayCall(e *ir.ArrayCall) string {
	args := []string{g.expr(e.X, precAssign)}
	for _, a := range e.Args {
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
