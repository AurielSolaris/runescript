package webbuild

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestWebPlatform(t *testing.T) {
	project := filepath.Join("..", "..", "examples", "web-platform")
	build := func(minify bool) (string, PageReport) {
		dist := filepath.Join(t.TempDir(), "dist")
		var report PageReport
		ds, err := Build(project, dist, Options{SourceMap: true, Minify: minify, SplitRoutes: true, PageReport: func(p PageReport) { report = p }})
		if err != nil || len(ds) > 0 {
			t.Fatal(ds, err)
		}
		if len(report.Routes) != 1 {
			t.Fatal(report.Routes)
		}
		return dist, report
	}
	raw, rawReport := build(false)
	dist, r := build(true)
	read := func(dir, file string) []byte {
		b, err := os.ReadFile(filepath.Join(dir, file))
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	entry := read(dist, r.Module)
	lazy := read(dist, r.Routes[0])
	if bytes.Contains(entry, []byte("About this notebook")) || !bytes.Contains(lazy, []byte("About this notebook")) || !bytes.Contains(entry, []byte("import(")) {
		t.Fatal("route not isolated")
	}
	if len(entry) >= len(read(raw, rawReport.Module)) || len(read(dist, r.Runtime)) >= len(read(raw, rawReport.Runtime)) {
		t.Fatal("minification did not reduce payload")
	}
	for _, file := range []string{r.Module, r.Routes[0]} {
		var m struct {
			Sources  []string
			Mappings string
		}
		if err := json.Unmarshal(read(dist, file+".map"), &m); err != nil || len(m.Sources) == 0 || !strings.HasSuffix(m.Sources[0], "main.rsc") || m.Mappings == "" {
			t.Fatal("missing RuneScript mappings", file, err)
		}
	}
	for _, absent := range []string{"sessionStorage", "clipboardReadText", "historyForward", "documentHidden", "std.html"} {
		if bytes.Contains(read(raw, rawReport.Runtime), []byte(absent)) {
			t.Errorf("unused %s shipped", absent)
		}
	}
	chrome := os.Getenv("RUNE_CHROME")
	if chrome == "" {
		return
	}
	html := string(read(dist, "index.html"))
	probe := `<script>
 const assert=(ok,why)=>{if(!ok) throw Error(why)};
 const query=s=>document.querySelector(s);
 let copied;
 const listeners=new Set();
 const add=window.addEventListener.bind(window),remove=window.removeEventListener.bind(window);
 window.addEventListener=(type,fn,...rest)=>{if(type==="resize")listeners.add(fn);add(type,fn,...rest)};
 window.removeEventListener=(type,fn,...rest)=>{if(type==="resize")listeners.delete(fn);remove(type,fn,...rest)};
 Object.defineProperty(navigator,"clipboard",{value:{writeText: text=>{copied=text;return Promise.resolve()}}});
 window.addEventListener("DOMContentLoaded", async()=>{
   try {
     assert(query("h1").textContent==="Notebook","context");
     assert(!performance.getEntriesByType("resource").some(e=>e.name.includes("/route-")),"early route fetch");
     query("#add").click();
     query("#add").click();
     assert(query("#totals").textContent==="2 drafts, 1 labels","map/set");
     assert(document.querySelectorAll("li").length===2,"array");
     query("#copy").click();
     await Promise.resolve();
     assert(copied==="New note" && query("output").textContent==="Copied","clipboard");
     navigator.clipboard.writeText=()=>Promise.reject(Error("denied"));
     query("#copy").click();
     await Promise.resolve();
     assert(query("output").textContent.includes("denied"),"permission failure");
     assert(listeners.size===1,"listener registration");
     location.hash="/about";
     for(let i=0;i<100&&document.title!=="About";i++) await new Promise(r=>setTimeout(r,10));
     assert(query("h1").textContent==="About this notebook" && query("p").textContent==="New note","lazy route");
     assert(listeners.size===0,"cleanup");
     // A synthetic click has no browser history activation. Record the call
     // and simulate the resulting hash change without leaving the test host.
     let backed=false;
     history.back=()=>{backed=true;location.hash="/"};
     query("button").click();
     for(let i=0;i<100&&document.title!=="Notes";i++) await new Promise(r=>setTimeout(r,10));
     assert(backed && query("#add"),"back navigation");
     document.body.dataset.result="passed";
   } catch(e){console.error(e.stack); document.body.textContent=e.stack}
 });
 </script>`
	if err := os.WriteFile(filepath.Join(dist, "index.html"), []byte(strings.Replace(html, "</body>", probe+"</body>", 1)), 0644); err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(http.FileServer(http.Dir(dist)))
	defer server.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	output, err := exec.CommandContext(ctx, chrome, "--headless", "--disable-gpu", "--user-data-dir="+t.TempDir(), "--virtual-time-budget=4000", "--dump-dom", server.URL).CombinedOutput()
	if err != nil || !bytes.Contains(output, []byte(`data-result="passed"`)) {
		t.Fatalf("%v %s", err, output)
	}
}

func TestRouteDependencies(t *testing.T) {
	root := t.TempDir()
	if err := os.Mkdir(filepath.Join(root, "public"), 0755); err != nil {
		t.Fatal(err)
	}
	for file, data := range map[string]string{
		Manifest:            `{"pages":{"index.html":"main.rsc","other.html":"simple.rsc"}}`,
		"public/index.html": marker + `<div id="app"></div>`,
		"public/other.html": marker,
		"simple.rsc":        `package simple; protected int main(){trace(123);return 0;}`,
		"main.rsc": `package demo;
 use "rune:dom";use "rune:router";
 public string shared(){return "shared payload";}
 public string inner(){return "route only";}
 public Element First(){template{<p>{{shared()}} {{inner()}}</p>}}
 public Element Second(){template{<p>{{shared()}}</p>}}
 public Element Home(){template{<p>home</p>}}
 protected int main(){
 router.route("/",Home);
 router.route("/first",First);
 router.route("/again",First);
 router.route("/second",Second);
 router.route("/always",Home);
 router.mount("#app","hash");
 return 0;}`,
	} {
		if err := os.WriteFile(filepath.Join(root, file), []byte(data), 0644); err != nil {
			t.Fatal(err)
		}
	}
	for _, minify := range []bool{false, true} {
		dist := filepath.Join(t.TempDir(), "dist")
		var pages []PageReport
		ds, err := Build(root, dist, Options{Minify: minify, SplitRoutes: true, PageReport: func(r PageReport) { pages = append(pages, r) }})
		if err != nil || len(ds) > 0 {
			t.Fatal(ds, err)
		}
		if len(pages) != 2 || len(pages[0].Routes) != 2 || len(pages[1].Routes) != 0 || pages[0].Common == "" {
			t.Fatal(pages)
		}
		read := func(file string) string {
			data, err := os.ReadFile(filepath.Join(dist, file))
			if err != nil {
				t.Fatal(err)
			}
			return string(data)
		}
		js := read(pages[0].Module)
		if !strings.Contains(js, "shared payload") || strings.Contains(js, "route only") || !strings.Contains(js, filepath.Base(pages[0].Runtime)) || !strings.Contains(read(pages[0].Runtime), filepath.Base(pages[0].Common)) {
			t.Fatal("bad entry imports")
		}
		routes := ""
		for _, file := range pages[0].Routes {
			if !strings.Contains(js, filepath.Base(file)) {
				t.Error(file)
			}
			routes += read(file)
		}
		if strings.Count(routes, "route only") != 1 || strings.Contains(routes, "shared payload") {
			t.Fatal("incorrect dependency partition")
		}
	}
}
