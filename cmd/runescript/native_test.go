package main

import (
	"debug/elf"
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

func TestNASMGraphicsDependency(t *testing.T) {
	t.Setenv("PKG_CONFIG_PATH", "")
	t.Setenv("PKG_CONFIG_LIBDIR", t.TempDir())
	src := write(t, `package p;
use "rune.gfx";
protected int main() {
    gfx.openWindow(320, 240, "Graphics");
    gfx.beginFrame();
    gfx.clear(gfx.rgba(10, 20, 30, 255));
    gfx.endFrame();
    gfx.closeWindow();
    return 0;
}`)
	for _, arch := range []string{"x86-64", "x86"} {
		t.Run(arch, func(t *testing.T) {
			dir := t.TempDir()
			out := filepath.Join(dir, "graphics.asm")
			var stderr strings.Builder
			if code := cli([]string{"build", "--target", "asm", "--arch", arch, "-o", out, src}, io.Discard, &stderr); code != 0 {
				t.Fatalf("assembly exit %d: %s", code, &stderr)
			}
			asm, err := os.ReadFile(out)
			if err != nil || !strings.Contains(string(asm), "requires system raylib") ||
				!strings.Contains(string(asm), "call rs_host") {
				t.Fatalf("missing graphics host call or link marker: %v", err)
			}
			if runtime.GOOS != "linux" || (runtime.GOARCH != "amd64" && runtime.GOARCH != "386") {
				return
			}
			if _, err := exec.LookPath("nasm"); err != nil {
				return
			}
			stderr.Reset()
			out = filepath.Join(dir, "graphics")
			code := cli([]string{"build", "--target", "native", "--arch", arch, "-o", out, src}, io.Discard, &stderr)
			if code == 0 || strings.TrimSpace(stderr.String()) != "runescript: raylib not installed" {
				t.Fatalf("missing Raylib exit %d: %s", code, &stderr)
			}
			if _, err := os.Stat(out); !errors.Is(err, os.ErrNotExist) {
				t.Fatalf("failed link produced an executable: %v", err)
			}
		})
	}
}

func TestNativeMatchesVM(t *testing.T) {
	for _, arch := range []string{"x86-64", "x86"} {
		t.Run(arch, func(t *testing.T) { nativeMatchesVM(t, arch) })
	}
}

func TestNativeClassObjects(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("native linking requires Linux amd64")
	}
	for _, tool := range []string{"nasm", "cc"} {
		if _, err := exec.LookPath(tool); err != nil {
			t.Skipf("%s is unavailable", tool)
		}
	}
	src := write(t, `package p;
public class Counter {
    public int value = 1;
    public Counter(int n) { this.value = n; }
    public void add(int n) { this.value += n; }
}
protected int main() {
    Counter a = new Counter(4);
    Counter b = a;
    b.add(3);
    trace(a.value, a == b);
    Counter c = new Counter(9);
    trace(a == c, c.value);
    return 0;
}`)
	var want, vmErr, buildErr strings.Builder
	if code := cli([]string{"run", "--color=never", src}, &want, &vmErr); code != 0 {
		t.Fatalf("VM: %s", &vmErr)
	}
	out := filepath.Join(t.TempDir(), "native")
	if code := cli([]string{"build", "--target", "native", "-o", out, src}, io.Discard, &buildErr); code != 0 {
		t.Fatalf("build: %s", &buildErr)
	}
	got, err := exec.Command(out).CombinedOutput()
	if err != nil || string(got) != want.String() {
		t.Fatalf("native: %q (%v), VM: %q", got, err, &want)
	}
}
func nativeMatchesVM(t *testing.T, arch string) {
	requireNativeExecution(t, arch)
	for _, name := range []string{"inheritance", "interface_variants", "classes", "class_members", "array_methods", "string_objects"} {
		t.Run(name, func(t *testing.T) {
			fixture := filepath.Join("..", "..", "tests", "testdata", "js", name)
			want, err := os.ReadFile(fixture + ".out")
			if err != nil {
				t.Fatal(err)
			}
			out := filepath.Join(t.TempDir(), "native")
			var buildErr strings.Builder
			if code := cli([]string{"build", "--target", "native", "--arch", arch, "-o", out, fixture + ".rsc"}, io.Discard, &buildErr); code != 0 {
				t.Fatalf("native build exit %d: %s", code, &buildErr)
			}
			got, err := exec.Command(out).CombinedOutput()
			if err != nil || strings.TrimSuffix(string(got), "\n") != strings.TrimSuffix(string(want), "\n") {
				t.Fatalf("native: %q (%v)\nwant: %q", got, err, want)
			}
		})
	}
	nativeCoreCases(t, arch)
}

func requireNativeExecution(t *testing.T, arch string) {
	t.Helper()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("native linking requires Linux amd64")
	}
	for _, tool := range []string{"nasm", "cc"} {
		if _, err := exec.LookPath(tool); err != nil {
			t.Skipf("%s is unavailable", tool)
		}
	}
	if arch == "x86" {
		exe := filepath.Join(t.TempDir(), "probe")
		cc := exec.Command("cc", "-m32", "-x", "c", "-", "-o", exe)
		cc.Stdin = strings.NewReader("int main(void) { return 0; }")
		if out, err := cc.CombinedOutput(); err != nil {
			t.Skipf("32-bit C toolchain unavailable: %s", out)
		}
		if err := exec.Command(exe).Run(); err != nil {
			t.Skipf("cannot execute ELF32: %v", err)
		}
	}
}

func nativeCoreCases(t *testing.T, arch string) {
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
		{"packed integers and widening through aliases", `
protected int main() {
    Array<int64> a = [-2147483648, 2147483647, -7];
    Array<int64> alias = a;
    trace(a[0], a[1], a[2]);
    alias[1] += 1;
    a[0] = -9223372036854775808;
    trace(alias[0], a[1], alias[2]);
    for (int i = 0; i < 64; i++) { a.push((int64) i); }
    trace(alias[66], alias[1], alias[2]);
    Array<int64> b = [-1, 2];
    b.push(-2147483649);
    trace(b[0], b[1], b[2]);
    Array<int64> c = [-2, 9223372036854775807, 3];
    trace(c[0], c[1], c[2]);
    Array<uint32> u = [4294967295, 2147483648];
    Array<int8> small = [-128, 127];
    trace(u[0], u[1], small[0], small[1]);
    return 0;
}`},
		{"array receiver survives resizing and widening", `
public int64 change(Array<int64> a) {
    a.push(4294967296);
    return 10;
}
protected int main() {
    Array<int64> a = [-3];
    a[0] += change(a);
    trace(a[0], a[1]);
    return 0;
}`},
		{"loop bounds and register preservation", `
use "std:string";
public int fail(int d) {
    int x = 0;
    for (int i = 0; i < 3; i++) { x += i; }
    return x / d;
}
public int caught(int d) {
    try { return fail(d); } catch (RangeError e) { return 2; }
}
protected int main() {
    Array<int> a = [1, 2];
    Array<int> other = a;
    int total = 0;
    for (int i = 0; i < a.length; i++) {
        if (i == 1) { other.push(3); }
        total += a[i];
    }
    string text = "abcd";
    for (int i = 0; i < string.len(text); i++) {
        total += caught(0);
        text = "ab";
    }
    int limit = 5;
    for (int j = 0; j < limit - 1; j++) {
        limit--;
        total++;
    }
    string fixed = "xyz";
    for (int k = 0; k < string.len(fixed); k++) { total += caught(0); }
    trace(total);
    return 0;
}`},
		{"checked slots and aliases", `
protected int main() {
    Array<int> a = [4, 9];
    Array<int> alias = a;
    alias[0] += a[1];
    trace(a[0], a[1]);
    int bad = -1;
    try { trace(a[bad]); } catch (RangeError e) { trace(e.message); }
    try { a[a.length] = 1; } catch (RangeError e) { trace(e.message); }
    a[1] = 2147483647;
    try { alias[1] += 1; } catch (RangeError e) { trace(e.message); }
    trace(a[0], a[1]);
    return 0;
}`},
		{"null array access", `
protected int main() {
    Array<int> a;
    try { trace(a[0]); } catch (Error e) { trace(e.message); }
    try { a[0] = 2; } catch (Error e) { trace(e.message); }
    return 0;
}`},
		{"string comparison paths", `
protected int main() {
    Array<string> words = ["b", "a", "", "ab", "é"];
    string missing;
    trace(words[0] != words[1], words[1] == "a", words[1] != words[0]);
    trace(words[2] == "", words[3] != words[1], words[4] == "é");
    trace(missing == words[0], missing == missing);
    return 0;
}`},
		{"clock units", `
use "std:time";
protected int main() {
    float64 s = time.now();
    int64 ns = time.nowNanoSec();
    time.sleep(5);
    trace(time.nowMilliSec() >= ns / 1000000, time.last(s) >= 0.004);
    time.sleep(-1);
    return 0;
}`},
		{"sets grow, share references, and reject duplicates", `
protected int main() {
    Set<string> keys = ["first", "second"];
    Set<string> alias = keys;
    for (int i = 0; i < 100; i++) { alias.append((string) i); }
    trace(keys.contains("first"), keys.contains("99"), keys.contains("absent"));
    try { alias.append("99"); } catch (Error error) { trace(error.message); }
    try { Set<int> dup = [1, 1]; trace(dup.isNull); }
    catch (Error error) { trace(error.message); }
    trace(keys.contains("99"));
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
		{"wide numeric slots and comparisons", `protected int main() {
    int64 a = -9223372036854775808;
    try { trace(a + a); } catch (RangeError e) { trace(e.message); }
    int64 b = 4294967296;
    trace(a < b, b > b - 1, a < a + 1, b >= b, a != b);
    Array<float64> values = [1.25, -2.5];
    trace(values[0] * values[1], (float64) b, (float32) values[0]);
    return 0;
}`},
		{"collector keeps reference slots alive", `protected int main() {
    Array<string> keys = [];
    for (int i = 0; i < 100; i++) { keys.push((string) i); }
    for (int i = 0; i < 100000; i++) { string temp = (string) i + "!"; if (temp == "") { return 1; } }
    trace(keys[0], keys[51], keys[99]);
    return 0;
}`},
		{"locale independent float parsing and shortest formatting", `use "std:json";
protected int main() {
    string pi = "3.141592653589793";
    float64 x = (float64) pi;
    trace(x, (float32) pi, (string) x, (float64) "1.20e-7");
    trace((float64) "5e-324", (float64) "1.7976931348623157e+308", (float64) "1e999", (float64) "NaN");
    trace(json.asFloat(json.parse("6.02e23")));
    try { trace((float32) "1,5"); } catch (TypeError e) {trace(e.message);}
    return 0;
}
`},
		{"argument formatting preserves embedded NUL and integer limits", `protected int main() {
    trace();
    int64 min = -9223372036854775808;
    int64 max = 9223372036854775807;
    trace("x\0y", min, true, false, max);
    trace((string) min, (string) max);
    try { trace((float64) "a\0b"); } catch (TypeError e) {trace(e.message);}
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
			if code := cli([]string{"build", "--target", "native", "--arch", arch, "-o", out, src}, io.Discard, &buildErr); code != 0 {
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

func TestAssemblyArchitecture(t *testing.T) {
	src := write(t, "package p; protected int main() { return 0; }")
	for _, arch := range []string{"x86", "x86-64", "x86-64-v2", "x86-64-v3", "x86-64-v4", "native"} {
		t.Run(arch, func(t *testing.T) {
			out := filepath.Join(t.TempDir(), "out.asm")
			var stderr strings.Builder
			if code := cli([]string{"build", "--target", "asm", "--arch", arch, "-o", out, src}, io.Discard, &stderr); code != 0 {
				t.Fatalf("%d: %s", code, &stderr)
			}
			data, err := os.ReadFile(out)
			if err != nil {
				t.Fatal(err)
			}
			bits := "bits 64"
			if arch == "x86" || (arch == "native" && runtime.GOARCH == "386") {
				bits = "bits 32"
			}
			if !strings.Contains(string(data), bits+"\n") {
				t.Fatalf("missing %q", bits)
			}
		})
	}
	for _, args := range [][]string{{"--target", "asm", "--arch", "x86-64-v5"}, {"--target", "js", "--arch", "x86"}, {"--target", "js", "--simd"}} {
		if code := cli(append(append([]string{"build"}, args...), src), io.Discard, io.Discard); code != exitUsage {
			t.Fatalf("%v returned %d", args, code)
		}
	}
}

func TestNativeX86SIMD(t *testing.T) {
	src := write(t, `package p;
use "std:math";
protected int main() {
    float64 one = 1.0;
    float64 near = 2.2204460492503136e-16;
    float64 tiny = (float64) "5e-324";
    float64 nan = (float64) "NaN";
    float64 negative = -0.0;
    trace(one + near, one - near, tiny * 0.5, tiny * 1.5, tiny / 2.0);
    trace(math.sqrt(2.0), (float32) math.sqrt(2.0), math.signbit(negative), math.signbit(nan));
    trace(one < near, one > near, one == one, tiny <= tiny, nan == nan, nan != nan, isNaN(nan));
    return 0;
}`)
	var want, stderr strings.Builder
	if code := cli([]string{"run", src}, &want, &stderr); code != 0 {
		t.Fatalf("VM exit %d: %s", code, &stderr)
	}
	for _, mode := range []struct {
		name string
		args []string
	}{
		{"scalar", nil},
		{"simd", []string{"--simd"}},
	} {
		t.Run(mode.name, func(t *testing.T) {
			build := func(target, output string) {
				t.Helper()
				args := []string{"build", "--target", target, "--arch", "x86", "-o", output}
				args = append(args, mode.args...)
				var stderr strings.Builder
				if code := cli(append(args, src), io.Discard, &stderr); code != 0 {
					t.Fatalf("build exit %d: %s", code, &stderr)
				}
			}
			dir := t.TempDir()
			assembly := filepath.Join(dir, "out.asm")
			build("asm", assembly)
			data, err := os.ReadFile(assembly)
			if err != nil {
				t.Fatal(err)
			}
			simd := mode.name == "simd"
			if strings.Contains(string(data), "xmm") != simd ||
				strings.Contains(string(data), "; RuneScript SIMD\n") != simd ||
				strings.Contains(string(data), "cpu 386\n") == simd {
				t.Fatalf("assembly feature selection did not match %s", mode.name)
			}
			t.Run("execution", func(t *testing.T) {
				requireNativeExecution(t, "x86")
				binary := filepath.Join(dir, "native")
				build("native", binary)
				image, err := elf.Open(binary)
				if err != nil {
					t.Fatal(err)
				}
				defer image.Close()
				if image.Class != elf.ELFCLASS32 || image.Machine != elf.EM_386 {
					t.Fatalf("got %s %s, want i386 ELF32", image.Class, image.Machine)
				}
				got, err := exec.Command(binary).CombinedOutput()
				if err != nil || string(got) != want.String() {
					t.Fatalf("native: %q (%v)\nVM: %q", got, err, want.String())
				}
			})
		})
	}
}

func TestNativeX86CABI(t *testing.T) {
	requireNativeExecution(t, "x86")
	src := write(t, `package p;
protected int main() {
    int64 left = 4294967296;
    int64 right = 3;
    trace(left + right);
    return 0;
}`)
	dir := t.TempDir()
	asm, obj, exe := filepath.Join(dir, "out.asm"), filepath.Join(dir, "out.o"), filepath.Join(dir, "out")
	var stderr strings.Builder
	if code := cli([]string{"build", "--target", "asm", "--arch", "x86", "-o", asm, src}, io.Discard, &stderr); code != 0 {
		t.Fatalf("emit exit %d: %s", code, &stderr)
	}
	c := filepath.Join(dir, "probe.c")
	if err := os.WriteFile(c, []byte(`#include <stdint.h>
#include <stdlib.h>
uint64_t __wrap_rs_integer(const uint64_t *stack, int op, int width, const void *site) {
    // The saved frame pointer and return address precede the aligned arguments.
    if (((uintptr_t)__builtin_frame_address(0) + 8) % 16 != 0 ||
        stack[0] != 3 || stack[1] != UINT64_C(4294967296) ||
        op != '+' || width != 64 || !site)
        abort();
    return UINT64_C(4294967301);
}
`), 0600); err != nil {
		t.Fatal(err)
	}
	if got, err := exec.Command("nasm", "-f", "elf32", "-o", obj, asm).CombinedOutput(); err != nil {
		t.Fatalf("assemble: %s (%v)", got, err)
	}
	root := filepath.Join("..", "..")
	flags := []string{"-m32", "-march=i386", "-O2", "-fno-omit-frame-pointer", "-ffp-contract=off",
		"-fno-strict-aliasing", "-Wl,--wrap=rs_integer", "-I", root, "-o", exe, obj, c,
		filepath.Join(root, "internal", "asmgen", "target", "native_runtime.c")}
	if got, err := exec.Command("cc", flags...).CombinedOutput(); err != nil {
		t.Fatalf("link: %s (%v)", got, err)
	}
	if got, err := exec.Command(exe).CombinedOutput(); err != nil || string(got) != "4294967301\n" {
		t.Fatalf("C ABI probe: %q (%v)", got, err)
	}
}
