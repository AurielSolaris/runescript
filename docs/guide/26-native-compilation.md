# 26. Compiling to x86-64

RuneScript can compile a subset of the language to NASM assembly for
**Linux x86-64 with GNU libc (glibc)**. Use `--target asm` to inspect the
assembly or `--target native` to build an ELF executable. The native build
requires `nasm` and a glibc-targeting `cc` on Linux x86-64. The assembly
target only needs the RuneScript compiler. Musl libc and freestanding
output may be added in the future.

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
cc -o rcat-asm rcat-generated.o -O2 -fno-strict-aliasing internal/asmgen/target/native_runtime.c
```

Generated files that require the C runtime carry a comment naming
`native_runtime.c`. Assembly without that marker can be linked with just
the generated object. Without `-o`, the compiler replaces the source
extension with `.asm` or `-native`, depending on the target.

## Supported language features

The backend verifies the same typed IR used by the other targets. Checked
signed arithmetic and conversions retain overflow, divide-by-zero, and
range diagnostics. Native execution also retains bounds checks, null
checks for supported nullable types, and the RuneScript call-depth limit.

The current subset includes signed integer values, booleans, strings,
direct calls, and control flow. It supports `process.args()`, string
array indexing, byte stream reads and writes, and a single
`catch (Error ...)` per `try`. A `finally` clause can clean up resources
on success or on failure. Functions can use up to 64 local and temporary
stack slots. Nullable signed values and transfers such as `return`
across a `finally` clause are currently unsupported. Reachable unsupported
constructs cause a build error.

## Compare file-copy performance

Run `go run ./bench/rsbench rcat-asm -runs 10` from the repository root.
The runner builds the native executable from RuneScript and separately
assembles the handwritten NASM baseline. It compares both with the
RuneScript VM and GNU cat, checks SHA-256 output before timing, and
reports medians including process startup and draining standard output.
See the [measured results](../../README.md#rcat-vs-gnu-cat).
