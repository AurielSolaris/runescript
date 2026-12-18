package jsgen

import (
	_ "embed"
	"encoding/json"
	"strconv"
	"strings"

	"github.com/AurielSolaris/runescript/internal/conv"
	"github.com/AurielSolaris/runescript/internal/diagnostics"
	"github.com/AurielSolaris/runescript/internal/runtime"
	"github.com/AurielSolaris/runescript/stdlib/url"
)

//go:embed runtime.js
var runtimeBase string

var runtimeJS = strings.Replace(runtimeBase, "  /*@URL_MODULE@*/", url.Runtime, 1)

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
	"domDispatch": "dom",
	"domTimeout":  "dom",
	"domInterval": "dom",
	"domFrame":    "dom",

	"devSession": "dom",

	"eventDetail": "dom",
	"bindClass":   "dom",
	"bindStyle":   "dom",
	"scopedCSS":   "dom",

	"computed":    "dom",
	"domEffect":   "dom",
	"domBatch":    "dom",
	"domUntrack":  "dom",
	"domCleanup":  "dom",
	"domNextTick": "dom",
	"domUpdate":   "dom",

	"ext":    "extern",
	"signal": "dom", "el": "dom", "text": "dom", "attr": "dom", "bindText": "dom",
	"bindNode": "dom", "bindAttr": "dom", "on": "dom", "when": "dom", "each": "dom", "renderApp": "dom",
	"domUnmount": "dom",
	"domRef":     "dom", "attachRef": "dom",
	"inputField": "dom", "bindInput": "dom",
	"domFocus":       "dom",
	"domScroll":      "dom",
	"domMount":       "dom",
	"domDestroy":     "dom",
	"routerRoute":    "dom",
	"routerFallback": "dom",
	"routerParam":    "dom",
	"routerQuery":    "dom",
	"routerPath":     "dom",
	"routerStop":     "dom",
	"routerMount":    "dom",
	"routerNavigate": "dom",
	"routerReplace":  "dom",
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
	"time": true, "csv": true, "matrix": true, "url": true, "semver": true}

// hostPackages are the std packages that use the program's environment,
// in the runtime's host section.
var hostPackages = []string{"io", "process", "fs", "path"}

func (g *gen) runtimeSelection() []bool {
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
	return selectedRuntime(keep, g.helpers, g.stdMethods)
}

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
