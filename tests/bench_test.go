package tests

import (
	"bytes"
	"encoding/json"
	"io"
	"os/exec"
	"path/filepath"
	goruntime "runtime"
	"strings"
	"testing"

	"github.com/AurielSolaris/runescript/internal/asmgen"
	"github.com/AurielSolaris/runescript/internal/driver"
	"github.com/AurielSolaris/runescript/internal/ir"
	"github.com/AurielSolaris/runescript/internal/runtime"
	"github.com/AurielSolaris/runescript/stdlib"
)

// The benchmark suite (bench/, run with `go run ./bench/rsbench`) compares
// RuneScript with TypeScript 1.0. These tests keep its RuneScript programs
// honest under plain `go test`: every benchmark is well formed, and at its
// "test" size prints expected/test.out on the interpreter and on the
// JavaScript target. The TypeScript side is checked by `rsbench verify`,
// which needs the pinned compiler from `npm install` in bench/.

type benchManifest struct {
	ID         string            `json:"id"`
	Name       string            `json:"name"`
	Categories []string          `json:"categories"`
	Sizes      map[string]string `json:"sizes"`
	Notes      string            `json:"notes"`
}

func benchDirs(t testing.TB) []string {
	t.Helper()
	dirs, _ := filepath.Glob("../bench/suite/*")
	if len(dirs) == 0 {
		t.Fatal("no benchmarks found in bench/suite")
	}
	return dirs
}

func readManifest(t testing.TB, dir string) benchManifest {
	t.Helper()
	var m benchManifest
	if err := json.Unmarshal(read(t, filepath.Join(dir, "bench.json")), &m); err != nil {
		t.Fatalf("bench.json: %v", err)
	}
	return m
}

// BenchmarkInterpreterSuite lets pprof sample execution separately from
// parsing, lowering, JavaScript generation, and process startup.
func BenchmarkInterpreterSuite(b *testing.B) {
	benchmarkExecution(b, runtime.RunEnv)
}

func BenchmarkCompiledSuite(b *testing.B) {
	benchmarkExecution(b, runtime.RunCompiledEnv)
}

func BenchmarkRegisterSuite(b *testing.B) {
	benchmarkExecution(b, runtime.RunRegisterEnv)
}

func BenchmarkCompiledWarmSuite(b *testing.B) {
	benchmarkWarmExecution(b, false)
}

func BenchmarkRegisterWarmSuite(b *testing.B) {
	benchmarkWarmExecution(b, true)
}

func benchmarkExecution(b *testing.B, run func(*ir.Program, *stdlib.Env) (int, error)) {
	benchmarkRuns(b, func(_ *testing.B, p *ir.Program, env *stdlib.Env) func() (int, error) {
		return func() (int, error) { return run(p, env) }
	})
}

func benchmarkWarmExecution(b *testing.B, useRegisters bool) {
	benchmarkRuns(b, func(b *testing.B, p *ir.Program, env *stdlib.Env) func() (int, error) {
		run := runtime.CachedRunner(p, useRegisters)
		if code, err := run(env); code != 0 || err != nil {
			b.Fatalf("warmup: exit %d: %v", code, err)
		}
		return func() (int, error) { return run(env) }
	})
}

func benchmarkRuns(b *testing.B, prepare func(*testing.B, *ir.Program, *stdlib.Env) func() (int, error)) {
	for _, dir := range benchDirs(b) {
		m := readManifest(b, dir)
		if m.Sizes["small"] == "" {
			continue
		}
		b.Run(filepath.Base(dir), func(b *testing.B) {
			p := benchProgram(b, dir)
			env := stdlib.NewEnv(io.Discard, io.Discard, nil, []string{m.Sizes["small"]})
			run := prepare(b, p, env)
			b.ReportAllocs()
			for b.Loop() {
				if code, err := run(); code != 0 || err != nil {
					b.Fatalf("run: exit %d: %v", code, err)
				}
			}
		})
	}
}

func benchProgram(t testing.TB, dir string) *ir.Program {
	t.Helper()
	info, ds, err := driver.CheckInput(driver.Input{Path: filepath.Join(dir, "main.rsc"), Dir: dir})
	if err != nil || len(ds) != 0 {
		t.Fatalf("check: %v %v", ds, err)
	}
	p := ir.Lower(info)
	if err := ir.Verify(p); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestBenchExecutionEnginesAgree(t *testing.T) {
	for _, dir := range benchDirs(t) {
		t.Run(filepath.Base(dir), func(t *testing.T) {
			p := benchProgram(t, dir)
			args := []string{readManifest(t, dir).Sizes["test"]}
			var tree, compiled, registers bytes.Buffer
			code, err := runtime.RunEnv(p, stdlib.NewEnv(&tree, io.Discard, nil, args))
			if code != 0 || err != nil {
				t.Fatalf("reference: exit %d: %v", code, err)
			}
			code, err = runtime.RunCompiledEnv(p, stdlib.NewEnv(&compiled, io.Discard, nil, args))
			if code != 0 || err != nil {
				t.Fatalf("compiled: exit %d: %v", code, err)
			}
			if tree.String() != compiled.String() {
				t.Fatalf("compiled output %q, reference %q", compiled.String(), tree.String())
			}
			code, err = runtime.RunRegisterEnv(p, stdlib.NewEnv(&registers, io.Discard, nil, args))
			if code != 0 || err != nil {
				t.Fatalf("register VM: exit %d: %v", code, err)
			}
			if tree.String() != registers.String() {
				t.Fatalf("register VM output %q, reference %q", registers.String(), tree.String())
			}
		})
	}
}

func TestBenchSuiteWellFormed(t *testing.T) {
	ids := map[string]string{}
	for _, dir := range benchDirs(t) {
		t.Run(filepath.Base(dir), func(t *testing.T) {
			m := readManifest(t, dir)
			if m.ID == "" || m.Name == "" || len(m.Categories) == 0 {
				t.Fatal("bench.json needs id, name, and categories")
			}
			if other, dup := ids[m.ID]; dup {
				t.Errorf("id %s is also used by %s", m.ID, other)
			}
			ids[m.ID] = dir
			if m.Sizes["test"] == "" {
				t.Error(`bench.json needs a "test" size`)
			}
			for _, c := range m.Categories {
				switch c {
				case "runtime", "size", "conformance":
				default:
					t.Errorf("unknown category %q", c)
				}
				if c == "runtime" && m.Sizes["small"] == "" {
					t.Error(`a runtime benchmark needs a "small" size`)
				}
			}
			for _, f := range []string{"main.rsc", "main.ts", "expected/test.out"} {
				if !fileExists(filepath.Join(dir, f)) {
					t.Errorf("missing %s", f)
				}
			}
			// A TypeScript-specific expected output records an intended
			// divergence, which the notes must explain.
			if fileExists(filepath.Join(dir, "expected", "test.ts.out")) && m.Notes == "" {
				t.Error("expected/test.ts.out needs notes in bench.json explaining the divergence")
			}
			// TypeScript 1.0 sources: no ES2015 syntax the baseline compiler rejects.
			ts, _ := filepath.Glob(filepath.Join(dir, "*.ts"))
			for _, f := range ts {
				src := string(read(t, f))
				for _, bad := range []string{"let ", "const ", "`"} {
					if strings.Contains(src, bad) {
						t.Errorf("%s uses %q, which TypeScript 1.0 does not support", filepath.Base(f), bad)
					}
				}
			}
		})
	}
}

func TestBenchProgramsNASM(t *testing.T) {
	t.Run("x86-64", func(t *testing.T) { testBenchProgramsNASM(t, asmgen.X86_64) })
	t.Run("x86", func(t *testing.T) { testBenchProgramsNASM(t, asmgen.X86) })
}

func testBenchProgramsNASM(t *testing.T, arch string) {
	if goruntime.GOOS != "linux" || goruntime.GOARCH != "amd64" {
		t.Skip("native linking requires Linux amd64")
	}
	for _, tool := range []string{"nasm", "cc"} {
		if _, err := exec.LookPath(tool); err != nil {
			t.Skipf("%s is unavailable", tool)
		}
	}
	if arch == asmgen.X86 {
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
	for _, dir := range benchDirs(t) {
		t.Run(filepath.Base(dir), func(t *testing.T) {
			t.Parallel()
			asm, err := asmgen.EmitFor(benchProgram(t, dir), arch)
			if err != nil {
				t.Fatal(err)
			}
			executable := filepath.Join(t.TempDir(), "benchmark")
			if err := asmgen.Link(asm, executable); err != nil {
				t.Fatal(err)
			}
			cmd := exec.Command(executable, readManifest(t, dir).Sizes["test"])
			cmd.Dir = dir
			var stderr bytes.Buffer
			cmd.Stderr = &stderr
			got, err := cmd.Output()
			want := normalize(string(read(t, filepath.Join(dir, "expected", "test.out"))))
			if err != nil || stderr.Len() > 0 || normalize(string(got)) != want {
				t.Fatalf("native: %v, stderr %q, stdout %q, want %q", err, &stderr, got, want)
			}
		})
	}
	t.Run("struct_references_across_collection", func(t *testing.T) {
		t.Parallel()
		const src = `package p;
public struct Entry { string label; int count; }
public struct Record { Entry entry; }
public struct Wide {
    int a; int b; int c; int d; int e; int f; int g; int h; int i;
}

public Record makeRecord(int n) {
    return Record{entry: Entry{count: n, label: $"value {n}"}};
}

public int record(int n) { trace(n); return n; }

public string deadUpdate(Entry value) {
    Entry copy = value;
    copy.count = record(99);
    return copy.label;
}

public Entry consecutiveUpdates(Entry value) {
    Entry copy = value;
    copy.label = "updated";
    copy.count = copy.count + 1;
    return copy;
}

protected int main() {
    Record original = makeRecord(7);
    Record changed = original;
    // Each update constructs two structs. This exceeds the first GC threshold.
    for (int i = 0; i < 100000; i++) {
        changed.entry.count += 1;
    }
    trace(original.entry.label, original.entry.count);
    trace(changed.entry.label, changed.entry.count);
    Wide wide = Wide{i: record(9), h: 8, g: 7, f: 6, e: 5, d: 4, c: 3, b: 2, a: record(1)};
    Wide copy = wide;
    copy.e = 50;
    trace(wide.a, wide.e, wide.i, copy.a, copy.b, copy.c, copy.d, copy.e, copy.f, copy.g, copy.h, copy.i);
    trace(deadUpdate(original.entry));
    try { trace(deadUpdate(Entry.null)); }
    catch (TypeError e) { trace(e.message); }
    Entry updated = consecutiveUpdates(original.entry);
    trace(original.entry.label, original.entry.count, updated.label, updated.count);
    Entry snapshot = updated;
    int zero = 0;
    try {
        updated.label = "before fault";
        updated.count = 1 / zero;
    } catch (RangeError e) {
        trace(snapshot.label, updated.label, updated.count);
    }
    return 0;
}
`
		info, diags := driver.Check([]byte(src))
		if len(diags) != 0 {
			t.Fatalf("check: %v", diags)
		}
		p := ir.Lower(info)
		if err := ir.Verify(p); err != nil {
			t.Fatal(err)
		}
		asm, err := asmgen.EmitFor(p, arch)
		if err != nil {
			t.Fatal(err)
		}
		executable := filepath.Join(t.TempDir(), "structs")
		if err := asmgen.Link(asm, executable); err != nil {
			t.Fatal(err)
		}
		got, err := exec.Command(executable).CombinedOutput()
		const want = `value 7 7
value 7 100007
9
1
1 5 9 1 2 3 4 50 6 7 8 9
99
value 7
operation requires a non-null value
value 7 7 updated 8
updated before fault 8
`
		if err != nil || string(got) != want {
			t.Fatalf("native: %v, output %q", err, got)
		}
	})
}

func TestBenchProgramsInterpreter(t *testing.T) {
	for _, dir := range benchDirs(t) {
		t.Run(filepath.Base(dir), func(t *testing.T) {
			m := readManifest(t, dir)
			want := normalize(string(read(t, filepath.Join(dir, "expected", "test.out"))))
			got := runInterpreterIn(t, read(t, filepath.Join(dir, "main.rsc")), []string{m.Sizes["test"]}, "")
			if got.code != 0 || got.stdout != want {
				t.Errorf("exit %d, stderr %q\ngot:\n%s\nwant:\n%s", got.code, got.stderr, got.stdout, want)
			}
		})
	}
}

func TestBenchProgramsJS(t *testing.T) {
	nodePath := node(t)
	for _, dir := range benchDirs(t) {
		t.Run(filepath.Base(dir), func(t *testing.T) {
			t.Parallel()
			m := readManifest(t, dir)
			want := normalize(string(read(t, filepath.Join(dir, "expected", "test.out"))))
			got := runModuleIn(t, nodePath, read(t, filepath.Join(dir, "main.rsc")), []string{m.Sizes["test"]}, "")
			if got.code != 0 || got.stdout != want {
				t.Errorf("exit %d, stderr %q\ngot:\n%s\nwant:\n%s", got.code, got.stderr, got.stdout, want)
			}
		})
	}
}

// TestBenchDiagnostics checks that each invalid program in
// bench/diagnostics is rejected, with its first error on rs_line.
func TestBenchDiagnostics(t *testing.T) {
	dirs, _ := filepath.Glob("../bench/diagnostics/*")
	if len(dirs) == 0 {
		t.Fatal("no cases found in bench/diagnostics")
	}
	for _, dir := range dirs {
		t.Run(filepath.Base(dir), func(t *testing.T) {
			var c struct {
				RSLine int `json:"rs_line"`
			}
			if err := json.Unmarshal(read(t, filepath.Join(dir, "bench.json")), &c); err != nil {
				t.Fatal(err)
			}
			abs, err := filepath.Abs(dir)
			if err != nil {
				t.Fatal(err)
			}
			_, diags, err := driver.CheckInput(driver.Input{Path: filepath.Join(abs, "bad.rsc"), Dir: abs})
			if err != nil {
				t.Fatal(err)
			}
			if len(diags) == 0 {
				t.Fatal("bad.rsc was accepted")
			}
			if line := diags[0].Span.Start.Line; line != c.RSLine {
				t.Errorf("first error on line %d, want %d: %s", line, c.RSLine, diags[0].Error())
			}
		})
	}
}
