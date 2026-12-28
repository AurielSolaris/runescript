package main

import (
	"debug/elf"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestInlineCPrograms(t *testing.T) {
	if runtime.GOOS != "linux" || (runtime.GOARCH != "amd64" && runtime.GOARCH != "386") {
		t.Skip("requires a Linux x86 build host")
	}
	for _, tool := range []string{"nasm", "cc"} {
		if _, err := exec.LookPath(tool); err != nil {
			t.Skip(err)
		}
	}
	for _, arch := range []struct {
		name, bits, width string
		class             elf.Class
	}{
		{"x86-64", "-m64", "64", elf.ELFCLASS64},
		{"x86", "-m32", "32", elf.ELFCLASS32},
	} {
		t.Run(arch.name, func(t *testing.T) {
			probe := filepath.Join(t.TempDir(), "probe")
			cc := exec.Command("cc", arch.bits, "-x", "c", "-", "-o", probe)
			cc.Stdin = strings.NewReader("int main(void) { return 0; }")
			if out, err := cc.CombinedOutput(); err != nil {
				t.Skipf("%s C toolchain unavailable: %v\n%s", arch.name, err, out)
			}
			canExecute := exec.Command(probe).Run() == nil
			for _, program := range []struct{ name, want string }{
				{"integers", "-4294964310\n"},
				{"floating", "1.25 1.75\n"},
				{"platform-libc", "321\n"},
				{"rune-libc", "b}cd\n"},
				{"architecture", arch.width + " 18446744073709551615\n"},
			} {
				t.Run(program.name, func(t *testing.T) {
					source := filepath.Join("..", "..", "examples", "inline-c", program.name+".rsc")
					exe := filepath.Join(t.TempDir(), "program")
					var stderr strings.Builder
					if code := cli([]string{"build", "--target", "native", "--arch", arch.name, "-o", exe, source}, io.Discard, &stderr); code != 0 {
						t.Fatalf("build status %d: %s", code, stderr.String())
					}
					image, err := elf.Open(exe)
					if err != nil {
						t.Fatal(err)
					}
					gotClass := image.Class
					image.Close()
					if gotClass != arch.class {
						t.Fatalf("got %s, want %s", gotClass, arch.class)
					}
					if !canExecute {
						t.Log("ELF linked successfully; this host cannot execute this ABI")
						return
					}
					if out, err := exec.Command(exe).CombinedOutput(); err != nil || string(out) != program.want {
						t.Fatalf("run: %v, got %q, want %q", err, out, program.want)
					}
				})
			}
		})
	}
}

func TestInlineCDiagnostics(t *testing.T) {
	for _, tc := range []struct{ declaration, code string }{
		{"private string f() __C__x86_64 { return 0; };", "ASX-C-002"},
		{"private int f(int sizeof) __C__x86_64 { return 0; };", "ASX-C-002"},
		{"private int f() __C__x86 {} __C__x86 {};", "ASX-C-003"},
		{"private int f() { private int g() __C__x86 { return 0; }; return 0; }", "ASX-C-001"},
		{"private int f() __C__x86 { /* }", "ASX-LEX-009"},
	} {
		t.Run(tc.code+"/"+tc.declaration, func(t *testing.T) {
			source := write(t, "package p;\n"+tc.declaration+"\nprotected int main() { return 0; }")
			var stderr strings.Builder
			if code := cli([]string{"check", source}, io.Discard, &stderr); code == 0 || !strings.Contains(stderr.String(), tc.code) {
				t.Fatalf("status %d: %s", code, stderr.String())
			}
		})
	}
	source := write(t, "package p;\nprivate int f() __C__x86 { return 0; };\nprotected int main() { return 0; }")
	out := filepath.Join(t.TempDir(), "out")
	for _, args := range [][]string{
		{"run", source},
		{"run", "--register-vm", source},
		{"build", "--target", "js", "-o", out, source},
		{"build", "--target", "wasm", "-o", out, source},
		{"build", "--target", "asm", "--arch", "x86", "-o", out, source},
		{"build", "--target", "native", "--arch", "x86-64", "-o", out, source},
	} {
		var stderr strings.Builder
		if code := cli(args, io.Discard, &stderr); code == 0 || !strings.Contains(stderr.String(), "ASX-TARGET-009") {
			t.Fatalf("%v: status %d: %s", args, code, stderr.String())
		}
		if _, err := os.Stat(out); !os.IsNotExist(err) {
			t.Fatalf("%v produced output: %v", args, err)
		}
	}
}

func TestInlineCCompilerDiagnostics(t *testing.T) {
	requireNativeExecution(t, "x86-64")
	source := write(t, `package p;
private int f() __C__x86_64 {
    #include <stdint.h>
    return missing_name;
};
protected int main() { return f(); }`)
	out := filepath.Join(t.TempDir(), "existing")
	if err := os.WriteFile(out, []byte("keep"), 0o644); err != nil {
		t.Fatal(err)
	}
	var stderr strings.Builder
	if code := cli([]string{"build", "--target", "native", "-o", out, source}, io.Discard, &stderr); code == 0 ||
		!strings.Contains(stderr.String(), source+":4:") || !strings.Contains(stderr.String(), "missing_name") {
		t.Fatalf("status %d: %s", code, stderr.String())
	}
	if data, err := os.ReadFile(out); err != nil || string(data) != "keep" {
		t.Fatalf("failed compilation changed output: %q, %v", data, err)
	}
}

func TestInlineCNullArgument(t *testing.T) {
	for _, arch := range []string{"x86-64", "x86"} {
		t.Run(arch, func(t *testing.T) {
			requireNativeExecution(t, arch)
			source := write(t, `package p;
private int f(int n) __C__x86_64 { return 99; } __C__x86 { return 99; };
protected int main() { int n; trace(f(n)); return 0; }`)
			out := filepath.Join(t.TempDir(), "app")
			var stderr strings.Builder
			if code := cli([]string{"build", "--target", "native", "--arch", arch, "-o", out, source}, io.Discard, &stderr); code != 0 {
				t.Fatalf("build status %d: %s", code, stderr.String())
			}
			if data, err := exec.Command(out).CombinedOutput(); err == nil || !strings.Contains(string(data), "ASX-RUN-013") {
				t.Fatalf("expected a null argument error, got %q (%v)", data, err)
			}
		})
	}
}
