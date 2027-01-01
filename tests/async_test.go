package tests

import (
	"bytes"
	"errors"
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/AurielSolaris/runescript/internal/diagnostics"
	"github.com/AurielSolaris/runescript/internal/driver"
	"github.com/AurielSolaris/runescript/internal/ir"
	"github.com/AurielSolaris/runescript/internal/jsbuild"
	"github.com/AurielSolaris/runescript/internal/jsgen"
	"github.com/AurielSolaris/runescript/internal/runtime"
	"github.com/AurielSolaris/runescript/stdlib"
)

func TestAsyncInGoVM(t *testing.T) {
	const source = `package app;
use "std:async" as tasks;
use "std:time";

private void immediate() { trace("immediate"); }
private void delayed() { trace("delayed"); }
private void postMain() { trace("post-main"); }
private void failTask() { throw new RangeError("task failure"); }

protected int main() {
    float64 start = time.now();
    tasks.spawn(immediate);
    tasks.Task timer = tasks.after(15, delayed);
    trace("main");
    tasks.await(timer);
    tasks.await(timer);
    if (time.last(start) < 0.01) { return 1; }
    tasks.Task failure = tasks.spawn(failTask);
    try { tasks.await(failure); }
    catch (RangeError e) { trace(e.message); }
    tasks.spawn(postMain);
    return 7;
}`
	info, ds, err := driver.CheckInput(driver.Memory("async.rsc", []byte(source)))
	if len(ds) != 0 || err != nil {
		t.Fatalf("check: %v, %v", ds, err)
	}
	p := ir.Lower(info)
	if err := ir.Verify(p); err != nil {
		t.Fatal(err)
	}
	for name, run := range map[string]func(*ir.Program, *stdlib.Env) (int, error){
		"tree": runtime.RunEnv, "compiled": runtime.RunCompiledEnv, "registers": runtime.RunRegisterEnv,
	} {
		t.Run(name, func(t *testing.T) {
			var out bytes.Buffer
			code, err := run(p, stdlib.NewEnv(&out, io.Discard, nil, nil))
			if code != 7 || err != nil {
				t.Fatalf("exit %d, error %v", code, err)
			}
			if got, want := out.String(), "main\nimmediate\ndelayed\ntask failure\npost-main\n"; got != want {
				t.Errorf("output %q, want %q", got, want)
			}
		})
	}
}

func TestAsyncUnawaitedFailure(t *testing.T) {
	const source = `package app;
use "std:async";
private void work() { throw new Error("task failed"); }
protected int main() { async.spawn(work); return 0; }`
	_, ds, err := driver.RunInput(driver.Memory("async.rsc", []byte(source)), io.Discard)
	var failure *runtime.Error
	if len(ds) != 0 || !errors.As(err, &failure) ||
		failure.Diag.Code != diagnostics.RunUncaught || failure.Diag.Span.Start.Line != 3 {
		t.Fatalf("diagnostics %v, error %v", ds, err)
	}
}

func TestAsyncRejectedOnWeb(t *testing.T) {
	const source = `package app;
use "std:async";
private void work() {}
protected int main() { async.spawn(work); return 0; }`
	for _, opts := range []jsgen.Options{{BrowserEntry: true}, {BrowserOnly: true}} {
		_, ds, err := jsbuild.Build("async.rsc", []byte(source), opts)
		if err != nil || len(ds) != 1 || ds[0].Code != diagnostics.TargetNoJavaScript {
			t.Fatalf("diagnostics %v, error %v", ds, err)
		}
	}
}

func TestAsyncNodeEventLoop(t *testing.T) {
	path := node(t)
	const source = `package app;
use "std:async" as tasks;

private void work() { trace("task"); }
private void failure() { throw new RangeError("task failure"); }
private void onExit() { trace("post-main"); }
private int wait() {
    tasks.await(tasks.after(30, work));
    return 2;
}
private class Counter {
    public static int n = wait();
    public int value = 1;
    public void() then = () => trace("unexpected host continuation");
}
private Counter pendingCounter() {
    tasks.await(tasks.spawn(() => {}));
    return new Counter();
}

protected int main() {
    trace("main");
    int() operation = wait;
    Array<int> counts = [1];
    Counter() makeCounter = pendingCounter;
    Counter c = makeCounter();
    counts[0] += operation();
    c.value += operation();
    Counter.n += operation();
    trace(counts[0], c.value, Counter.n);
    tasks.Task failed = tasks.spawn(failure);
    try { tasks.await(failed); }
    catch (RangeError e) { trace(e.message); }
    tasks.spawn(onExit);
    return 7;
}`
	module := compileJS(t, []byte(source))
	h := filepath.Join(filepath.Dir(module), "event-loop.mjs")
	if err := os.WriteFile(h, []byte(`import { run } from "./prog.mjs";
const code = await run({ trace(line) {
  console.log(line);
  if (line === "main") setTimeout(() => console.log("host timer"), 0);
}});
process.exitCode = code;
`), 0o644); err != nil {
		t.Fatal(err)
	}
	out, stderr, code := runNode(t, path, h)
	if out != "main\nhost timer\ntask\ntask\ntask\ntask\n3 3 4\ntask failure\npost-main\n" || stderr != "" || code != 7 {
		t.Fatalf("stdout %q, stderr %q, exit %d", out, stderr, code)
	}
	out, stderr, code = runNode(t, path, module)
	if out != "main\ntask\ntask\ntask\ntask\n3 3 4\ntask failure\npost-main\n" || stderr != "" || code != 7 {
		t.Fatalf("CLI stdout %q, stderr %q, exit %d", out, stderr, code)
	}
}

func TestAsyncNodeUnawaitedFailure(t *testing.T) {
	path := node(t)
	src := []byte(`package app;
use "std:async";
private void failTask() { throw new Error("unobserved"); }
protected int main() { async.spawn(failTask); return 0; }`)
	if got, want := runJS(t, path, src), interpret(t, src); got != want {
		t.Fatalf("Node %+v, VM %+v", got, want)
	}
}

func TestAsyncNodeRejectsSuspendingSortComparator(t *testing.T) {
	const source = `package app;
use "std:async";
private bool compare(int a, int b) {
    async.await(async.spawn(() => {}));
    return a < b;
}
protected int main() {
    Array<int> items = [2, 1];
    items.sort(compare);
    return 0;
}`
	_, ds, err := jsbuild.Build("async.rsc", []byte(source), jsgen.Options{})
	if err != nil || len(ds) != 1 || ds[0].Code != diagnostics.TargetNoJavaScript {
		t.Fatalf("diagnostics %v, error %v", ds, err)
	}
}
