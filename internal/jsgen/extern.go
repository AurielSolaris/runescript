package jsgen

import (
	"strconv"
	"strings"

	"github.com/AurielSolaris/runescript/internal/ir"
	"github.com/AurielSolaris/runescript/internal/jshost"
	"github.com/AurielSolaris/runescript/internal/types"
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

func (g *gen) externObjectTypes(p *ir.Program) {
	for _, f := range p.Externs {
		for _, t := range append(append([]*types.Type{}, f.Type.Params...), f.Type.Result) {
			if t.Kind == types.Class {
				g.objectTypes = p.ObjectTypes
				g.objectTypeIDs = map[*types.Type]int{}
				for i, object := range p.ObjectTypes {
					g.objectTypeIDs[object] = i + 1
				}
				return
			}
		}
	}
}

func (g *gen) externObjectRegistration(t *types.Type) string {
	if g.objectTypeIDs == nil {
		return ""
	}
	var ids, fields []string
	for _, view := range g.objectTypes {
		if types.IsSubtype(t, view) {
			ids = append(ids, strconv.Itoa(g.objectTypeIDs[view]))
		}
	}
	for _, f := range t.Fields {
		if !f.Public {
			continue
		}
		switch f.Type.Kind {
		case types.Signed, types.Unsigned, types.Float, types.String, types.Bool, types.Char, types.Class:
			fields = append(fields, "["+quote(f.Name)+","+quote(fieldKey(f.Name))+","+strconv.FormatBool(f.Type.Kind == types.Class)+"]")
		}
	}
	return " " + g.use("registerExternObject") + "(this, [" + strings.Join(ids, ",") + "], [" + strings.Join(fields, ",") + "]);"
}

func (g *gen) externCall(e *ir.CallExtern, kind string) string {
	x := e.Extern
	parts := []string{strconv.Itoa(g.site(e.Site)), quote(x.Name), quote(x.Module), kind, quote(x.Type.Result.Name), g.externs[x]}
	for i, a := range e.Args {
		value := g.expr(a, precAssign)
		if x.Type.Params[i].Kind == types.Class {
			value = g.use("externObjectArgument") + "(" + value + ")"
		}
		parts = append(parts, value)
	}
	return g.use("ext") + "(" + strings.Join(parts, ", ") + ")"
}
