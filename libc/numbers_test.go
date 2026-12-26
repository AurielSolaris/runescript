package libc

import (
	"bytes"
	"fmt"
	"math"
	"math/rand/v2"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"

	"github.com/AurielSolaris/runescript/internal/conv"
)

func TestNumbers(t *testing.T) {
	if runtime.GOOS != "linux" || (runtime.GOARCH != "amd64" && runtime.GOARCH != "386") {
		t.Skip("requires Linux x86")
	}
	if _, err := exec.LookPath("cc"); err != nil {
		t.Skip(err)
	}
	t.Run("host", func(t *testing.T) { checkNumbers(t, []string{"-msse2", "-mfpmath=sse"}) })
	if runtime.GOARCH == "amd64" {
		t.Run("x86", func(t *testing.T) {
			probe := filepath.Join(t.TempDir(), "probe")
			c := exec.Command("cc", "-m32", "-x", "c", "-", "-o", probe)
			c.Stdin = strings.NewReader("int main(void){return 0;}")
			if c.Run() != nil || exec.Command(probe).Run() != nil {
				t.Skip("ELF32 toolchain or execution unavailable")
			}
			for _, simd := range []bool{false, true} {
				t.Run(fmt.Sprintf("simd=%t", simd), func(t *testing.T) {
					flags, err := FlagsWithSIMD("x86", simd)
					if err != nil {
						t.Fatal(err)
					}
					checkNumbers(t, flags)
				})
			}
		})
	}
}

func checkNumbers(t *testing.T, flags []string) {
	prog := filepath.Join(t.TempDir(), "numbers")
	flags = append(flags, "-O2", "-Wall", "-Werror", "-I.", "testdata/numbers.c", "-o", prog)
	if out, err := exec.Command("cc", flags...).CombinedOutput(); err != nil {
		t.Fatalf("%s: %v", out, err)
	}
	var input bytes.Buffer
	var want []string
	add := func(in, out string) { fmt.Fprintln(&input, in); want = append(want, out) }
	parse := func(s string) {
		v, ok := conv.ParseFloat(s)
		if !ok {
			add("p"+s, "invalid")
			return
		}
		add("p"+s, fmt.Sprintf("%016x", math.Float64bits(v)))
	}
	format := func(x float64, bits int) {
		prefix := "d"
		if bits == 32 {
			prefix = "s"
		}
		out := conv.FormatFloat(x, bits)
		add(prefix+strconv.FormatUint(math.Float64bits(x), 16), out)
		parse(out)
	}
	const half = "1.00000000000000011102230246251565404236316680908203125"
	for _, s := range []string{
		"", "-", "1.", ".1", "1e", "1.e0", "+1.2e-03", "-0", "-0.0", "1,5", " 1", "1 ",
		"0x1p0", "NaN", "-NaN", "Infinity", "-Infinity", "+Infinity", "1e999999999999999999999",
		"-9e-99999999999999999999", "1.7976931348623157e308", "1.7976931348623159e308",
		"2.4703282292062327e-324", "2.4703282292062328e-324", half,
		half + strings.Repeat("0", 900) + "1", strings.Repeat("9", 1200) + "e-1200",
	} {
		parse(s)
	}
	for _, x := range []float64{0, math.Copysign(0, -1), math.NaN(), math.Inf(1), math.Inf(-1), 1e-6, 1e-7, 1e20, 1e21, math.MaxFloat64, math.SmallestNonzeroFloat64, math.MaxFloat32, math.SmallestNonzeroFloat32} {
		format(x, 64)
		format(float64(float32(x)), 32)
	}
	for exp := -342; exp <= 308; exp++ {
		for _, m := range []string{"1", "9007199254740993", "9999999999999999999"} {
			parse(m + "e" + strconv.Itoa(exp))
		}
	}
	for exp := 0; exp < 2047; exp++ {
		v := uint64(exp) << 52
		for _, raw := range []uint64{v, v - 1, v + 1} {
			format(math.Float64frombits(raw), 64)
		}
	}
	for exp := 0; exp < 255; exp++ {
		v := uint32(exp) << 23
		for _, raw := range []uint32{v, v - 1, v + 1} {
			format(float64(math.Float32frombits(raw)), 32)
		}
	}
	rng := rand.New(rand.NewPCG(42, 7))
	for i := 0; i < 20000; i++ {
		exponent := uint64(rng.IntN(62) + 1013)
		raw := exponent<<52 | rng.Uint64()&((1<<52)-1)
		format(math.Float64frombits(raw), 64)
		parse(fmt.Sprintf("%de%d", rng.Uint64()%10000000000000000000, rng.IntN(55)-27))
		parse(fmt.Sprintf("%d.%03d", rng.IntN(2000000)-1000000, rng.IntN(1000)))
	}
	for i := 0; i < 5000; i++ {
		raw := rng.Uint64()
		add("i"+strconv.FormatUint(raw, 16), strconv.FormatInt(int64(raw), 10))
		format(math.Float64frombits(raw), 64)
		if i < 500 {
			format(float64(math.Float32frombits(uint32(raw))), 32)
		}
		parse(fmt.Sprintf("%d.%018de%d", raw, rng.Uint64(), rng.IntN(700)-370))
	}
	cmd := exec.Command(prog)
	cmd.Stdin = &input
	lines := strings.Split(input.String(), "\n")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("%v after %d cases", err, bytes.Count(out, []byte("\n")))
	}
	got := strings.Split(strings.TrimSuffix(string(out), "\n"), "\n")
	if len(got) != len(want) {
		t.Fatalf("%d results, want %d", len(got), len(want))
	}
	for i, w := range want {
		if got[i] != w {
			t.Fatalf("%q: got %q, want %q", lines[i], got[i], w)
		}
	}
	t.Logf("verified %d conversions", len(want))
}
