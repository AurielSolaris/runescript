package main

import (
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestNASMBuild(t *testing.T) {
	src := write(t, "package p; protected int main() { return 7; }")
	var stderr strings.Builder
	if code := cli([]string{"build", "--target", "asm", src}, io.Discard, &stderr); code != 0 {
		t.Fatalf("build exit %d: %s", code, &stderr)
	}
	asm, err := os.ReadFile(filepath.Join(filepath.Dir(src), "prog.asm"))
	if err != nil || !strings.Contains(string(asm), "global main") {
		t.Fatalf("assembly: %s, %v", asm, err)
	}
	src = write(t, "package p; protected int main() { float64 n = 1.0; trace((int) n); return 0; }")
	out := filepath.Join(filepath.Dir(src), "prog.asm")
	stderr.Reset()
	if code := cli([]string{"build", "--target", "asm", src}, io.Discard, &stderr); code != exitCompileError || !strings.Contains(stderr.String(), "conversion from float64 to int") {
		t.Fatalf("build exit %d: %s", code, &stderr)
	}
	if _, err := os.Stat(out); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("unsupported program produced output: %v", err)
	}
}

func TestNativeMatchesVM(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("native linking requires Linux amd64")
	}
	for _, tool := range []string{"nasm", "cc"} {
		if _, err := exec.LookPath(tool); err != nil {
			t.Skipf("%s is unavailable", tool)
		}
	}
	for _, tc := range []struct{ name, src string }{
		{"control flow and calls", `
public int step(int n, int offset) { return n * 2 + offset; }
protected int main() {
    int total = 0;
    int zero = 0;
    for (int i = 0; i < 8; i++) {
        if (i == 2) { continue; }
        if (i == 6) { break; }
        total = total + step(i, step(1, 4));
    }
    trace(total, true || 1 / zero == 1, !false);
    return 7;
}`},
		{"widened expression", `protected int main() { int n = 2147483647; trace((n + n) / 2); return 0; }`},
		{"narrow overflow", `protected int main() { int n = 2147483647; trace(n + 1); return 0; }`},
		{"intermediate overflow", `protected int main() { int n = 2147483647; trace(n * n * n % 17); return 0; }`},
		{"positive 128-bit product", `protected int main() { int64 n = -9223372036854775808; trace(n * n); return 0; }`},
		{"negative 128-bit product", `protected int main() { int64 n = -9223372036854775808; trace(n * 9223372036854775807); return 0; }`},
		{"wide addition", `protected int main() { int64 n = 9223372036854775807; trace(n + n); return 0; }`},
		{"wide subtraction", `protected int main() { int64 n = -9223372036854775808; trace(n - 1); return 0; }`},
		{"division overflow", `protected int main() { int64 n = -9223372036854775808; trace(n / -1); return 0; }`},
		{"remainder at boundary", `protected int main() { int64 n = -9223372036854775808; trace(n % -1); return 0; }`},
		{"remainder range", `protected int main() { int n = 2147483647; trace(n * n % (n * n + n)); return 0; }`},
		{"division by zero and trace order", `protected int main() { int z = 0; trace(9, 1 / z); return 0; }`},
		{"arguments evaluated left to right", `
public int seen(int n) { trace(n); return n; }
public int subtract(int a, int b) { return a - b; }
protected int main() { trace(subtract(seen(7), seen(2))); return 0; }`},
		{"conversion range", `protected int main() { int n = 128; trace((int8) n); return 0; }`},
		{"caught fault through finally", `
use "std:io";
public int divide(int n) { return 1 / n; }
protected int main() {
    try {
        try { trace(divide(0)); } finally { trace(7); }
    } catch (Error error) {
        io.error(error.message);
    }
    return 0;
}`},
		{"caught overflow and nullable bool", `
use "std:io";
protected int main() {
    bool pending;
    trace(pending);
    int64 n = -9223372036854775808;
    try { trace(n * n); } catch (Error error) { io.error(error.message); }
    try { if (pending) { trace(1); } } catch (Error error) { io.error(error.message); }
    return 0;
}`},
		{"embedded NUL in file diagnostic", `
use "std:io";
protected int main() {
    try { io.stream.close(io.stream.open("a\0b")); }
    catch (Error error) { io.error(error.message); }
    return 0;
}`},
		{"trace and binary stream output order", `
use "std:io";
protected int main() {
    io.Reader input = io.stream.open("/dev/zero");
    trace(3);
    io.stream.write(io.stream.read(input, 1));
    trace(4);
    io.stream.close(input);
    return 0;
}`},
		{"array compound bounds check runs before the value", `
public int value() { trace(99); return 1; }
protected int main() {
    Array<int> values = [7];
    try { values[1] += value(); }
    catch (RangeError error) { trace(error.message); }
    return 0;
}`},
		{"checked parsing distinguishes syntax and range", `
protected int main() {
    try { trace((int) "12.0"); }
    catch (TypeError error) { trace(error.message); }
    try { trace((int) "2147483648"); }
    catch (RangeError error) { trace(error.message); }
    trace((int64) "-9223372036854775808");
    return 0;
}`},
		{"JSON preserves keys and numbers and reports bad input", `
use "std:json";
protected int main() {
    json.Value data = json.parse("{\"x\":1,\"y\":1.00e+2,\"x\":7}");
    trace(json.stringify(data), json.asInt(json.get(data, "x")));
    try { trace(json.stringify(json.parse("[1,]"))); }
    catch (Error error) { trace(error.message); }
    return 0;
}`},
		{"call depth", `public int recurse(int n) { return recurse(n + 1); }
protected int main() { return recurse(0); }`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			src := write(t, "package p;\n"+tc.src)
			var wantOut, wantErr, buildErr strings.Builder
			wantCode := cli([]string{"run", "--color=never", src}, &wantOut, &wantErr)
			out := filepath.Join(filepath.Dir(src), "native")
			if code := cli([]string{"build", "--target", "native", "-o", out, src}, io.Discard, &buildErr); code != 0 {
				t.Fatalf("native build exit %d: %s", code, &buildErr)
			}
			cmd := exec.Command(out)
			var stdout, stderr strings.Builder
			cmd.Stdout, cmd.Stderr = &stdout, &stderr
			err := cmd.Run()
			code := 0
			if err != nil {
				var exit *exec.ExitError
				if !errors.As(err, &exit) {
					t.Fatal(err)
				}
				code = exit.ExitCode()
			}
			if code != wantCode || stdout.String() != wantOut.String() || stderr.String() != wantErr.String() {
				t.Fatalf("native exit %d, stdout %q, stderr %q\nVM exit %d, stdout %q, stderr %q", code, &stdout, &stderr, wantCode, &wantOut, &wantErr)
			}
		})
	}
}
