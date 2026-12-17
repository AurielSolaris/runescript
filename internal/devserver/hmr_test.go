package devserver

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/AurielSolaris/runescript/internal/jsbuild"
	"github.com/AurielSolaris/runescript/internal/jsgen"
)

func TestHotReplacement(t *testing.T) {
	chrome := os.Getenv("RUNE_CHROME")
	if chrome == "" {
		t.Skip("set RUNE_CHROME for live browser updates")
	}
	dir := t.TempDir()
	public := filepath.Join(dir, "public")
	if err := os.Mkdir(public, 0755); err != nil {
		t.Fatal(err)
	}
	css := filepath.Join(public, "app.css")
	if err := os.WriteFile(css, []byte("body{--revision:first}"), 0644); err != nil {
		t.Fatal(err)
	}
	const source = `package main;
use "rune:dom";
public Element Counter(){
 Signal<int> count = signal(1);
 Computed<int> doubled = computed(() => count()*2);
 dom.effect(() => trace(doubled()));
 template {
  <section css:scope="button { color: rgb(1, 2, 3); }">
    <button id="inc" class:active={{ count()>1 }} style:--test={{ "blue" }}
       onclick.once={{ (MouseEvent e) => count.set(count()+1) }}>Old {{ doubled() }}</button>
  </section>
 }
}
protected int main(){ dom.renderApp(Counter,"#app"); return 0; }`
	builds := []Build{}
	for _, src := range []string{source, strings.ReplaceAll(strings.ReplaceAll(source, "Old", "New"), "*2", "*3")} {
		js, ds, err := jsbuild.Build("main.rsc", []byte(src), jsgen.Options{Development: true, SourceMap: true})
		if err != nil || len(ds) > 0 {
			t.Fatalf("build %v %v", ds, err)
		}
		builds = append(builds, Build{JS: js})
	}
	index := `<!doctype html><head>
 <link rel="stylesheet" href="/app.css">
 <!-- runescript -->
 </head><body><main id="app"></main><button id="outside">Outside</button>
 <img src="/hold" alt="">
 <script type="module">
 const delay=()=>new Promise(resolve=>setTimeout(resolve,20));
 const assert=(ok,msg)=>{if(!ok)throw Error(msg)};
 const state=()=>window.__runescript.inspect();
 const wait=async fn=>{for(let i=0;i<200;i++){if(fn())return;await delay()}throw Error("timeout: "+fn)};
 try {
   await wait(()=>state().version===1);
   const before=document.querySelector("#inc");
   before.click();before.click();
   assert(state().signals[0].value===2 && state().effects[0]===2,"once or effect");
   assert(before.classList.contains("active") && before.style.getPropertyValue("--test")==="blue","style bindings");
   assert(getComputedStyle(before).color==="rgb(1, 2, 3)" && getComputedStyle(document.querySelector("#outside")).color!=="rgb(1, 2, 3)","scoped CSS");
   await fetch("/rebuild");
   await wait(()=>state().update==="HMR");
   const after=document.querySelector("#inc");
   assert(before!==after && after.textContent.trim()==="New 6","module or state");
   assert(state().listeners.length===1 && state().components.length===1,"inspector");
   assert(document.querySelector("aside").textContent.includes("Counter.count"),"panel");
   await fetch("/styles");
   await wait(()=>state().update==="CSS");
   assert(document.querySelector("#inc")===after && getComputedStyle(document.body).getPropertyValue("--revision")==="second","CSS swap");
   document.body.dataset.result="success";
 } catch(e) { document.body.dataset.failure=String(e); }
 finally { await fetch("/done"); }
 </script></body>`
	if err := os.WriteFile(filepath.Join(public, "index.html"), []byte(index), 0644); err != nil {
		t.Fatal(err)
	}
	s := New(filepath.Join(dir, "main.rsc"), func() Build {
		b := builds[0]
		if len(builds) > 1 {
			builds = builds[1:]
		}
		return b
	}, io.Discard)
	s.DevTools = true
	s.Rebuild()
	hold := make(chan struct{}, 1)
	handler := s.Handler()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/hold":
			select {
			case <-hold:
			case <-r.Context().Done():
			case <-time.After(12 * time.Second):
			}
		case "/done":
			select {
			case hold <- struct{}{}:
			default:
			}
		case "/rebuild":
			s.Changed([]string{filepath.Join(dir, "main.rsc")})
		case "/styles":
			if err := os.WriteFile(css, []byte("body{--revision:second}"), 0644); err != nil {
				t.Error(err)
			}
			s.Changed([]string{css})
		default:
			handler.ServeHTTP(w, r)
		}
	}))
	defer srv.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 18*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, chrome, "--headless", "--disable-gpu", "--user-data-dir="+t.TempDir(), "--dump-dom", srv.URL).CombinedOutput()
	if err != nil || !strings.Contains(string(out), `data-result="success"`) {
		t.Fatalf("%v %s", err, out)
	}
}
