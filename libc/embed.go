// Package libc distributes Rune libc with the compiler.
package libc

import "embed"

//go:embed *.h */*.h
var Sources embed.FS
