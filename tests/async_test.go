package tests

import (
	"bytes"
	"errors"
	"io"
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

func TestAsyncRejectedOnJavaScript(t *testing.T) {
	const source = `package app;
use "std:async";
private void work() {}
protected int main() { async.spawn(work); return 0; }`
	_, ds, err := jsbuild.Build("async.rsc", []byte(source), jsgen.Options{})
	if err != nil || len(ds) != 1 || ds[0].Code != diagnostics.TargetNoJavaScript {
		t.Fatalf("diagnostics %v, error %v", ds, err)
	}
}
