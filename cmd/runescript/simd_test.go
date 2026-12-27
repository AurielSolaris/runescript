package main

import (
	"bytes"
	"io"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestSIMDPortable(t *testing.T) {
	src := write(t, `package p;
use "std:simd";
protected int main() {
    Array<float32> a = [16777216.0, 1.0, -16777216.0, 0.0];
    trace(simd.sum32(a), simd.dot32(a, [1.0, 1.0, 1.0, 1.0]));
    Array<float32> b = simd.shuffle32(a, [1, 2, 3, 0]);
    trace(b[0], b[3], simd.eq32(a, a), simd.lt32(b, a));
    float64 nan = (float64) "NaN";
    float64 inf = (float64) "Infinity";
    trace(isNaN(simd.min64([inf, nan])), isNaN(simd.max64([inf, nan])), simd.eq64([nan, 0.0], [nan, -0.0]));
    Array<float64> exp = simd.exp64([0.0, -inf]);
    Array<float64> approx = simd.expApprox64([1.0, nan]);
    trace(exp[0], exp[1], approx[0] > 2.71828179 && approx[0] < 2.71828187, isNaN(approx[1]));
    try { simd.add32(a, [1.0, 2.0]); }
    catch (ArgumentError e) { trace("width"); }
    try { simd.dot64([1.0, 2.0], [1.0, 2.0, 3.0, 4.0]); }
    catch (ArgumentError e) { trace("size"); }
    try { simd.shuffle32(a, [0, 4, 2, 3]); }
    catch (RangeError e) { trace("shuffle"); }
    uint8 missing;
    try { simd.shuffle32(a, [0, missing, 2, 3]); }
    catch (TypeError e) { trace("shuffle null"); }
    return 0;
}`)
	want := "0 0\n1 16777216 15 3\ntrue true 2\n1 0 true true\nwidth\nsize\nshuffle\nshuffle null\n"
	for _, flags := range [][]string{{}, {"--register-vm"}} {
		var out, stderr bytes.Buffer
		args := append([]string{"run"}, flags...)
		if code := cli(append(args, src), &out, &stderr); code != 0 || out.String() != want {
			t.Fatalf("run %v, exit %d: %s\ngot %q, want %q", flags, code, &stderr, &out, want)
		}
	}
	t.Run("JavaScript", func(t *testing.T) {
		node, err := exec.LookPath("node")
		if err != nil {
			t.Skip("node unavailable")
		}
		out := filepath.Join(t.TempDir(), "simd.mjs")
		var stderr bytes.Buffer
		if code := cli([]string{"build", "--target", "js", "-o", out, src}, io.Discard, &stderr); code != 0 {
			t.Fatalf("build exit %d: %s", code, &stderr)
		}
		if got, err := exec.Command(node, out).CombinedOutput(); err != nil || string(got) != want {
			t.Fatalf("run: %v\ngot %q, want %q", err, got, want)
		}
	})
	t.Run("native", func(t *testing.T) {
		requireNativeExecution(t, "x86-64")
		out := filepath.Join(t.TempDir(), "simd")
		var stderr bytes.Buffer
		if code := cli([]string{"build", "--target", "native", "--simd", "-o", out, src}, io.Discard, &stderr); code != 0 {
			t.Fatalf("build exit %d: %s", code, &stderr)
		}
		if got, err := exec.Command(out).CombinedOutput(); err != nil || string(got) != want {
			t.Fatalf("run: %v\ngot %q, want %q", err, got, want)
		}
	})
}

func TestSIMDNativeArithmetic(t *testing.T) {
	src := write(t, `package p;
use "std:simd";
protected int main() {
    Array<float32> a = simd.add32([16777216.0, 1.0, 2.0, 3.0, 4.0, 5.0, 6.0, 7.0], [1.0, 1.0, 1.0, 1.0, 2.0, 2.0, 2.0, 2.0]);
    Array<float32> b = simd.mul32(a, a);
    Array<float32> c = simd.sub32(b, a);
    Array<float32> d = simd.div32(c, a);
    trace(a[0], a[3], a[4], a[7], d[3], d[7]);
    Array<float64> x = simd.add64([1.0, 2.0, 3.0, 4.0], [1.0, 2.0, 3.0, 4.0]);
    Array<float64> y = simd.div64(simd.sub64(simd.mul64(x, x), x), x);
    trace(y[0], y[3]);
    try { simd.add64([1.0, 2.0], [1.0]); }
    catch (ArgumentError e) { trace("width"); }
    float32 missing;
    try { simd.add32([missing, 2.0, 3.0, 4.0], [1.0, 2.0, 3.0, 4.0]); }
    catch (TypeError e) { trace("null"); }
    return 0;
}`)
	want := "16777216 4 6 9 3 8\n1 7\nwidth\nnull\n"
	for _, arch := range []string{"x86", "x86-64"} {
		t.Run(arch, func(t *testing.T) {
			requireNativeExecution(t, arch)
			for _, mode := range []string{"scalar", "simd"} {
				t.Run(mode, func(t *testing.T) {
					out := filepath.Join(t.TempDir(), "simd")
					args := []string{"build", "--target", "native", "--arch", arch, "-o", out}
					if mode == "simd" {
						args = append(args, "--simd")
					}
					var stderr bytes.Buffer
					if code := cli(append(args, src), io.Discard, &stderr); code != 0 {
						t.Fatalf("build exit %d: %s", code, &stderr)
					}
					if got, err := exec.Command(out).CombinedOutput(); err != nil || string(got) != want {
						t.Fatalf("run: %v\ngot %q, want %q", err, got, want)
					}
				})
			}
		})
	}
}
