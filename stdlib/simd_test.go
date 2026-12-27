package stdlib

import (
	"math"
	"testing"
)

func TestSIMDExponentialApproximation(t *testing.T) {
	for i := -80000; i <= 80000; i++ {
		x := float64(i) / 1000
		want, got := math.Exp(x), simdExpApprox(x)
		if relative := math.Abs(got/want - 1); relative > 2e-8 {
			t.Fatalf("exp(%g): relative error %g", x, relative)
		}
		x32 := float64(float32(x))
		want, got = math.Exp(x32), float64(float32(simdExpApprox(x32)))
		if relative := math.Abs(got/want - 1); relative > 1e-7 {
			t.Fatalf("exp32(%g): relative error %g", x32, relative)
		}
	}
	if simdExpApprox(math.Inf(-1)) != 0 || !math.IsInf(simdExpApprox(math.Inf(1)), 1) || !math.IsNaN(simdExpApprox(math.NaN())) {
		t.Fatal("exponential special values")
	}
}
