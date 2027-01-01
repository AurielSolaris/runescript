package main

import (
	"errors"
	"io"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestNativeAsync(t *testing.T) {
	for _, arch := range []string{"x86-64", "x86"} {
		t.Run(arch, func(t *testing.T) {
			requireNativeExecution(t, arch)
			for _, fixture := range []struct {
				name, source string
			}{
				{"tasks", `package p;
use "std:async" as tasks;
private void immediate() { trace("immediate"); }
private void fail() { throw new RangeError("callback failure"); }
private void finalTask() { trace("post-main"); }
private string allocate() {
    string buffer = "";
    for (int i = 0; i < 3000; i++) { buffer += "x"; }
    return buffer;
}
private class Job {
    private string name = "bound callback";
    public void run() {
        tasks.await(tasks.spawn(immediate));
        trace(this.name);
    }
}
protected int main() {
    tasks.Task timer = tasks.after(15, new Job().run);
    if (allocate() == "") { return 2; }
    trace("main");
    tasks.await(timer);
    tasks.await(timer);
    tasks.Task failed = tasks.spawn(fail);
    try { tasks.await(failed); }
    catch (RangeError e) { trace(e.message); }
    try { tasks.after(-1, immediate); }
    catch (RangeError e) { trace(e.message); }
    tasks.spawn(finalTask);
    return 7;
}`},
				{"uncaught", `package p;
use "std:async";
private void fail() { throw new Error("unawaited failure"); }
protected int main() { async.spawn(fail); return 0; }
`},
			} {
				t.Run(fixture.name, func(t *testing.T) {
					src := write(t, fixture.source)
					var want strings.Builder
					code := cli([]string{"run", "--color=never", "--allow", "ASX-WARN-005", src}, &want, &want)
					out := filepath.Join(t.TempDir(), "native")
					var buildErr strings.Builder
					if status := cli([]string{"build", "--target", "native", "--arch", arch, "-o", out, src}, io.Discard, &buildErr); status != 0 {
						t.Fatalf("build: %s", &buildErr)
					}
					got, err := exec.Command(out).CombinedOutput()
					var exit *exec.ExitError
					status := 0
					if errors.As(err, &exit) {
						status = exit.ExitCode()
					} else if err != nil {
						t.Fatal(err)
					}
					if status != code || string(got) != want.String() {
						t.Fatalf("native exit %d, output %q; VM exit %d, output %q", status, got, code, &want)
					}
				})
			}
		})
	}
}
