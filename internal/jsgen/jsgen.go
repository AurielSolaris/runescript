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
	"fmt"
	"slices"
	"strings"

	"github.com/AurielSolaris/runescript/internal/diagnostics"
	"github.com/AurielSolaris/runescript/internal/ir"
	"github.com/AurielSolaris/runescript/internal/types"
	"golang.org/x/net/html"
)

// Options configures code generation.
type Options struct {
	SplitRoutes, Minify bool
	RouteSourcePath     func(string) string
	// MountHTML accepts a verified static shell for a web entry.
	MountHTML func(string, *html.Node) bool
	// Development enables the local inspector and hot replacement protocol.
	Development bool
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
	// BrowserOnly also requires a browser-compatible module when the caller starts it.
	BrowserOnly bool
	ExtractCSS  bool
}

// Output is a generated module and, if asked for, its source map.
type Output struct {
	Routes      []RouteChunk
	selection   []bool
	tables      map[string]bool
	Helpers     []string // direct runtime entry points, sorted
	JS          []byte
	Map         []byte
	RuntimeFile string
	Runtime     []byte
	CSS         []byte
	CSSRules    []string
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
	if d := p.NonBoardDiagnostic("JavaScript"); d != nil {
		return Output{}, []*diagnostics.Diagnostic{d}, nil
	}
	if d := ir.InlineNativeDiagnostic(p, "JavaScript"); d != nil {
		return Output{}, []*diagnostics.Diagnostic{d}, nil
	}
	live := reachable(p.Entry)
	async, d := asyncTarget(live, opts)
	if d != nil {
		return Output{}, []*diagnostics.Diagnostic{d}, nil
	}
	g := &gen{development: opts.Development, indent: 1, liveFuncs: live.funcs, sites: map[diagnostics.Pos]int{}, files: map[*diagnostics.Source]int{},
		helpers: map[string]bool{}, tables: map[string]bool{}, stdPkgs: map[string]bool{}, stdMethods: map[string]bool{},
		formatters: map[*types.Type]string{}, classes: map[*types.Type]string{}, vnames: map[*ir.Var]string{}}
	g.async = async
	if async != nil {
		g.use("runAsync")
	}
	g.externObjectTypes(p)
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
	if g.prerender(p, opts) {
		return Output{CSSRules: g.cssRules, CSS: []byte(g.css.String())}, nil, nil
	}
	g.name(p.Funcs, len(pkgs) > 1)
	g.externNames(p.Externs, live.externs)
	if err := g.emitProgram(p, opts, &out); err != nil {
		return Output{}, nil, err
	}
	if len(g.diags) > 0 {
		return Output{}, g.diags, nil
	}
	entrySite := g.site(p.EntrySite)
	if g.development && g.hotEntry {
		g.use("devSession")
	}
	if opts.RuntimePrefix != "" {
		for name := range g.helpers {
			out.Helpers = append(out.Helpers, name)
		}
		for name := range g.stdMethods {
			out.Helpers = append(out.Helpers, name)
		}
		slices.Sort(out.Helpers)
	}
	liveRuntime := g.runtimeSelection()
	runtime := fillRuntime(g.tables, renderRuntime(liveRuntime))
	if opts.RuntimePrefix != "" {
		out.selection, out.tables = liveRuntime, g.tables
		runtime += "\nexport { createRuntime, RuneScriptError };\n"
		hash := sha256.Sum256([]byte(runtime))
		out.RuntimeFile = fmt.Sprintf("runtime-%x.js", hash[:12])
		out.Runtime = []byte(runtime)
	}
	js := g.module(p, opts, entrySite, runtime, out.RuntimeFile)
	out.CSS = []byte(g.css.String())
	out.CSSRules = g.cssRules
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

type gen struct {
	async       *asyncPlan
	boxReturn   bool
	routeRefs   map[string]bool // enclosing bindings needed by the current lazy route
	hydrate     *hydration
	development bool
	hotEntry    bool
	component   string
	b           strings.Builder
	indent      int
	sites       map[diagnostics.Pos]int
	order       []diagnostics.Pos
	files       map[*diagnostics.Source]int // index in the module's file table
	names       []string                    // the file table
	liveFuncs   map[*ir.Func]bool
	fnames      map[*ir.Func]string // JavaScript names of top-level functions
	helpers     map[string]bool     // runtime members used, e.g. "addI"
	tables      map[string]bool     // Unicode tables used, e.g. "upper"
	stdMethods  map[string]bool     // selected standard-library JS methods
	stdPkgs     map[string]bool     // standard library packages called, e.g. "string"
	// formatters are the trace formatters of struct types, and classes the
	// JavaScript classes of RuneScript classes, defined in fmts.
	formatters    map[*types.Type]string
	classes       map[*types.Type]string
	objectTypes   []*types.Type
	objectTypeIDs map[*types.Type]int
	fmts          strings.Builder
	styles        map[string]string
	css           strings.Builder
	cssRules      []string
	tmps          int // template node variables so far
	diags         []*diagnostics.Diagnostic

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

func (g *gen) use(helper string) string {
	if g.development {
		if helper == "renderApp" || helper == "routerMount" {
			g.hotEntry = true
		}
		switch helper {
		case "renderApp", "on", "domEffect":
			g.helpers["devSession"] = true
			return "$dev." + helper
		}
	}
	g.helpers[helper] = true
	return g.routeRef("$" + helper)
}
