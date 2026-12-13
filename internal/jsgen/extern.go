package jsgen

import (
	"strconv"

	"github.com/AurielSolaris/runescript/internal/ir"
	"github.com/AurielSolaris/runescript/internal/jshost"
)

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
