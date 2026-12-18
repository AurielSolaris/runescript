package tests

import (
	"strings"
	"testing"

	"github.com/AurielSolaris/runescript/internal/diagnostics"
	"github.com/AurielSolaris/runescript/internal/jsbuild"
	"github.com/AurielSolaris/runescript/internal/jsgen"
)

func TestContentLinking(t *testing.T) {
	src := `package p; use "std:markdown"; use "std:url"; protected int main(){trace(markdown.html("**Hello**")); trace(url.encode("test")); return 0;}`
	js, ds, err := jsbuild.Build("p.rsc", []byte(src), jsgen.Options{})
	if err != nil || len(ds) > 0 {
		t.Fatal(ds, err)
	}
	for _, name := range []string{"urlParts", "urlDecode", "std.markdown", "**Hello**"} {
		if strings.Contains(string(js), name) {
			t.Error(name)
		}
	}
	if !strings.Contains(string(js), "strong") || !strings.Contains(string(js), "encodeURIComponent") {
		t.Error("missing rendered output or encoder")
	}
	src = `package p; use "std:markdown"; protected int main(){string s="dynamic"; trace(markdown.html(s)); return 0;}`
	_, ds, err = jsbuild.Build("p.rsc", []byte(src), jsgen.Options{})
	if err != nil || len(ds) != 1 || ds[0].Code != diagnostics.TargetNeedsLiteral {
		t.Fatal(ds, err)
	}
}
