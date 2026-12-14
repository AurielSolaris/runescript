# Rune libc

Include `rune.h` to use the compiler's embedded C helpers. The C target
selects one OS adapter at compile time. Each adapter uses the same memory
and checked decimal routines. Rune libc still relies on the system for
allocation, formatted streams, floating-point parsing and other services.

| Target | I/O and sleep | Verification |
|---|---|---|
| Linux | x86-64 `syscall` or i386 `int 0x80`, using the target's syscall numbers | Native execution on Linux |
| Windows | UTF-8 paths converted to UTF-16, [CreateFileW](https://learn.microsoft.com/en-us/windows/win32/api/fileapi/nf-fileapi-createfilew), [ReadFile](https://learn.microsoft.com/en-us/windows/win32/api/fileapi/nf-fileapi-readfile), [WriteFile](https://learn.microsoft.com/en-us/windows/win32/api/fileapi/nf-fileapi-writefile), [CloseHandle](https://learn.microsoft.com/en-us/windows/win32/api/handleapi/nf-handleapi-closehandle) and Sleep | Cross-compiled with MinGW headers |
| BSD | System ABI wrappers for [open](https://man.netbsd.org/open.2), [read](https://man.netbsd.org/read.2), [write](https://man.netbsd.org/write.2), [close](https://man.netbsd.org/close.2) and nanosleep | Cross-compiled with NetBSD 10.2 headers |

The adapters return short I/O counts and preserve errors. Callers retry
interrupted operations where appropriate. The open operation is read-only.
The BSD path also selects on FreeBSD, OpenBSD and DragonFly macros. These
three variants have not been verified. Only Linux has a RuneScript executable
linker and complete native runtime.

## CPU profiles

`profile.go` supplies GCC/Clang options for each OS. `x86` requires i686
and SSE2. `x86-64` and `x86-64-v2` use 16-byte comparisons, `x86-64-v3`
uses 32-byte AVX2 and `x86-64-v4` uses 64-byte AVX-512BW. `native` follows
the build CPU. Choose a compatible profile at build time. There is no runtime
CPU dispatch. No profile enables fast math.

The seven memory and string helpers cover copy, fill, comparison, byte
search, length, character search and set search. Each packed load stays
within the input. Small dynamic copies use up to two overlapping chunks
within each buffer. As with memcpy, source and destination must be disjoint.
Larger dynamic copies and comparisons or searches outside the packed range
use compiler builtins, which can link to system libc. Decimal parsing
consumes a byte span, distinguishes malformed input from overflow, and
accepts the entire signed 64-bit range.

See the [matrix test instructions](testdata/README.md) and the
[memory benchmark](../bench/libc/memory.c).
