---
section: "Guide"
title: "Compiling to x86 and x86-64"
summary: "Linux ELF32 and ELF64, optional SIMD, and building rcat"
order: 26
source: "docs/guide/26-native-compilation.md"
description: "Compiling to x86 and x86-64 — Linux ELF32 and ELF64, optional SIMD, and building rcat"
---

RuneScript can compile a subset of the language to NASM assembly for
**Linux x86 and x86-64**. Use `--target asm` to inspect the
assembly or `--target native` to build an ELF executable. The native build
requires `nasm` and a C compiler driver on Linux x86 or x86-64. The assembly
target only needs the RuneScript compiler.

## Choose an architecture

Use `--arch x86-64` (the default) for a System V ELF64 executable and
`--arch x86` for a System V ELF32 executable. The 32-bit emitter and bundled
runtime target i386 instructions with x87 floating point. The 32-bit glibc,
dynamic loader, and any other shared libraries can have a higher CPU minimum.
On a 64-bit host, install a multilib C toolchain and 32-bit glibc development
files, and use a kernel with ELF32 execution support. The 32-bit backend
preserves eight-byte RuneScript slots and uses four-byte pointers.

Pass `--simd` to either `--target asm` or `--target native` to enable packed
byte kernels. On x86 this also enables SSE2 floating-point instructions and
sets the minimum to i686 with SSE2. On x86-64 it enables the packed kernels
for the selected profile. Scalar SSE2 instructions remain part of the
x86-64 calling convention and floating-point implementation. RuneScript's
SIMD choice is made at build time. Calls delegated to system libraries
use the system libraries' own CPU selection.

The `x86-64-v2`, `x86-64-v3`, `x86-64-v4` and `native` options select
compiler flags for the embedded C runtime and [Rune libc](https://github.com/AurielSolaris/runescript/blob/main/libc/README.md).
The CLI does not probe the destination CPU. Use the baseline for portable
64-bit builds. Executables require Linux even though Rune libc also has
Windows and BSD I/O adapters.

## Choose a platform libc

For `build --target native`, `--externlibc=native` uses the selected
compiler's default libc. `--externlibc=gnu` requires a glibc toolchain.
`--externlibc=musl` requires a musl-targeting compiler such as
`x86_64-linux-musl-gcc` or `i686-linux-musl-gcc`. Use `--cc` to name a
specific driver or wrapper.

```sh
runescript build --target native --arch x86 --externlibc=gnu -o rcat32 examples/rcat.rsc
runescript build --target native --externlibc=/opt/x86_64-sdk/sysroot --cc=/opt/x86_64-sdk/bin/x86_64-linux-gnu-gcc -o rcat-sdk examples/rcat.rsc
```

An external directory is a dynamic Linux sysroot. Supply the target C
development headers under `usr/include` or the compiler's equivalent,
shared libc and math link inputs, and the target startup objects such as
`Scrt1.o` or `crt1.o`. The driver can use multiarch directories or layouts
such as `usr/lib`, `lib`, `usr/lib32`, and `usr/lib64`. The ELF
interpreter must exist at its target path inside the sysroot. Keep sysroot
symlinks resolvable within that directory. Compiler support files such
as `libgcc` may come from the compiler installation. If the program needs
Raylib or OpenSSL, supply those target libraries in the sysroot as well.

The build checks which development files the compiler and linker used
and validates the output's ELF architecture and interpreter. The target
machine needs the interpreter and shared libraries to run the executable.
The bundled [Rune libc](https://github.com/AurielSolaris/runescript/blob/main/libc/README.md) helpers are used alongside
the chosen platform libc.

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
cc -I. -m64 -march=x86-64 -DRUNE_SCALAR_BYTE_KERNELS -fno-tree-vectorize \
  -O2 -ffp-contract=off -fno-strict-aliasing -o rcat-asm rcat-generated.o \
  internal/asmgen/target/native_runtime.c
```

To link a 32-bit build manually, use the same source revision for both steps.

```sh
runescript build --target asm --arch x86 -o rcat32.asm examples/rcat.rsc
nasm -f elf32 -o rcat32.o rcat32.asm
cc -I. -m32 -march=i386 -mno-mmx -mno-sse -mfpmath=387 \
  -DRUNE_SCALAR_BYTE_KERNELS -fno-tree-vectorize -O2 -ffp-contract=off \
  -fno-strict-aliasing -o rcat32 rcat32.o internal/asmgen/target/native_runtime.c
readelf -h rcat32
./rcat32 README.md
```

The ELF header for `rcat32` should show `ELF32` and `Intel 80386`. Missing
32-bit headers, startup files, or libraries usually indicate an incomplete
multilib installation. If linking works and execution fails, check that
the ELF interpreter named by `readelf -l rcat32` is installed and that the
kernel can execute ELF32 binaries.

For an x86 SIMD build, pass `--simd` when emitting the assembly and use
`-m32 -march=i686 -msse2 -mfpmath=sse` for the manual C build. For an
x86-64 SIMD build, use the chosen profile and omit
`-DRUNE_SCALAR_BYTE_KERNELS -fno-tree-vectorize`.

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

[`std:crypto`](/docs/std-crypto) uses the system OpenSSL library for random
bytes and text, SHA-2, HMAC-SHA-256, and AES-GCM. Compiling a program that calls
it requires the OpenSSL 3 or later development library for the selected CPU
architecture.

Functions can use up to 64 local and temporary stack slots. Nullable
`int64` and `uint64` values, `uint64` arithmetic, and control transfers
such as `return` across a `finally` clause remain unsupported. A reachable
unsupported construct causes a build error.

## Inline C

Use `__C__x86_64` or `__C__x86` as the body of a named, top-level
helper. A helper may supply both bodies with one semicolon after the
last brace. `main` calls the helper just like a RuneScript function.

```runescript
package example;

private int parsed() __C__x86_64 {
    #include <stdlib.h>
    return (int32_t)strtol("321", NULL, 10);
} __C__x86 {
    #include <stdlib.h>
    return (int32_t)strtol("321", NULL, 10);
};

protected int main() {
    trace(parsed());
    return 0;
}
```

Build with `runescript build --target native --arch x86-64 file.rsc` or
`--arch x86`. Both builds print `321`. The x86-64 CPU profiles all
select the x86-64 body. A helper without a body for the selected architecture
produces `ASX-TARGET-009`. Assembly-only, VM, and browser targets also
report that diagnostic.

| RuneScript signature type | C type |
| --- | --- |
| `int8`, `int16`, `int32`, `int64` | `int8_t`, `int16_t`, `int32_t`, `int64_t` |
| `uint8`, `uint16`, `uint32`, `uint64` | `uint8_t`, `uint16_t`, `uint32_t`, `uint64_t` |
| `int`, `sint`, `uint` | `int32_t`, `int32_t`, `uint32_t` |
| `bool` | `_Bool` |
| `float32`, `float64` | `float`, `double` |
| `void` result | `void` |

Use up to 64 named scalar parameters. A typed null faults before C runs.
C conversions inside the body use C semantics. Return a wider value and
cast it in RuneScript when you want RuneScript's checked narrowing.
Strings, managed objects, pointers, and callbacks are outside this boundary.
C code runs as trusted native code.

Put header includes at the beginning of the body. Standard headers come
from the toolchain selected by `--externlibc`. Include `<runescript/rune.h>`
to access the bundled Rune libc helpers. Keep literal braces balanced in
every preprocessor branch. RuneScript ignores braces in C comments and
literals when finding the end of the block. `runescript check` validates
the declaration. A native build invokes the C compiler and maps its
diagnostics back to the `.rsc` source.

The [inline C examples](https://github.com/AurielSolaris/runescript/tree/main/examples/inline-c) cover signed and wide
integers, floating point, platform libc, Rune libc, and architecture selection.

## Typed inline assembly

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
return applies an explicit conversion supported by the native backend.
The example also works as a 32-bit build by replacing `asm x86_64` with
`asm x86` and using `--arch x86`. On that target, the compiler lowers
`bswap` to i386 instructions and sign- or zero-extends results into
eight-byte RuneScript slots. Each assembly block must match the selected
target architecture. Operands are restricted to named bindings and `out`.

## Run the existing benchmark suite

Run `go run ./bench/rsbench verify` to check the compiled binaries
against the suite's expected output. Then run
`go run ./bench/rsbench run -x86 -size small` for the multi-target comparison
or add `-impl rs-asm` to time the native target alone. Both runs check
native output against a golden file or the VM's output.

## Compare file-copy performance

Run `go run ./bench/rsbench rcat-asm -x86 -runs 10` from the repository root.
The runner builds both native architectures with and without SIMD and
assembles the handwritten NASM baseline. It also runs the RuneScript VM,
the JavaScript build, and GNU cat. It checks SHA-256 output before timing and
reports medians including process startup and draining standard output.
See the [measured results](https://github.com/AurielSolaris/runescript/blob/main/README.md#rcat-vs-gnu-cat).
