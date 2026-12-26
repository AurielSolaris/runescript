package libc

import "fmt"

// Flags selects the scalar C compiler configuration for a CPU profile.
func Flags(profile string) ([]string, error) {
	return FlagsWithSIMD(profile, false)
}

// FlagsWithSIMD selects the runtime ABI, minimum ISA, and byte kernels.
// The compiler's target triple independently selects the OS in rune.h.
func FlagsWithSIMD(profile string, simd bool) ([]string, error) {
	var flags []string
	switch profile {
	case "x86":
		if simd {
			return []string{"-m32", "-march=i686", "-msse2", "-mfpmath=sse"}, nil
		}
		flags = []string{"-m32", "-march=i386", "-mno-mmx", "-mno-sse", "-mfpmath=387"}
	case "x86-64", "x86-64-v2", "x86-64-v3", "x86-64-v4":
		flags = []string{"-m64", "-march=" + profile}
	case "native":
		flags = []string{"-march=native"}
	default:
		return nil, fmt.Errorf("unknown architecture %q (expected x86, x86-64, x86-64-v2, x86-64-v3, x86-64-v4 or native)", profile)
	}
	if !simd {
		flags = append(flags, "-DRUNE_SCALAR_BYTE_KERNELS", "-fno-tree-vectorize")
	}
	return flags, nil
}
