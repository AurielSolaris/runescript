package tests

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/AurielSolaris/runescript/internal/driver"
	"github.com/AurielSolaris/runescript/internal/jsbuild"
	"github.com/AurielSolaris/runescript/internal/jsgen"
)

func browserJS(t *testing.T, src string) string {
	t.Helper()
	js, diags, err := jsbuild.BuildInput(driver.Memory("main.rsc", []byte(src)), jsgen.Options{Version: "test"})
	if err != nil || diags != nil {
		t.Fatalf("%v %v", diags, err)
	}
	return string(js)
}

func TestBrowserReachability(t *testing.T) {
	src := string(read(t, "../examples/web/counter/app.rsc"))
	base := browserJS(t, src)
	extra := browserJS(t, strings.Replace(src, "package main;", "package main; use \"rune:router\"; use \"rune:events\";", 1))
	if base != extra || strings.Contains(base, "routeRender") || strings.Contains(base, "domFocus") {
		t.Fatal("unused browser helpers in counter or import changed output")
	}
	browserJS(t, string(read(t, "../examples/browser/main.rsc")))
}

func TestBrowserNavigation(t *testing.T) {
	chrome := os.Getenv("RUNE_CHROME")
	if chrome == "" {
		t.Skip("set RUNE_CHROME to a Chromium executable")
	}
	src := string(read(t, "../examples/browser/main.rsc"))
	for _, mode := range []string{"hash", "history"} {
		t.Run(mode, func(t *testing.T) {
			js := browserJS(t, strings.Replace(src, `"hash"`, `"`+mode+`"`, 1))
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path == "/app.js" {
					w.Header().Set("Content-Type", "text/javascript")
					w.Write([]byte(js))
					return
				}
				w.Header().Set("Content-Type", "text/html")
				w.Write([]byte(`<div id="app"></div><script type="module">
 import {run} from "/app.js";
 const assert=(ok,msg)=>{if(!ok)throw Error(msg)};
 try {
   const logs=[];
   run({trace:s=>logs.push(s)});
   await Promise.resolve();
   const input=document.querySelector("input");
   assert(input && document.activeElement===input,"focus");
   const type=value=>{
     input.value=value;
     input.dispatchEvent(new InputEvent("input"));
   };
   const key=(key,ctrlKey=false)=>input.dispatchEvent(new KeyboardEvent("keydown",{key,ctrlKey,cancelable:true}));
   const form=document.querySelector("form");
   const submit=()=>form.dispatchEvent(new SubmitEvent("submit",{cancelable:true}));
   type("hello");
   assert(!submit() && input.value==="","submit and reset");
   assert(document.querySelector("output").textContent==="> hello","signal");
   type("draft");
   assert(!key("ArrowUp") && input.value==="hello","recall");
   assert(!key("ArrowDown") && input.value==="draft","draft");
   assert(!key("l",true) && document.querySelector("output").textContent==="","clear");
   type("help");
   assert(!submit(),"preventDefault");
   assert(document.querySelector("h1").textContent==="terminal","param");
   assert(document.querySelector("p").textContent==="prompt","query");
   assert(logs.length===1 && submit() && key("ArrowUp"),"cleanup");
   document.querySelector("button").click();
   assert(document.querySelector("input"),"replace");
   const hash=location.hash!=="";
   function visit(path) {
     history.replaceState(null,"",hash ? "#"+path : path);
     window.dispatchEvent(new Event(hash?"hashchange":"popstate"));
   }
   visit("/docs/first%20steps?from=two+words");
   assert(document.querySelector("h1").textContent==="first steps","decoded param");
   assert(document.querySelector("p").textContent==="two words","decoded query");
   visit("/missing");
   assert(document.querySelector("p").textContent==="Page not found","fallback");
   document.body.dataset.result="passed";
 } catch(e){ document.body.textContent=e.stack; }
 </script>`))
			}))
			defer server.Close()
			ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
			defer cancel()
			out, err := exec.CommandContext(ctx, chrome, "--headless", "--disable-gpu", "--user-data-dir="+t.TempDir(), "--dump-dom", server.URL).CombinedOutput()
			if err != nil || !strings.Contains(string(out), `data-result="passed"`) {
				t.Fatalf("%v\n%s", err, out)
			}
		})
	}
}

// Page navigation would unload a real test document. Record the requested
// destinations and check that stop releases the mounted component.
func TestBrowserPageLifecycle(t *testing.T) {
	dir := t.TempDir()
	src := `package main;
use "rune:dom";
use "rune:router";
public Element Page(){
    ElementRef ref = dom.ref();
    Signal<string> value = signal("");
    private void changed(InputEvent e) { value.set(e.value); }
    trace(ref.ready());
    dom.onMount(() => trace(ref.ready()));
    dom.onDestroy(() => trace(ref.ready()));
    template {
        <div>
            <input ref={{ ref }} oninput={{ changed }}>
            <output>{{ value() }}</output>
            <button id="go" onclick={{ () => router.navigate("/about") }}>Go</button>
            <button id="replace" onclick={{ () => router.replace("/next") }}>Next</button>
            <button id="stop" onclick={{ () => router.stop() }}>Stop</button>
        </div>
    }
}
protected int main(){
    router.route("/docs/:name",Page);
    router.mount("#app","page");
    return 0;
}`
	buildDOM(t, dir, driver.Memory("page.rsc", []byte(src)))
	script := `import {install} from "./fakedom.mjs";
 import {run} from "./prog.mjs";
 import assert from "node:assert/strict";
 const doc=install();
 const app=doc.createElement("div");
 app.setAttribute("id","app");
 doc.body.appendChild(app);
 const log=[];
 globalThis.window=new EventTarget();
 globalThis.location={pathname:"/docs/first",search:"",assign:x=>log.push(x),replace:x=>log.push(x)};
 run({trace:x=>log.push(x)});
 const input=doc.querySelector("input");
 input.isConnected=true;
 await Promise.resolve();
 input.value="test";
 input.dispatch("input");
 assert.equal(doc.querySelector("output").textContent,"test");
 doc.querySelector("#go").click();
 doc.querySelector("#replace").click();
 doc.querySelector("#stop").click();
 assert.equal(app.firstChild,null);
 window.dispatchEvent(new Event("popstate"));
 assert.equal(app.firstChild,null);
 assert.deepEqual(log,["false","true","/about","/next","false"]);`
	cmd := exec.Command(node(t), "--input-type=module", "-e", script)
	cmd.Dir = dir
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
}

// Exercise subscriptions and timers deterministically, including the case
// where an effect stops depending on the signal that last woke it.
func TestReactiveScope(t *testing.T) {
	dir := t.TempDir()
	src := `package main;
use "rune:dom";
use "rune:scheduler";

public Element Panel() {
    Signal<int> a = signal(1);
    Signal<int> b = signal(10);
    Signal<bool> first = signal(true);
    Computed<int> doubled = computed(() => a()*2);
    Computed<int> selected = dom.computed(() => {
        if (first()) { return doubled.get(); }
        return b();
    });
    dom.effect(() => {
        trace(selected());
        dom.untrack(() => trace(b()));
        dom.onCleanup(() => trace("cleanup"));
    });
    dom.onMount(() => {
        trace("mount");
        scheduler.interval(100, () => trace("tick"));
        scheduler.timeout(200, () => trace("late"));
        scheduler.frame((float64 time) => trace(time));
    });
    dom.onUpdate(() => trace("update"));
    dom.onDestroy(() => trace("destroy"));
    private void change() {
        dom.batch(() => { a.set(2); a.set(3); });
        dom.nextTick(() => trace("next"));
    }
    template {
        <section>
            <output>{{ selected() }}</output>
            <button id="change" onclick={{ change }}>Change</button>
            <button id="other" onclick={{ () => b.set(20) }}>Other</button>
            <button id="swap" onclick={{ () => first.set(false) }}>Swap</button>
            <button id="close" onclick={{ () => dom.unmount("#app") }}>Close</button>
        </section>
    }
}
protected int main(){dom.renderApp(Panel,"#app");return 0;}`
	buildDOM(t, dir, driver.Memory("scope.rsc", []byte(src)))
	script := `import {install} from "./fakedom.mjs";
 import {run} from "./prog.mjs";
 import assert from "node:assert/strict";
 const doc=install();
 const app=doc.createElement("div");
 app.setAttribute("id","app");
 doc.body.appendChild(app);
 const log=[], tasks=new Set();
 const schedule=fn=>{tasks.add(fn);return fn};
 const clear=id=>tasks.delete(id);
 Object.assign(globalThis,{setInterval:schedule,setTimeout:schedule,requestAnimationFrame:schedule,
    clearTimeout:clear,clearInterval:clear,cancelAnimationFrame:clear});
 const click=id=>doc.querySelector("#"+id).click();
 run({trace:line=>log.push(line)});
 await Promise.resolve();
 assert.deepEqual(log.splice(0),["2","10","mount"]);
 assert.equal(tasks.size,3);
 click("other");
 assert.deepEqual(log,[]);
 click("change");
 assert.equal(doc.querySelector("output").textContent,"6");
 await Promise.resolve();
 assert.deepEqual(log.splice(0),["cleanup","6","20","update","next"]);
 click("swap");
 await Promise.resolve();
 assert.deepEqual(log.splice(0),["cleanup","20","20","update"]);
 click("close");
 assert.deepEqual(log.splice(0),["cleanup","destroy"]);
 assert.equal(tasks.size,0);
 assert.equal(app.firstChild,null);`
	cmd := exec.Command(node(t), "--input-type=module", "-e", script)
	cmd.Dir = dir
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
}
