Run `go test ./libc` for host checks. The matrix test also accepts
`RUNE_MINGW_ROOT` pointing to a directory containing `i686-w64-mingw32`
and `x86_64-w64-mingw32` sysroots, and `RUNE_NETBSD_ROOT` pointing to
a directory containing NetBSD `i386` and `amd64` sysroots. Each NetBSD
sysroot needs its target's `usr/include/machine` link. Cross checks use
Clang to produce objects. Run the resulting test on a matching platform
with the path to a three-byte file containing `abc`. Success prints `abc`
with no newline and returns 0.
