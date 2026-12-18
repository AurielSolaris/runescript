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

func TestPlatformDiagnostics(t *testing.T) {
	for _, body := range []string{
		`SignalMap<string, int> m = dom.signalMap(); m.set("key","bad");`,
		`SignalArray<string> a = dom.signalSet();`,
		`SignalSet<int> s = dom.signalSet(); s.add("bad");`,
		`SignalMap<string> m = dom.signalMap();`,
		`dom.named("title", () => 1);`,
		`dom.child(() => "text");`,
		`dom.provide("theme", 42);`,
	} {
		src := `package p; use "rune:dom"; protected int main(){` + body + `return 0;}`
		_, ds, err := jsbuild.Build("p.rsc", []byte(src), jsgen.Options{})
		if err != nil || len(ds) == 0 {
			t.Errorf("%s: %v %v", body, ds, err)
		}
	}
}

func TestUnusedPlatformModules(t *testing.T) {
	compile := func(imports string) string {
		src := `package p; ` + imports + ` protected int main(){ trace(html.escape("a & b"));return 0;}`
		js, ds, err := jsbuild.Build("p.rsc", []byte(src), jsgen.Options{})
		if err != nil || len(ds) != 0 {
			t.Fatal(ds, err)
		}
		return string(js[strings.Index(string(js), "function createRuntime()"):strings.Index(string(js), "const $rt = createRuntime()")])
	}
	plain := compile(`use "std:html";`)
	extra := compile(`use "std:html"; use "rune:window"; use "rune:document"; use "rune:clipboard"; use "rune:history"; use "rune:storage"; use "rune:dom";`)
	if plain != extra || !strings.Contains(plain, "htmlEscape") || strings.Contains(plain, "paragraph:") {
		t.Error("unused APIs changed the runtime")
	}
}
