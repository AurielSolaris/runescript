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

const asmHelper = `
private int32 swap(int32 input) {
    return asm x86_64(int32) {
        value = {input};
        mov out, value;
        bswap out;
    };
}
`

func TestInlineAsmTargets(t *testing.T) {
	src := write(t, "package p;\n"+asmHelper+"protected int main() { return 0; }")
	if code := cli([]string{"check", src}, io.Discard, io.Discard); code != 0 {
		t.Fatalf("check exited %d", code)
	}
	out := filepath.Join(filepath.Dir(src), "output")
	for _, tc := range []struct {
		name string
		args []string
	}{
		{"vm", []string{"run", src}},
		{"register-vm", []string{"run", "--register-vm", src}},
		{"js", []string{"build", "--target", "js", "-o", out, src}},
		{"wasm", []string{"build", "--target", "wasm", "-o", out, src}},
		{"asm-x86", []string{"build", "--target", "asm", "--arch", "x86", "-o", out, src}},
		{"native-x86", []string{"build", "--target", "native", "--arch", "x86", "-o", out, src}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var stderr strings.Builder
			code := cli(tc.args, io.Discard, &stderr)
			if code != exitCompileError || !strings.Contains(stderr.String(), ":4:16: error ASX-TARGET-006") ||
				!strings.Contains(stderr.String(), "help: use `runescript build --target native --arch x86-64`") {
				t.Fatalf("exit %d: %s", code, &stderr)
			}
			if _, err := os.Stat(out); !errors.Is(err, os.ErrNotExist) {
				t.Fatalf("output exists or lookup failed: %v", err)
			}
		})
	}
}

func TestInlineAsmX86(t *testing.T) {
	src := write(t, `package p;
private uint32 swapped(uint32 input) {
    return asm x86(uint32) { value = {input}; mov out, value; bswap out; };
}
private int32 seen(int32 n) { trace(n); return n; }
private int32 combine(int32 first, int32 second) {
    return asm x86(int32) {
        left = {seen(first)};
        right = {seen(second)};
        mov out, right;
        xor out, left;
    };
}
protected int main() {
    trace(swapped(0x010203ff), combine(2, -1));
    return 0;
}`)
	var stderr strings.Builder
	if code := cli([]string{"build", "--target", "asm", "--arch", "x86-64", src}, io.Discard, &stderr); code != exitCompileError ||
		!strings.Contains(stderr.String(), "inline assembly for x86 is unavailable on x86-64") {
		t.Fatalf("wrong architecture: exit %d: %s", code, &stderr)
	}
	stderr.Reset()
	build := func(target, out string) {
		t.Helper()
		if code := cli([]string{"build", "--target", target, "--arch", "x86", "-o", out, src}, io.Discard, &stderr); code != 0 {
			t.Fatalf("build exit %d: %s", code, &stderr)
		}
	}
	dir := t.TempDir()
	asm := filepath.Join(dir, "out.asm")
	build("asm", asm)
	text, err := os.ReadFile(asm)
	if err != nil || !strings.Contains(string(text), "rol eax, 16") || strings.Contains(string(text), "bswap eax") {
		t.Fatalf("missing i386 byte swap: %v", err)
	}
	t.Run("execution", func(t *testing.T) {
		requireNativeExecution(t, "x86")
		out := filepath.Join(dir, "out")
		build("native", out)
		got, err := exec.Command(out).CombinedOutput()
		if err != nil || string(got) != "2\n-1\n4278387201 -3\n" {
			t.Fatalf("native: %q (%v)", got, err)
		}
	})
}

func TestInlineAsmDiagnostics(t *testing.T) {
	for _, tc := range []struct{ name, source, code string }{
		{"entry", `protected int main() { return asm x86_64(int32) { v = {1}; mov out, v; }; }`, "ASM-001"},
		{"placement", `private int32 f() { int32 v = asm x86_64(int32) { x = {1}; mov out, x; }; return v; }`, "ASM-002"},
		{"arch", `private int32 f() { return asm arm64(int32) { v = {1}; mov out, v; }; }`, "ASM-003"},
		{"opcode", `private int32 f() { return asm x86_64(int32) { v = {1}; push out; }; }`, "ASM-004"},
		{"output", `private int32 f() { return asm x86_64(int32) { v = {1}; bswap out; }; }`, "ASM-005"},
		{"result", `private int f() { return asm x86_64(int32) { v = {1}; mov out, v; }; }`, "ASM-006"},
		{"unsigned-cast", `private uint32 f(int32 n) { return (uint32) asm x86_64(int32) { v = {n}; mov out, v; }; }`, "ASM-006"},
		{"signedness", `private int32 f(uint32 n) { return asm x86_64(int32) { v = {n}; mov out, v; }; }`, "ASM-007"},
		{"nominal-width", `private int32 f(int n) { return asm x86_64(int32) { v = {n}; mov out, v; }; }`, "ASM-007"},
		{"operand", `private int32 f() { return asm x86_64(int32) { v = {1}; mov out, rsp; }; }`, "ASM-008"},
		{"x86 operand", `private int32 f() { return asm x86(int32) { v = {1}; mov out, rsp; }; }`, "ASM-008"},
		{"x86 width", `private int32 f(int64 n) { return asm x86(int32) { v = {n}; mov out, v; }; }`, "ASM-007"},
		{"x86 opcode", `private int32 f() { return asm x86(int32) { v = {1}; mov out, v; movsd out, v; }; }`, "ASM-004"},
		{"unbraced-input", `private int32 f() { return asm x86_64(int32) { v = 1; mov out, v; }; }`, "PARSE-001"},
		{"late-input", `private int32 f() { return asm x86_64(int32) { mov out, v; v = {1}; }; }`, "PARSE-001"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			source := "package p;\n" + tc.source
			if tc.name != "entry" {
				source += "\nprotected int main() { return 0; }"
			}
			src := write(t, source)
			var stderr strings.Builder
			if code := cli([]string{"check", src}, io.Discard, &stderr); code != exitCompileError ||
				!strings.Contains(stderr.String(), "error ASX-"+tc.code) {
				t.Fatalf("exit %d: %s", code, &stderr)
			}
		})
	}
}

func TestInlineAsmNative(t *testing.T) {
	src := write(t, "package p;\n"+asmHelper+`
private int32 arg(int32 value) { if (!value.isNull) { trace(value); } return value; }
private int64 combine(int32 left, int32 right) {
    return (int64) asm x86_64(int32) {
        a = {arg(left)};
        b = {arg(right)};
        mov out, b;
        xor out, a;
        not out;
    };
}
private uint32 unsignedSwap(uint32 input) {
    return asm x86_64(uint32) { v = {input}; mov out, v; bswap out; };
}
private int32 kind(int32 mode) {
    return asm x86_64(int32) {
        bits = {mode};
        mask = {0xF000};
        mov out, bits;
        and out, mask;
    };
}
protected int main() {
    trace(swap(0x01020304), swap(255));
    trace(unsignedSwap(255));
    trace(combine(85, 15));
    trace(kind(0x81FF), kind(0x41ED), kind(0xA1FF));
    try { trace(combine(int32.null, 17)); }
    catch (TypeError e) { trace("null"); }
    return 0;
}
`)
	asm := filepath.Join(filepath.Dir(src), "out.asm")
	var stderr strings.Builder
	if code := cli([]string{"build", "--target", "asm", "-o", asm, src}, io.Discard, &stderr); code != 0 {
		t.Fatalf("assembly exit %d: %s", code, &stderr)
	}
	content, err := os.ReadFile(asm)
	if err != nil || !strings.Contains(string(content), "and eax, 0xf000") || !strings.Contains(string(content), "bswap eax") {
		t.Fatalf("expected folded mask and byte swap: %v", err)
	}
	requireNativeInlineAsm(t)
	binary := buildInlineAsmNative(t, src)
	output, err := exec.Command(binary).CombinedOutput()
	const expected = "67305985 -16777216\n4278190080\n85\n15\n-91\n32768 16384 40960\nnull\n"
	if err != nil || string(output) != expected {
		t.Fatalf("got %q (%v), want %q", output, err, expected)
	}
}

func requireNativeInlineAsm(t *testing.T) {
	t.Helper()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("requires Linux amd64")
	}
	for _, tool := range []string{"nasm", "cc"} {
		if _, err := exec.LookPath(tool); err != nil {
			t.Skip(err)
		}
	}
}

func buildInlineAsmNative(t *testing.T, source string) string {
	t.Helper()
	binary := filepath.Join(t.TempDir(), "native")
	var stderr strings.Builder
	if code := cli([]string{"build", "--target", "native", "-o", binary, source}, io.Discard, &stderr); code != 0 {
		t.Fatalf("native exit %d: %s", code, &stderr)
	}
	return binary
}
