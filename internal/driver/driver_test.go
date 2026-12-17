package driver_test

import (
	"strings"
	"testing"

	"github.com/AurielSolaris/runescript/internal/driver"
	"github.com/AurielSolaris/runescript/internal/jsbuild"
	"github.com/AurielSolaris/runescript/internal/jsgen"
)

// Diagnostics come back in source order even when the checker finds them
// out of order (an undefined prototype is only known at the end of its scope).
func TestDiagnosticsAreSortedByPosition(t *testing.T) {
	_, diags := driver.Check([]byte("package p;\npublic int f(int);\nprotected int main() {\n    trace(x);\n    return 0;\n}\n"))
	if len(diags) != 2 {
		t.Fatalf("got %v", diags)
	}
	if diags[0].Span.Start.Line != 2 || diags[1].Span.Start.Line != 4 {
		t.Errorf("not sorted: %v", diags)
	}
}

func TestRunReturnsExitCodeAndOutput(t *testing.T) {
	var out strings.Builder
	code, diags, err := driver.Run([]byte("package p;\nprotected int main() {\n    int(int) f = (int x) => x + 1;\n    trace(\"ok\");\n    return f(41);\n}\n"), &out)
	if diags != nil || err != nil || code != 42 || out.String() != "ok\n" {
		t.Errorf("code=%d out=%q diags=%v err=%v", code, out.String(), diags, err)
	}
}

// Extern functions run only on the JavaScript target: the program checks,
// but the interpreter refuses it with one diagnostic at the first extern.
func TestInterpreterRejectsExterns(t *testing.T) {
	src := []byte("package p;\nprotected int main() { trace(f(), g()); return 0; }\nextern \"./m.mjs\" int f();\nextern \"./m.mjs\" int g();\n")
	if _, diags := driver.Check(src); diags != nil {
		t.Fatalf("check: %v", diags)
	}
	var out strings.Builder
	_, diags, err := driver.Run(src, &out)
	if err != nil || len(diags) != 1 || diags[0].Code.String() != "ASX-TARGET-002" || diags[0].Span.Start.Line != 3 ||
		!strings.Contains(diags[0].Message, "(1 more extern function(s) are declared)") {
		t.Errorf("diags=%v err=%v", diags, err)
	}
	if js, diags, err := jsbuild.Build("p.rsc", src, jsgen.Options{}); err != nil || diags != nil || !strings.Contains(string(js), `import * as $m0 from "./m.mjs";`) {
		t.Errorf("build: diags=%v err=%v", diags, err)
	}
}

// rune:dom programs need a browser: the interpreter refuses them.
func TestInterpreterRejectsDOM(t *testing.T) {
	src := []byte("package p;\nuse \"rune:dom\";\npublic Element App() { template { <p>x</p> } }\nprotected int main() { dom.renderApp(App, \"#app\"); return 0; }\n")
	if _, diags := driver.Check(src); diags != nil {
		t.Fatalf("check: %v", diags)
	}
	var out strings.Builder
	_, diags, err := driver.Run(src, &out)
	if err != nil || len(diags) != 1 || diags[0].Code.String() != "ASX-TARGET-002" || diags[0].Span.Start.Line != 2 ||
		!strings.Contains(diags[0].Help, "runescript dev") {
		t.Errorf("diags=%v err=%v", diags, err)
	}
}

func TestInterpreterRejectsBrowserModules(t *testing.T) {
	for _, module := range []string{"rune:events", "rune:router"} {
		src := []byte("package main;\nuse \"" + module + "\";\nprotected int main(){ return 0; }")
		var out strings.Builder
		_, ds, err := driver.Run(src, &out)
		if err != nil || len(ds) != 1 || ds[0].Code.String() != "ASX-TARGET-002" || !strings.Contains(ds[0].Message, module) {
			t.Errorf("%s: %v %v", module, ds, err)
		}
	}
}
