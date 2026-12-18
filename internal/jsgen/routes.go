package jsgen

import (
	"crypto/sha256"
	"fmt"
	"slices"
	"strings"

	"github.com/AurielSolaris/runescript/internal/ir"
	"github.com/AurielSolaris/runescript/internal/jsopt"
)

// RouteChunk is a module loaded on first navigation to one route component.
type RouteChunk struct {
	File    string
	JS, Map []byte
}

// Partition the top-level call graph. Keep shared dependencies, fallbacks,
// callbacks and any component also used eagerly in the entry module.
func routeOwners(entry *ir.Func) map[*ir.Func]*ir.Func {
	eager := reachability{funcs: map[*ir.Func]bool{}, externs: map[*ir.Extern]bool{}}
	eager.function(entry)
	roots := map[*ir.Func]bool{}
	for i := 0; i < len(eager.pending); i++ {
		f := eager.pending[i]
		ir.Walk(f.Body, func(n any) ir.WalkAction {
			if call, ok := n.(*ir.BrowserCall); ok && f == entry && call.Name == "routerRoute" {
				pattern, literal := call.Args[0].(*ir.StringConst)
				component, named := call.Args[1].(*ir.FuncRef)
				if literal && named && pattern.Value != "/" && component.Func.Pkg != "" {
					roots[component.Func] = true
					return ir.WalkSkip
				}
			}
			return eager.visit(n)
		})
	}
	owners := map[*ir.Func]*ir.Func{}
	for root := range roots {
		if eager.funcs[root] {
			continue
		}
		for f := range reachable(root).funcs {
			if eager.funcs[f] {
				continue
			}
			if _, used := owners[f]; used {
				owners[f] = nil
			} else {
				owners[f] = root
			}
		}
	}
	// A component reachable from another lazy component must also be
	// callable synchronously. Keep its entire subgraph eager.
	for f, root := range owners {
		if owners[root] != root {
			delete(owners, f)
		}
	}
	return owners
}

func (g *gen) emitProgram(p *ir.Program, opts Options, out *Output) error {
	var owners map[*ir.Func]*ir.Func
	if opts.SplitRoutes && opts.BrowserEntry && opts.RuntimePrefix != "" {
		owners = routeOwners(p.Entry)
	}
	bodies := map[*ir.Func]*strings.Builder{}
	captures := map[*ir.Func]map[string]bool{}
	for _, f := range p.Funcs {
		if !g.liveFuncs[f] {
			continue
		}
		root := owners[f]
		if root == nil {
			g.funcDecl(f)
			continue
		}
		if bodies[root] == nil {
			bodies[root] = new(strings.Builder)
			captures[root] = map[string]bool{}
		}
		g.routeRefs = captures[root]
		saved := g.b
		g.b = strings.Builder{}
		g.funcDecl(f)
		bodies[root].WriteString(g.b.String())
		g.routeRefs = nil
		g.b = saved
	}
	for _, root := range p.Funcs {
		if bodies[root] == nil {
			continue
		}
		// Pass the existing runtime bindings into the module factory, so lazy
		// components share signal ownership, class identity and router state.
		body := bodies[root].String()
		refs := captures[root]
		live := reachable(root)
		for f := range live.funcs {
			if name, top := g.fnames[f]; top && owners[f] == nil {
				refs[name] = true
			}
		}
		for x := range live.externs {
			expr := g.externs[x]
			refs[expr[:strings.IndexAny(expr, ".[")]] = true
		}
		var names []string
		for name := range refs {
			names = append(names, name)
		}
		slices.Sort(names)
		deps := strings.Join(names, ", ")
		name := g.funcName(root)
		source := "export default function({" + deps + "}) {\n" + body + "  return " + name + ";\n}\n"
		var mapping []byte
		if opts.SourceMap {
			code, marks := unmark(source, g.marks)
			source = code
			mapping = buildMap(marks, "", opts.RouteSourcePath)
		}
		js := []byte(source)
		if opts.Minify {
			var err error
			js, mapping, err = jsopt.Minify(js, mapping)
			if err != nil {
				return err
			}
		}
		hash := sha256.New()
		hash.Write(js)
		hash.Write(mapping)
		file := fmt.Sprintf("route-%x.js", hash.Sum(nil)[:12])
		if opts.SourceMap {
			js = append(js, "//# sourceMappingURL="+file+".map\n"...)
		}
		out.Routes = append(out.Routes, RouteChunk{file, js, mapping})
		g.line("const %s = { load: () => import(%s).then($module => $module.default({%s})) };", name, quote(opts.RuntimePrefix+file), deps)
	}
	return nil
}

func (g *gen) routeRef(name string) string {
	if g.routeRefs != nil {
		g.routeRefs[name] = true
	}
	return name
}
