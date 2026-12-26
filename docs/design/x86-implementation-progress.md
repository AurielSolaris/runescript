# Linux 32-bit x86 implementation progress

## Reconnaissance

Created `feature/x86` from `main` at `5ae2be7`. That revision includes the merged typed inline-ASM work. Preserved the pre-existing untracked Fibonacci JavaScript file and `snake-web/`.

Queried the existing CodeGraph SQLite index for the native pipeline and installed the documented CLI under `/tmp`. Ran `codegraph status`, `sync`, `impact EmitFor`, and caller queries for `rune_memprefix` and `InlineAsmDiagnostic`. The impact includes CLI builds, native benchmarks, docs examples, and rcat integration. Used source inspection to fill C header and assembler-string references that the index does not resolve.

NASM and multilib CC are present. A `cc -m32 -march=i386` probe linked as ELF32 and ran on the Linux host. No pre-SSE2 processor or QEMU user emulator has been verified locally.

## Target, runtime, and inline ASM

Threaded `--simd` through CLI validation, assembly metadata, linker flags,
and separate libc profiles. The baseline emitter uses `cpu 386`, integer
slot copies, and x87 floating-point comparisons. The 32-bit C helper rounds
x87 results to binary64 before returning slots. The SSE2 emitter and packed
runtime kernels are opt-in. Added the `asm x86` typed dialect and reused
the existing block typing and output constraints.

Followed `codegraph impact InlineAsmDiagnostics` and
`codegraph callers Unsupported` to update the Go VM's remaining diagnostic
paths. The focused regression suite initially exposed a transitive SSE
include in the decimal parser. `codegraph explore rune_digits8
rune_parse_f64` located the packed digits path and the MXCSR-dependent
floating-point fast path. Gated the former with SIMD and routed the scalar
i386 parser through the existing exact integer ratio code.

## Verification

- Focused native VM-parity, ELF32 feature, libc number, and inline-ASM tests
  passed. Verified both SSE2 modes by running linked ELF32 programs.
- The i386 ABI probe assembled an ELF32 object, linked an independent C
  helper, and verified the runtime argument order, 16-byte call alignment,
  and 64-bit return value.
- `readelf -h` verified that the scalar NASM object was ELF32/Intel 80386.
  Disassembly of the scalar emitter and runtime objects showed no XMM,
  YMM, ZMM, MMX registers, or sampled post-i386 integer opcodes. The SSE2
  runtime object contained packed byte comparisons.
- GCC and Clang both compiled the scalar 32-bit C runtime. Linux amd64 ran
  the executable in native compatibility mode. An original i386 processor
  was unavailable.
- The sandbox blocked loopback listeners and some ELF32 I/O syscalls. The
  full `go test ./...` suite passed with those host facilities available.
- The runtime benchmark checked 149 cases across VM, JS, four native
  profiles, TypeScript, and available checked TypeScript variants.
- Investigated the README translation parity check using
  `codegraph explore TestTranslationsKeepCodeBlocks`. Synchronized the
  native build command examples, then reran the focused translation check
  and the full suite.
- Refreshed dispatch, BFS, HTTP and crypto, LeetCode, Fibonacci,
  Levenshtein, the runtime suite, rcat, and r-utils with their existing
  reference implementations. The README flags workloads that could not
  compile on a target. The native crypto runs used matching system OpenSSL
  libraries for ELF32 and ELF64.
