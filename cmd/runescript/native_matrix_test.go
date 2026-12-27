package main

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestMatrixTargets(t *testing.T) {
	source := write(t, `package test;
use "std:matrix";

protected int main() {
    Array<Array<float64>> a = [[0.0, 2.0], [1.0, 3.0]];
    Array<Array<float64>> b = matrix.identity(2);
    trace(matrix.rows(a), matrix.cols(a));
    trace(matrix.format(matrix.add(a, b)));
    trace(matrix.format(matrix.sub(a, b)));
    trace(matrix.format(matrix.scale(a, 0.5)));
    trace(matrix.format(matrix.transpose(a)));
    trace(matrix.format(matrix.mul(a, [[1.0, 2.0, 3.0], [4.0, 5.0, 6.0]])));
    Array<float64> v = matrix.mulVec(a, [2.0, 1.0]);
    trace(v[0], v[1]);
    trace(matrix.det(a), matrix.det([]), matrix.det([[1e300, 0.0], [0.0, 1e300]]));
    trace(matrix.det([[1e200, 0.0, 0.0], [0.0, 1e200, 0.0], [0.0, 0.0, 1e-300]]));
    trace(matrix.det([[1e-200, 0.0, 0.0], [0.0, 1e-200, 0.0], [0.0, 0.0, 1e300]]));
    trace(matrix.format(matrix.inverse(a)));
    v = matrix.solve(a, [6.0, 11.0]);
    trace(v[0], v[1], a[0][0]);
    try { matrix.inverse(matrix.zeros(2, 2)); }
    catch (Error e) { trace(e.message); }
    try { matrix.mul([[1.0]], [[1.0], [2.0]]); }
    catch (ArgumentError e) { trace(e.message); }
    try { matrix.rows([[1.0], []]); }
    catch (ArgumentError e) { trace(e.message); }
    try { matrix.zeros(1, -2); }
    catch (ArgumentError e) { trace(e.message); }
    float64 missing;
    try { matrix.mulVec([[1.0]], [missing]); }
    catch (TypeError e) { trace(e.message); }
    Array<Array<float32>> a32 = [[16777216.0, 1.0, -16777216.0]];
    Array<Array<float32>> b32 = [[1.0, 1.0, 1.0, 1.0, 1.0], [1.0, 1.0, 1.0, 1.0, 1.0], [1.0, 1.0, 1.0, 1.0, 1.0]];
    Array<Array<float32>> p32 = matrix.mul32(a32, b32);
    Array<float32> v32 = matrix.mulVec32(a32, [1.0, 1.0, 1.0]);
    trace(matrix.rows32(p32), matrix.cols32(p32), p32[0][0], p32[0][4], v32[0]);
    Array<Array<float32>> id32 = matrix.identity32(2);
    Array<Array<float32>> z32 = matrix.zeros32(2, 2);
    Array<Array<float32>> m32 = matrix.transpose32(matrix.scale32(matrix.sub32(matrix.add32(id32, id32), z32), 0.25));
    trace(m32[0][0], m32[1][1]);
    try { matrix.mul32([[1.0]], [[1.0], [2.0]]); }
    catch (ArgumentError e) { trace("binary32 shape"); }
    float32 missing32;
    try { matrix.mulVec32([[1.0]], [missing32]); }
    catch (TypeError e) { trace("binary32 null"); }
    return 0;
}`)
	var want, stderr bytes.Buffer
	if code := cli([]string{"run", source}, &want, &stderr); code != 0 {
		t.Fatalf("VM exited %d: %s", code, &stderr)
	}
	if !bytes.HasSuffix(want.Bytes(), []byte("1 5 0 0 0\n0.5 0.5\nbinary32 shape\nbinary32 null\n")) {
		t.Fatalf("unexpected binary32 results: %s", &want)
	}
	for _, profile := range []struct {
		name, target, arch string
		simd               bool
	}{
		{name: "javascript", target: "js"},
		{name: "x86", target: "native", arch: "x86"},
		{name: "x86-64", target: "native", arch: "x86-64"},
		{name: "x86-64 SIMD", target: "native", arch: "x86-64", simd: true},
	} {
		t.Run(profile.name, func(t *testing.T) {
			args := []string{"build", "--target", profile.target}
			if profile.simd {
				args = append(args, "--simd")
			}
			out := filepath.Join(t.TempDir(), "matrix")
			var runner string
			if profile.arch != "" {
				requireNativeExecution(t, profile.arch)
				args = append(args, "--arch", profile.arch)
				runner = out
			} else {
				node, err := exec.LookPath("node")
				if err != nil {
					t.Skip("node unavailable")
				}
				runner, out = node, out+".mjs"
			}
			args = append(args, "-o", out, source)
			var stderr bytes.Buffer
			if code := cli(args, &bytes.Buffer{}, &stderr); code != 0 {
				t.Fatalf("build exited %d: %s", code, &stderr)
			}
			cmd := exec.Command(runner)
			if runner != out {
				cmd.Args = append(cmd.Args, out)
			}
			got, err := cmd.CombinedOutput()
			if err != nil || !bytes.Equal(got, want.Bytes()) {
				t.Fatalf("run: %v\ngot:\n%s\nwant:\n%s", err, got, &want)
			}
		})
	}
}

func TestMatrixCUDAFlag(t *testing.T) {
	source := write(t, `package test;
use "std:matrix";

protected int main() {
    Array<Array<float64>> a = matrix.zeros(409, 417);
    Array<Array<float64>> b = matrix.zeros(417, 421);
    a[407][416] = -3.5;
    b[416][419] = 2.0;
    a[0][0] = 1e16;
    a[0][1] = 1.0;
    a[0][2] = -1e16;
    b[0][0] = 1.0;
    b[1][0] = 1.0;
    b[2][0] = 1.0;
    Array<Array<float64>> product = matrix.mul(a, b);
    trace(matrix.rows(product), matrix.cols(product), product[407][419], product[0][0], product[408][420]);
    return 0;
}`)
	for _, flags := range [][]string{{"--target", "js"}, {"--target", "asm"}, {"--target", "native", "--arch", "x86"}} {
		args := append([]string{"build", "--cuda"}, flags...)
		var stderr bytes.Buffer
		if code := cli(append(args, source), &bytes.Buffer{}, &stderr); code != exitUsage ||
			!bytes.Contains(stderr.Bytes(), []byte("--cuda requires --target native on Linux x86-64")) {
			t.Fatalf("%v: exit %d: %s", args, code, &stderr)
		}
	}
	requireNativeExecution(t, "x86-64")
	for _, flags := range [][]string{nil, {"--cuda"}} {
		out := filepath.Join(t.TempDir(), "matrix")
		args := append([]string{"build", "--target", "native", "-o", out}, flags...)
		var stderr bytes.Buffer
		if code := cli(append(args, source), &bytes.Buffer{}, &stderr); code != 0 {
			t.Fatalf("%v: build exited %d: %s", args, code, &stderr)
		}
		contents, err := os.ReadFile(out)
		if err != nil {
			t.Fatal(err)
		}
		if hasDriver := bytes.Contains(contents, []byte("libcuda.so.1")); hasDriver != (len(flags) != 0) {
			t.Fatalf("%v: CUDA loader present = %v", args, hasDriver)
		}
		got, err := exec.Command(out).CombinedOutput()
		if err != nil || string(got) != "409 421 -7 0 0\n" {
			t.Fatalf("%v: run: %v: %q", args, err, got)
		}
	}
}
