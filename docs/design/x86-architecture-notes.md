# Linux 32-bit x86 architecture

## Existing pipeline

CodeGraph traces the CLI through `build` and `buildNative` in `cmd/runescript/main.go`, then `driver.CheckInput`, `loader.Load`, `parser.ParseSource`, and `checker.Check`. `ir.LowerWithoutStatementSpans` produces typed IR. `asmgen.EmitFor` verifies it and dispatches to separate x86 and x86-64 NASM emitters. `asmgen.Link` chooses ELF format from the emitted header and passes the matching profile to `libc.Flags` before compiling the embedded C runtime. `libc/memory.h` supplies the byte kernels used by native string and stream operations.

The x86 emitter uses a private stack and eight-byte RuneScript slots, including EDX:EAX result pairs. Pointers are four bytes and zero-extended in slots. EBP addresses frame slots, ESI holds the GOT base, and EDI tracks call depth. The C boundary uses System V i386 stack arguments and aligns ESP to 16 bytes before each call. The existing ABI and runtime layout already implement the ILP32 data model. The linked glibc, loader, and any system libraries impose their own CPU and OS requirements.

## Design

Use Linux ELF32/System V for `x86`. Target i386 integer instructions and x87 floating point in the scalar emitter and C runtime. Set the NASM CPU explicitly, and preserve binary64 rounding at the boundary of x87 arithmetic. Keep the current SSE2 instructions and the i686/SSE2 C profile behind `--simd`. Pass the selection through assembly metadata to the linker. Keep the selected x86-64 profile and the scalar floating-point instructions required by that ABI. Gate Rune libc packed byte kernels and C autovectorization for both architectures.

Typed assembly is checked in `checker.asmExpr`, carried through `ir.InlineAsm`, verified by `ir.verifier.asmReturn`, and currently lowered only by x86-64. Add an explicit `asm x86` architecture and reuse the typed input and output contract. Use caller-saved 32-bit registers and lower byte swapping using rotates on i386. Preserve architecture diagnostics for other targets and for mismatched assembly blocks.

First validate the target and feature plumbing, then verify scalar and optional instruction selection plus runtime semantics. Finish with typed assembly, CLI and cross-language ABI checks, and the existing r-cmp workload. Check emitted NASM, assembled ELF objects, linked binaries, and execution separately.

The [Intel386 System V ABI supplement](https://uclibc.org/docs/psABI-i386.pdf)
defines the stack calling convention. The cross-language probe compiles a C
wrapper for `rs_integer` and checks the incoming stack alignment, operand
order, signed width metadata, and the 64-bit EDX:EAX return. Floating-point
values cross this compiler/runtime boundary as integer slot bits, so x87
registers and XMM registers stay local to the implementing code.
