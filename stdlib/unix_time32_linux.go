//go:build 386 || arm || mips || mipsle

package stdlib

import "golang.org/x/sys/unix"

const unixUtimensat = unix.SYS_UTIMENSAT_TIME64
