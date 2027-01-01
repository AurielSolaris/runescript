package jsgen

import (
	_ "embed"
	"encoding/json"
	"maps"
	"strconv"
	"strings"

	"github.com/AurielSolaris/runescript/internal/conv"
	"github.com/AurielSolaris/runescript/internal/diagnostics"
	"github.com/AurielSolaris/runescript/internal/runtime"
	"github.com/AurielSolaris/runescript/stdlib/html"
	"github.com/AurielSolaris/runescript/stdlib/url"
)

//go:embed runtime.js
var runtimeBase string

//go:embed browser/platform.js
var platformJS string

//go:embed browser/composition.js
var compositionJS string

//go:embed browser/collections.js
var collectionsJS string

var runtimeJS = strings.NewReplacer("  /*@URL_MODULE@*/", url.Runtime+html.Runtime, "  /*@BROWSER@*/", platformJS+compositionJS+collectionsJS).Replace(runtimeBase)

// Runtime returns the browser-compatible runtime with all of its tables.
// It is used to test the runtime directly.
func Runtime() string {
	keep := maps.Clone(sectionNames)
	delete(keep, "async")
	return fillRuntime(map[string]bool{"upper": true, "lower": true, "title": true, "fold": true},
		sections(runtimeJS, keep)) + "\nconst $rt = createRuntime();\n"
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
	"time": true, "csv": true, "matrix": true, "simd": true, "html": true, "url": true, "semver": true,
	"async": true}

// hostPackages are the std packages that use the program's environment,
// in the runtime's host section.
var hostPackages = []string{"io", "process", "fs", "path"}

func (g *gen) runtimeSelection() []bool {
	keep := map[string]bool{}
	for pkg := range g.stdPkgs {
		keep[pkg] = true
	}
	if g.stdMethods["matrix.det"] {
		keep["math"] = true // determinant uses the shared frexp and ldexp helpers
	}
	for _, pkg := range hostPackages {
		if keep[pkg] {
			keep["host"] = true
		}
	}
	// The export itself records its optional section. Keep a single source
	// of truth as browser modules grow.
	plan := shapedRuntime()
	for h := range g.helpers {
		if i, ok := plan.names[runtimeExport+h]; ok {
			keep[plan.chunks[i].section] = true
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
		"setDuplicate":  diagnostics.RunSetDuplicate.String(),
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
