# Targets and validation

## Choose the actual execution path

| Target | Command form | Verification |
| --- | --- | --- |
| Go closure VM | `runescript run [--module-dir ROOT] ENTRY.rsc [args...]` | Default local execution. Check output, errors, and exit status. |
| Experimental register VM | `runescript run --register-vm ENTRY.rsc` | Eligible functions execute in scalar registers. Other functions fall back to closures. Benchmark the whole workload before adopting. |
| JavaScript | `runescript build --target js -o "$scratch/app.mjs" ENTRY.rsc` | Use Node for CLI parity or exercise the browser host. Generated output is an ES module. |
| Web | `runescript build --target web -o "$scratch/site" PROJECT` | Inspect generated pages and run browser smoke tests when available. See [web](web.md). |
| NASM | `runescript build --target asm --arch x86-64 -o "$scratch/app.asm" ENTRY.rsc` | Check generated source and target rejection paths. Assembly emission alone requires no NASM installation. |
| Native ELF | `runescript build --target native --arch x86-64 -o "$scratch/app" ENTRY.rsc` | NASM and a Linux C toolchain selected with `--externlibc` link the executable. Run it to verify actual behavior. |
| Browser graphics WASM | `runescript build --target wasm -o "$scratch/game" ENTRY.rsc` | Serve the directory and exercise Raylib in a browser. This packages a Go runner and staged sources. |

Build from the intended import root. Use a fresh output directory for web and WASM. For an isolated CLI experiment in a Go checkout, create `scratch=$(mktemp -d)` and build the CLI into it, then set `rune="$scratch/runescript"`. Use the release-matched guide to check CLI flags when working against an older compiler.

## JavaScript and host interop

- For a CLI program, `node "$scratch/app.mjs" args...` supplies the Node environment. The generated module also exports `run(options)` and `RuneScriptError`. For embedding, set only the host services the program requires, such as `args`, `stdin`, `stdout`, `stderr`, `stdoutBytes`, or filesystem services. Use `--source-map` for source mapping and `--minify` when needed.
- Declare `extern "./clock.mjs" float64 now();` at top level. The import string resolves from the generated JavaScript module. Provide a matching named export. The declaration is visible only in that RuneScript file, and an extern callback needs a lambda wrapper.
- Check the supported boundary types and runtime checks before designing an extern. A JavaScript result must match its declared RuneScript type. A class or interface value returned from JS must preserve a RuneScript object identity that was passed in. Arrays are not a general extern bridge. Distinguish host-neutral built-in extern modules from direct host imports.
- A VM rejection of browser APIs or JavaScript externs with `ASX-TARGET-002` is a target mismatch. Build with the intended JavaScript target instead of changing the type or disabling diagnostics.

## Native and graphics

- `x86-64` is the baseline. `x86` emits ELF32 for i386/x87 by default and for i686/SSE2 with `--simd` and requires a compatible linker, development environment, and execution support. `x86-64-v2`, `-v3`, `-v4`, and `native` select C runtime and Rune libc tuning. Use a profile the deployment machine supports. Follow the actual emitter selected by the compiler, especially for `--arch native`.
- For matrix or vector benchmarks, build native scalar and `--simd` profiles
  explicitly and verify numerical results at the same precision before
  comparing timings. Packed kernels depend on the operation. The opt-in
  `--cuda` profile can dispatch large binary64 matrix products to a supported
  GPU and falls back to CPU execution. A successful CUDA-enabled build alone
  does not establish that the GPU ran the workload.
- A native project can pass `check` yet fail at a reachable operation such as a VM-only host call, an unsupported conversion, or an unsupported return through `finally`. Verify the ordinary native baseline before introducing a native optimization. Diagnose gaps using the emitted function name, exact operation, and the mapped host calls.
- Desktop graphics uses `use "rune:gfx";` and optionally `use "rune:gui";`. Build the Go CLI with `CGO_ENABLED=1 go build -tags runescript_gfx ./cmd/runescript` into an appropriate output path. Use the project's Raylib platform dependencies. Emit native NASM without a system Raylib installation if only inspecting output. Native graphics linking requires system Raylib and covers a smaller set than the Go and WASM paths. Browser WASM graphics and browser DOM rendering are separate workflows.
- For `rune:ui` on Linux, build the VM with `CGO_ENABLED=1 go build -tags runescript_ui_gl` or select ELF32/ELF64 with `build --target native --arch`. Test headless layout and pixel fixtures across the required targets, then exercise the desktop input path on X11 or XWayland. The presenter loads system OpenGL at runtime. [Application UI guide](../../../docs/guide/53-rune-ui.md)
- The native emitter has representation limits for some nullable or wide values and limits on frame slots. Judge supported operations at the call sites and profiles the application uses. For real CLI programs, preserve the user's stdout, stderr, and status contracts when replacing a runtime path.

## Inline C

Use `__C__x86_64 { … };` or `__C__x86 { … };` as the full body of a
top-level helper. A helper can declare both variants before its final
semicolon. Match `--arch x86-64` or `--arch x86` when building and run
each ELF to verify the ABI. `check` validates RuneScript placement and
the signature. The native build checks the C itself.

The RuneScript signature declares the named inputs and result. Use exact
integer widths, `bool`, `float32`, `float64`, or a `void` result.
`int`, `sint`, and `uint` map to 32-bit C integers. Include any needed
headers at the beginning of the block. `--externlibc` controls the entire
build. `<runescript/rune.h>` exposes the bundled helpers. Check
[the guide](../../../docs/guide/26-native-compilation.md#inline-c) and
[the five integration examples](../../../examples/inline-c).

## Inline assembly

Use only when the task requires the x86-64 boundary and normal RuneScript or a bulk library operation is insufficient. Verify the current checkout implements the feature before using it.

```rsc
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

Expect `67305985`. The block must be returned directly or through one explicit native-supported cast from a named top-level helper. `main` calls the helper. The result type is exactly `int32` or `uint32`. Bind one or two read-only operands of the same type with `name = {RuneScriptExpression};` at the start of the body. Bindings evaluate in order. Initialize `out` with `mov out, inputName;`, then use `and`, `or`, or `xor` with another input or `not` and `bswap` on `out`. The compiler assigns registers and clobbers. Keep the body within this grammar, without explicit register operands, memory, directives, or embedded branching.

`check` validates the source. Building or running an unsupported target reports `ASX-TARGET-006` even if the block is in an uncalled loaded function. Source architecture is `x86_64`; CLI profile is `x86-64`. Test signed and unsigned edge patterns with a portable oracle and cover input calls and fault order when relevant.

## Diagnose and measure

1. Resolve parse and import errors before diagnosing follow-on type errors. `ASX-USE-004` commonly indicates the invocation directory, and `ASX-USE-007` indicates an unexpected package name. Inspect help and source spans before guessing a syntax change.
2. Track stdout, stderr, and status independently. With portable code, run the default VM and the requested compiled target on the same fixtures. A native-only source needs a portable reference or expected results.
3. Prefer bulk primitives for whole buffers before adding an assembly function call per element. Verify outputs before timing. Separate compile time, cold launching cost, and steady-state work when relevant. Record toolchain, target flags, input sizes, repetitions, and variability. The existing [r-utils results](../../../bench/r-utils/inline-asm-results.md) cover the distinction between scalar per-byte assembly and a packed bulk runtime.
4. The [diagnostics guide](../../../docs/guide/08-diagnostics.md), [JavaScript guide](../../../docs/guide/11-javascript.md), [graphics guide](../../../docs/guide/25-native-graphics.md), [native guide](../../../docs/guide/26-native-compilation.md), and [benchmark harness](../../../bench/README.md) cover deeper details.
