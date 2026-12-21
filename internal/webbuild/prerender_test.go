package webbuild

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func buildFixture(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	for name, s := range files {
		file := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(file), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte(s), 0644); err != nil {
			t.Fatal(err)
		}
	}
	dist := filepath.Join(dir, "dist")
	if ds, err := Build(dir, dist, Options{SourceMap: true}); err != nil || len(ds) != 0 {
		t.Fatalf("%v %v", ds, err)
	}
	return dist
}

func TestStaticAndHydratedEntries(t *testing.T) {
	page := `<!doctype html><head>` + marker + `</head><body><div id="app"></div>`
	dir := buildFixture(t, map[string]string{
		Manifest:               `{"pages":{"index.html":"app.rsc","plain.html":"plain.rsc","fallback.html":"plain.rsc"}}`,
		"public/plain.html":    page,
		"public/fallback.html": page + `<div id="app"></div>`,
		"public/index.html": page + `<script>
 const original=document.querySelector("h1");
 document.addEventListener("DOMContentLoaded",()=>{
 const button=document.querySelector("button");
 button.click();
 if(original && original===document.querySelector("h1") &&
 document.querySelector("p").textContent==="Before 1 after" && button.textContent==="1" &&
 document.querySelector("strong").textContent==="Count: 1")
 document.body.dataset.result="passed";
 });
 </script>`,
		"plain.rsc": `package main; use "rune:dom";
 public Element App(){template {<p>{{ "<script>" }}</p>}}
 protected int main(){dom.renderApp(App,"#app");return 0;}`,
		"app.rsc": `package main; use "rune:dom";
 public Element Label(int count){template {<strong>Count: {{ count }}</strong>}}
 public Element App(){
 Signal<int> count=signal(0);
 template {<section><h1>Static title</h1><p>Before {{ count() }} after</p><button onclick={{ () => count.set(count()+1) }}>{{ count() }}</button><Label count={{ count() }}/></section>}
 }
 protected int main(){dom.renderApp(App,"#app");return 0;}`,
	})
	read := func(name string) string {
		b, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	plain := read("plain.html")
	if strings.Contains(plain, "<script") || strings.Contains(plain, "modulepreload") || !strings.Contains(plain, "&lt;script&gt;") {
		t.Error(plain)
	}
	if !strings.Contains(read("fallback.html"), "fallback.js") {
		t.Error("ambiguous mount must use JS")
	}
	js := read(generated + "/pages/index.js")
	if strings.Contains(js, "Static title") || !strings.Contains(read("index.html"), "<h1>Static title</h1>") {
		t.Fatal("heading should only occur in HTML")
	}
	read(generated + "/pages/index.js.map")
	if chrome := os.Getenv("RUNE_CHROME"); chrome != "" {
		server := httptest.NewServer(http.FileServer(http.Dir(dir)))
		defer server.Close()
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		out, err := exec.CommandContext(ctx, chrome, "--headless", "--disable-gpu", "--user-data-dir="+t.TempDir(), "--dump-dom", server.URL).CombinedOutput()
		if err != nil || !strings.Contains(string(out), `data-result="passed"`) {
			t.Fatalf("%v %s", err, out)
		}
	}
}

func TestDocsTree(t *testing.T) {
	dir := buildFixture(t, map[string]string{
		Manifest:          `{"docs":{"tree":true,"layout":"layout.html","content":"content","title":"Guide","description":"Example","sourceURL":"https://example.org/repo/"}}`,
		"public/site.css": "", "layout.html": `<title>{{.Title}}</title>{{.Content}}`,
		"content/README.md":      "# Welcome\n\n[Open](guide/intro.md#intro)",
		"content/guide/intro.md": "# Intro\n\n[Back](../README.md) [Source](../test.c)\n\n<script>alert(1)</script>",
	})
	for file, want := range map[string]string{"index.html": "./guide/intro.html#intro", "guide/intro.html": "../index.html"} {
		b, err := os.ReadFile(filepath.Join(dir, file))
		s := string(b)
		if err != nil || !strings.Contains(s, want) || strings.Contains(s, "<script") || file != "index.html" && !strings.Contains(s, "https://example.org/repo/test.c") {
			t.Errorf("%v %s", err, s)
		}
	}
}
