# Rune libc

Include `<runescript/rune.h>` with the `libc/` directory on the compiler's
include path to use the bundled C helpers. The original `rune.h` entry
point also works. Linux x86 and x86-64 consumers can include it in C11
translation units without enabling GNU extensions in system headers. The C target
selects one OS adapter at compile time. Each adapter uses the same memory
and checked decimal routines. The native runtime still uses system
services for diagnostics, sorting, file metadata and other operations.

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

## Cryptography

The Linux [crypto adapter](linux/crypto.h) delegates randomness, SHA-2,
HMAC-SHA-256, and AES-GCM to OpenSSL 3 or later. The NASM linker enables the
adapter and links `libcrypto` when a program calls `std:crypto`. The native
runtime passes packed byte arrays directly to the library. See
[`std:crypto` and native build requirements](../docs/guide/50-std-crypto.md).

## Cooperative task scheduling

[`async.h`](async.h) provides a single-threaded deadline queue for
caller-owned events. It uses monotonic timestamps supplied by the caller
and dispatches equal deadlines in insertion order. The Linux native
runtime uses this queue for [`std:async`](../docs/guide/56-std-async.md)
on x86 and x86-64.

## CPU profiles

`profile.go` supplies GCC/Clang options for the target ABI. Scalar `x86`
builds target i386 with x87. `--simd` enables the i686/SSE2 profile and
16-byte packed byte operations. On x86-64, `--simd` uses 16-byte SSE2
lanes for `x86-64` and `x86-64-v2`, 32-byte AVX2 lanes for `x86-64-v3`,
and 64-byte AVX-512BW lanes for `x86-64-v4`. `native` follows the build
CPU. Without `--simd`, builds disable the packed kernels and C
autovectorization. The x86-64 ABI still uses SSE2 for scalar floating
point. The system's libc may dispatch to CPU-specific routines.

The seven memory and string helpers cover copy, fill, comparison, byte
search, length, character search and set search. Each packed load stays
within the input. Small dynamic copies use up to two overlapping chunks
within each buffer. As with memcpy, source and destination must be disjoint.
Larger dynamic copies and comparisons or searches outside the packed range
use compiler builtins, which can link to system libc. Decimal parsing
consumes a byte span, distinguishes malformed input from overflow, and
accepts the entire signed 64-bit range.

`rune_memmove` copies between overlapping ranges. `rune_strnlen` stops at
the first zero byte or the supplied limit, whichever comes first.

See the [matrix test instructions](testdata/README.md) and the
[memory benchmark](../bench/libc/memory.c).

## Matrices

The native runtime uses [the blocked CPU product](matrix.h) for
`std:matrix.mul`. It updates output rows contiguously and accumulates each
dot product in ascending inner-index order. Native builds compile with
floating-point contraction disabled.

Linux x86-64 builds with `--cuda` can use [a tiled binary64 kernel](linux/matrix_ptx.h)
for large products. [The CUDA adapter](linux/matrix_cuda.h) loads
`libcuda.so.1` and lets the driver compile the embedded PTX. It checks
each operation before copying results back to the matrix. CPU fallback
uses the original inputs, including on hosts without a CUDA installation.
The [matrix guide](../docs/guide/22-csv-matrix-semver.md#native-builds-and-cuda)
shows the build command.

## Allocation

The single-threaded native runtime calls `rune_malloc`, `rune_calloc`,
`rune_realloc` and `rune_free`. A 16-byte allocation header records its
slab and requested length. Nine size classes cover total sizes from 32
through 8,192 bytes. The allocator keeps at most one empty 64 KiB slab
per class. Larger allocations have dedicated mappings. Allocation failure
returns NULL and preserves any original allocation passed to realloc.
Reallocating an existing allocation to zero releases it. The runtime's
garbage collector still determines object liveness. Never mix these
pointers with the system allocator.

Linux uses anonymous read/write mappings through the kernel ABI.
BSD uses [mmap](https://man.netbsd.org/mmap.2) and munmap. Windows uses
[VirtualAlloc](https://learn.microsoft.com/en-us/windows/win32/api/memoryapi/nf-memoryapi-virtualalloc)
and [VirtualFree](https://learn.microsoft.com/en-us/windows/win32/api/memoryapi/nf-memoryapi-virtualfree).
A CRT-free Windows build could still import Win32 system libraries.
This adapter still uses CRT error reporting and may depend on compiler
or system memory helpers. No freestanding Windows executable is shipped.

## Numeric conversions

Integer formatting emits pairs of decimal digits. Short binary64 formatting
uses a fixed-width interval calculation when it can prove the shortest
round trip. The general path uses exact integer distances to adjacent
rounding boundaries. Float32 formatting accounts for parsing through
binary64 before narrowing. Strings and JSON output use length-delimited
buffers and preserve embedded zero bytes.

`rune_parse_f64` takes an explicit byte span and accepts the VM's ASCII
grammar without consulting a locale. The short path uses exactly
representable operands. On x86-64 a wider path brackets decimal powers
with two exact bounds and accepts a result only if both bounds round
identically. Regenerate the table with `python3 libc/testdata/powers.py`.
The exact fallback retains 800 significant digits and tracks any remaining
nonzero tail for ties. The JSON parser separately rejects nonfinite results.

The implementation was informed by [Rust's number conversion code](https://github.com/rust-lang/rust/tree/main/library/core/src/num/imp),
[libc++ pool resources](https://github.com/llvm/llvm-project/blob/main/libcxx/src/memory_resource.cpp)
and [C++ integer conversion](https://github.com/llvm/llvm-project/blob/main/libcxx/include/__charconv/to_chars_integral.h).
See the [allocation and conversion benchmarks](../bench/libc/README.md).
