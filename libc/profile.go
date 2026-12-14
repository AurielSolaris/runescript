package libc

import "fmt"

// Flags selects a target ABI and a minimum ISA for the C compiler.
// The compiler's target triple independently selects the OS in rune.h.
func Flags(profile string) ([]string, error) {
	switch profile {
	case "x86":
		return []string{"-m32", "-march=i686", "-msse2", "-mfpmath=sse"}, nil
	case "x86-64", "x86-64-v2", "x86-64-v3", "x86-64-v4":
		return []string{"-m64", "-march=" + profile}, nil
	case "native":
		return []string{"-march=native"}, nil
	default:
		return nil, fmt.Errorf("unknown architecture %q (expected x86, x86-64, x86-64-v2, x86-64-v3, x86-64-v4 or native)", profile)
	}
}
