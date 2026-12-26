---
section: "Guide"
title: "Compiling to x86 and x86-64"
summary: "NASM, GNU libc, and building rcat"
order: 26
source: "docs/guide/26-native-compilation.md"
description: "Compiling to x86 and x86-64 — NASM, GNU libc, and building rcat"
---

RuneScript can compile a subset of the language to NASM assembly for
**Linux x86 and x86-64 with GNU libc (glibc)**. Use `--target asm` to inspect the
assembly or `--target native` to build an ELF executable. The native build
requires `nasm` and a glibc-targeting `cc` on Linux x86 or x86-64. The assembly
target only needs the RuneScript compiler. Musl libc and freestanding
output may be added in the future.

## Choose an architecture

The baseline is `--arch x86-64`. Use `--arch x86` for an ELF32 executable
on i686 with SSE2. On a 64-bit host this needs a multilib compiler, a
32-bit glibc development environment and a kernel with i386 compatibility.
The 32-bit backend preserves eight-byte RuneScript slots and uses four-byte
pointers for object headers and garbage collection.

The `x86-64-v2`, `x86-64-v3`, `x86-64-v4` and `native` options select
compiler flags for the embedded C runtime and [Rune libc](https://github.com/AurielSolaris/runescript/blob/main/libc/README.md).
The CLI does not probe the destination CPU. Use the baseline for portable
64-bit builds. Executables require Linux even though Rune libc also has
Windows and BSD I/O adapters.

## Build rcat

From the repository root, build the file-copy example and give the executable
a file to copy. With no operands, it copies standard input. Put RuneScript
build options before the source filename.

```sh
runescript build --target native -o rcat-asm examples/rcat.rsc
./rcat-asm README.md
```

The compiler emits the executable's control flow from `examples/rcat.rsc`.
The native runtime provides strings, command-line arguments, binary streams,
memory management, and runtime error reporting.

## Inspect and link the assembly

```sh
runescript build --target asm -o rcat-generated.asm examples/rcat.rsc
nasm -f elf64 -o rcat-generated.o rcat-generated.asm
cc -I. -o rcat-asm rcat-generated.o -O2 -ffp-contract=off -fno-strict-aliasing internal/asmgen/target/native_runtime.c
```

To link a 32-bit build manually, use the same source revision for both steps.

```sh
runescript build --target asm --arch x86 -o rcat32.asm examples/rcat.rsc
nasm -f elf32 -o rcat32.o rcat32.asm
cc -I. -m32 -march=i686 -msse2 -mfpmath=sse -ffp-contract=off -O2 -fno-strict-aliasing -o rcat32 rcat32.o internal/asmgen/target/native_runtime.c
```

All 32-bit programs and programs that call `trace` use the C runtime. For a non-default 64-bit profile,
add the matching `-march=` option to the manual C command.
Generated files that require the C runtime carry a comment naming
`native_runtime.c`. Assembly without that marker can be linked with just
the generated object. Without `-o`, the compiler replaces the source
extension with `.asm` or `-native`, depending on the target.

## Supported language features

The backend verifies the same typed IR used by the other targets. Checked
signed arithmetic and conversions retain overflow, divide-by-zero, and
range diagnostics. Native execution also retains bounds checks, null
checks for supported nullable types, and the RuneScript call-depth limit.

Both backends use Rune libc for decimal string casts to `float32` and
`float64`. The decimal separator is always a period. The parser rounds
to binary64 first, then to binary32 for `float32`. Invalid input raises
a `TypeError`. JSON conversion rejects nonfinite results.

Native builds support classes with inheritance, interface dispatch, static
members, bound methods, and accessors. Structs support field-by-field
comparison and value updates. Arrays support class and struct elements,
nesting, mutation, searching, and stable sorting with or without a
comparator. Sets support membership and append. Native I/O includes
command-line arguments and byte streams. Selected string and JSON
operations include `string.cut`, builders, and replacers.

[`std:crypto`](std-crypto.html) uses the system OpenSSL library for random
bytes and text, SHA-2, HMAC-SHA-256, and AES-GCM. Compiling a program that calls
it requires the OpenSSL 3 or later development library for the selected CPU
architecture.

Functions can use up to 64 local and temporary stack slots. Nullable
`int64` and `uint64` values, `uint64` arithmetic, and control transfers
such as `return` across a `finally` clause remain unsupported. A reachable
unsupported construct causes a build error.

## Inline assembly on x86-64

Put an assembly expression in a return from a top-level helper function.
A binding such as `value = {input};` evaluates the RuneScript expression
inside the inner braces and makes its value available to instructions as a
read-only operand. Bind one or two inputs of the exact declared assembly
result type, `int32` or `uint32`, before the first instruction. Initialize
`out` with `mov out, value;` and then use `and`, `or`, or `xor` with a named
input, or `not` and `bswap` on `out`. The compiler assigns registers.

```runescript
package main;

private int32 swapBytes(int32 input) {
    return asm x86_64(int32) {
        value = {input};
        mov out, value;
        bswap out;
    };
}

protected int main() {
    trace(swapBytes(0x01020304));
    return 0;
}
```

This program prints `67305985`. Build it with
`runescript build --target native --arch x86-64 source.rsc`.
The assembly result must match the helper's return type exactly unless the
return applies an explicit conversion supported by the native backend. Code
that uses inline assembly requires an x86-64 assembly or executable build.

## Run the existing benchmark suite

Run `go run ./bench/rsbench verify` to check the compiled binaries
against the suite's expected output. Then run
`go run ./bench/rsbench run -size small` for the multi-target comparison
or add `-impl rs-asm` to time the native target alone. Both runs check
native output against a golden file or the VM's output.

## Compare file-copy performance

Run `go run ./bench/rsbench rcat-asm -runs 10` from the repository root.
The runner builds the native executable from RuneScript and separately
assembles the handwritten NASM baseline. It compares both with the
RuneScript VM and GNU cat, checks SHA-256 output before timing, and
reports medians including process startup and draining standard output.
See the [measured results](https://github.com/AurielSolaris/runescript/blob/main/README.md#rcat-vs-gnu-cat).
