package webbuild

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestBuildMultiPage(t *testing.T) {
	root := filepath.Join("..", "..", "examples", "multi-page")
	dist := filepath.Join(t.TempDir(), "dist")
	ds, err := Build(root, dist, Options{SourceMap: true, ExtractCSS: true})
	if err != nil || len(ds) > 0 {
		t.Fatalf("build: %v %v", ds, err)
	}
	read := func(name string) string {
		t.Helper()
		data, err := os.ReadFile(filepath.Join(dist, filepath.FromSlash(name)))
		if err != nil {
			t.Fatal(err)
		}
		return string(data)
	}
	mods, err := filepath.Glob(filepath.Join(dist, generated, "runtime-*.js"))
	if err != nil || len(mods) != 0 {
		t.Fatalf("expected no runtime on static pages, got %v (%v)", mods, err)
	}
	styles, err := filepath.Glob(filepath.Join(dist, generated, "styles-*.css"))
	if err != nil || len(styles) != 1 {
		t.Fatalf("expected one shared stylesheet, got %v (%v)", styles, err)
	}
	style := generated + "/" + filepath.Base(styles[0])
	for _, tc := range []struct{ page, prefix, body string }{
		{"index", "./", "Home"},
		{"about/index", "../", "About"},
	} {
		t.Run(tc.page, func(t *testing.T) {
			html := read(tc.page + ".html")
			if strings.Contains(html, "<script") || strings.Contains(html, marker) || !strings.Contains(html, tc.prefix+style) || !strings.Contains(html, "<h1>"+tc.body+"</h1>") || !strings.Contains(html, "data-runescript-style") || strings.Contains(html, "background-color: #edf4ff") || !strings.Contains(read(style), "background-color: #edf4ff") {
				t.Errorf("incorrect static page: %s", html)
			}
			if _, err := os.Stat(filepath.Join(dist, generated, "pages")); !os.IsNotExist(err) {
				t.Fatal("unexpected scripts or maps on static pages")
			}

		})
	}
	if _, err := Build(root, dist, Options{}); err == nil {
		t.Fatal("an existing output directory was overwritten")
	}
}

func TestFailedPageDoesNotPublishPartialSite(t *testing.T) {
	dir := t.TempDir()
	files := map[string]string{
		Manifest:             `{"pages":{"index.html":"ok.rsc","second.html":"bad.rsc"}}`,
		"public/index.html":  "<head>" + marker + "</head>",
		"public/second.html": "<head>" + marker + "</head>",
		"ok.rsc":             "package app; protected int main() { return 0; }",
		"bad.rsc":            "package app; protected int main() { return missing; }",
	}
	if err := os.Mkdir(filepath.Join(dir, "public"), 0o755); err != nil {
		t.Fatal(err)
	}
	for name, source := range files {
		if err := os.WriteFile(filepath.Join(dir, filepath.FromSlash(name)), []byte(source), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	out := filepath.Join(dir, "dist")
	ds, err := Build(dir, out, Options{})
	if err != nil || len(ds) == 0 {
		t.Fatalf("invalid page: %v %v", ds, err)
	}
	if _, err := os.Stat(out); !os.IsNotExist(err) {
		t.Fatalf("failed build published output: %v", err)
	}
}

func TestBuildSelectsRuntimePerPage(t *testing.T) {
	dir := t.TempDir()
	files := map[string]string{
		Manifest:           `{"pages":{"case.html":"case.rsc","math.html":"math.rsc"}}`,
		"public/case.html": "<head>" + marker + "</head>",
		"public/math.html": "<head>" + marker + "</head>",
		"case.rsc":         `package app; use "std:string"; protected int main() { trace(string.toUpper("a")); return 0; }`,
		"math.rsc":         `package app; use "std:math"; protected int main() { trace(math.sqrt(4.0)); return 0; }`,
	}
	if err := os.Mkdir(filepath.Join(dir, "public"), 0o755); err != nil {
		t.Fatal(err)
	}
	for name, source := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(source), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	out := filepath.Join(dir, "dist")
	if ds, err := Build(dir, out, Options{}); err != nil || len(ds) != 0 {
		t.Fatalf("build: %v %v", ds, err)
	}
	runtimes, err := filepath.Glob(filepath.Join(out, generated, "runtime-*.js"))
	if err != nil || len(runtimes) != 2 {
		t.Fatalf("expected two runtime variants, got %v (%v)", runtimes, err)
	}
	for _, tc := range []struct{ page, want, absent string }{
		{"case", "toUpper:", "sqrt: Math.sqrt"},
		{"math", "sqrt: Math.sqrt", "toUpper:"},
	} {
		page, err := os.ReadFile(filepath.Join(out, generated, "pages", tc.page+".js"))
		if err != nil {
			t.Fatal(err)
		}
		found := false
		for _, runtime := range runtimes {
			if !strings.Contains(string(page), filepath.Base(runtime)) {
				continue
			}
			found = true
			source, err := os.ReadFile(runtime)
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(string(source), tc.want) || strings.Contains(string(source), tc.absent) {
				t.Errorf("%s received the wrong runtime", tc.page)
			}
			break
		}
		if !found {
			t.Errorf("%s did not import a generated runtime", tc.page)
		}
	}
	common, err := filepath.Glob(filepath.Join(out, generated, "common-*.js"))
	if err != nil || len(common) != 1 {
		t.Fatalf("common files %v: %v", common, err)
	}
	base, err := os.ReadFile(common[0])
	if err != nil || !strings.Contains(string(base), "function trace(") || strings.Contains(string(base), "sqrt: Math.sqrt") || strings.Contains(string(base), "toUpper:") {
		t.Fatalf("incorrect shared helpers: %v", err)
	}
	for _, file := range runtimes {
		src, err := os.ReadFile(file)
		if err != nil || !strings.Contains(string(src), filepath.Base(common[0])) || strings.Contains(string(src), "function trace(") {
			t.Fatalf("incorrect runtime split in %s: %v", file, err)
		}
	}
	if node, err := exec.LookPath("node"); err == nil {
		if err := os.WriteFile(filepath.Join(out, "package.json"), []byte(`{"type":"module"}`), 0644); err != nil {
			t.Fatal(err)
		}
		cmd := exec.Command(node, "--input-type=module", "-e", `
 import {run as upper} from "./pages/case.js";
 import {run as root} from "./pages/math.js";
 upper(); root(); upper();
 `)
		cmd.Dir = filepath.Join(out, generated)
		if got, err := cmd.CombinedOutput(); err != nil || strings.TrimSpace(string(got)) != "A\n2\nA" {
			t.Fatalf("%v: %s", err, got)
		}
	}
}

func TestPageStyleChunks(t *testing.T) {
	dir := t.TempDir()
	for name, source := range map[string]string{
		Manifest:            `{"pages":{"index.html":"home.rsc","sub/a.html":"other.rsc","sub/b.html":"other.rsc"},"styles":["base.css"],"pageStyles":{"index.html":["home.scss"],"sub/a.html":["base.css","a.css"]}}`,
		"public/index.html": marker, "public/sub/a.html": marker, "public/sub/b.html": marker,
		"public/base.css": "body { margin: 0 }", "public/a.css": "a { color: green }", "home.scss": "main { color: purple }",
		"home.rsc": stylePage("red"), "other.rsc": stylePage("blue"),
	} {
		file := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(file), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte(source), 0644); err != nil {
			t.Fatal(err)
		}
	}
	dist := filepath.Join(dir, "dist")
	var reports []PageReport
	if ds, err := Build(dir, dist, Options{ExtractCSS: true, PageReport: func(r PageReport) { reports = append(reports, r) }}); err != nil || len(ds) > 0 {
		t.Fatalf("%v %v", ds, err)
	}
	files, _ := filepath.Glob(filepath.Join(dist, generated, "styles-*.css"))
	if len(files) != 3 || len(reports) != 3 {
		t.Fatalf("%v %v", files, reports)
	}
	for i, r := range reports {
		html, err := os.ReadFile(filepath.Join(dist, r.Page))
		if err != nil {
			t.Fatal(err)
		}
		var css string
		for _, name := range r.Styles {
			data, err := os.ReadFile(filepath.Join(dist, name))
			if err != nil || strings.Count(string(html), `href="`+relativeURL(r.Page, name)+`"`) != 1 {
				t.Fatalf("%s: %s %v", name, html, err)
			}
			css += string(data)
		}
		if r.Styles[0] != "base.css" || strings.Count(css, "padding: 4px") != 1 || strings.Contains(css, "red") != (i == 0) || strings.Contains(css, "blue") != (i != 0) || strings.Contains(css, "purple") != (i == 0) || strings.Contains(css, "green") != (i == 1) {
			t.Errorf("%s: %s", r.Page, css)
		}
	}
}

func stylePage(color string) string {
	return `package app; use "rune:dom";
 public Element App(){ template { <main style="padding: 4px"><p style="color: ` + color + `">Text</p></main> } }
 protected int main(){ dom.renderApp(App,"#app"); return 0; }`
}
