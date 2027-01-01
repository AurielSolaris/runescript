<p align="center">
  <img src="assets/runescript.png" alt="RuneScript logo: a rune-styled snowflake with lightning accents" width="160">
</p>

<h1 align="center">RuneScript</h1>

<p align="center">A statically typed, general-purpose language inspired by ActionScript, implemented in Go.</p>

<p align="center">
  <a href="https://ko-fi.com/aurielsolaris"><img src="assets/support-me-on-kofi.png" alt="Support RuneScript with a voluntary donation on Ko-fi" width="196"></a>
</p>

<p align="center"><strong>English</strong> · <a href="localization/bn/README.md" lang="bn">বাংলা</a> (Bengali) · <a href="localization/heb/README.md" lang="he">עברית</a> (Hebrew)</p>

---

RuneScript keeps ActionScript's identity (`package`, `trace`, `int`/`uint`,
`public`/`protected`/`private`) and changes the syntax to a C-family style:
types come before names, every function starts with an access modifier
(`public int add(int a, int b)`) instead of a `function` keyword, and
semicolons are required. Its type checking is strict: nothing is implicitly `any`, and
signed and unsigned integers never mix silently.

RuneScript runs from a standalone CLI with a Go VM. It can emit JavaScript
modules, build static multi-page websites, or compile supported programs
to native Linux x86 and x86-64 executables. Its raylib graphics packages work
on desktop and target browsers through WebAssembly. The language uses
its own syntax and type rules.

```actionscript
package main;

public void sayHi(string message, int times) {
    for (int i = 0; i < times; i++) {
        trace(message);
    }
}

protected int main() {
    sayHi("Hello world", 3);
    return 0;
}
```

## Status and features

The CLI reports `1.0.0-dev`, the development version for the 1.0.0 release.
The roadmap tracks release requirements, including the remaining native parity
work. [Roadmap](docs/ROADMAP.md#v100-release-targets)

### Language and object model

- **Functions and modules.** Programs enter through `protected int main()`
  and return an exit status. Functions support recursion, prototypes, nested
  definitions, function types, callbacks, and lambdas. Import packages with
  `use "geom";` or individual files with `use "./lib/x.rsc";`. Each
  `.rsm` module declares a SemVer version and can declare an author and
  license. [Functions](docs/guide/06-functions.md) ·
  [Packages and files](docs/guide/12-packages-and-files.md)
- **Checked types.** RuneScript supports `int`/`sint`, `uint`, exact-width
  integers from `int8` to `uint64`, IEEE 754 floats, `bool`, `char`, `string`,
  and `void`. Generic `float` starts at 32-bit precision and widens when
  needed. C-style conversions are checked, integer overflow and division by
  zero raise errors, and intermediate `int`/`uint` expressions can widen
  exactly. A declaration such as `int n;` starts at `int.null`, which can
  be tested with `n.isNull`. [Numbers](docs/guide/18-numbers.md) ·
  [Conversions](docs/guide/13-floats-and-conversions.md) ·
  [Typed nulls](docs/guide/17-typed-nulls.md)
- **Structs and object-oriented programming.** Structs are value types with
  named fields, constructors, methods, and field-by-field equality.
  Classes on the VM and JavaScript targets have reference semantics, member
  visibility, single inheritance, overrides, `super`, and runtime method
  dispatch. Classes also support static members, bound method values,
  getters, and setters. Classes explicitly implement separately declared contracts such
  as `Drawable<int>` and `Drawable<string>`.
  [Structs](docs/guide/19-structs.md) ·
  [Classes and interfaces](docs/guide/24-classes.md)
- **Control flow and errors.** Use the C-family operators and control flow,
  including `if`, `while`, `for`, and `for each`. Use `trace(...)` for output
  and `throw`, `try`, `catch`, and `finally` to handle errors. Runtime errors
  such as integer overflow are catchable. [Control flow](docs/guide/05-control-flow.md) ·
  [Errors](docs/guide/14-errors.md)

### Standard library

- **Text and collections.** Strings support concatenation and interpolation.
  Arrays support nesting, bounds-checked indexing, iteration, slicing,
  searching, and stable sorting. Sets provide unique insertion and membership checks.
  `std:string` includes splitting, joining, `cut`, builders, replacers, and
  callback-based operations.
  [Text and arrays](docs/guide/16-text-and-arrays.md) ·
  [Sets](docs/guide/sets.md) · [String library](docs/guide/10-std-string.md)
- **I/O, data, and time.** The VM and JavaScript targets provide streams,
  process arguments and environment variables, file and directory operations,
  and Node.js-style path utilities. The standard library also covers checked
  JSON reading and writing, CSV, matrix operations, SemVer matching,
  timestamps, and sleep. [Files and I/O](docs/guide/20-files-and-input.md) ·
  [JSON](docs/guide/21-json.md) ·
  [CSV, matrices, and versions](docs/guide/22-csv-matrix-semver.md) ·
  [Time](docs/guide/27-std-time.md)
- **Cooperative tasks.** `std:async` queues callbacks with `spawn` and
  `after` and waits for them with `await`. Supported only in the Go VM,
  Linux native x86 and x86-64 builds, and standalone Node.js modules.
  [Async guide](docs/guide/56-std-async.md)
- **HTTP and cryptography.** The Go VM provides an HTTP client and uses Go's
  standard library for random bytes, SHA-2, HMAC-SHA-256, and AES-GCM.
  Linux NASM builds use the system OpenSSL `libcrypto` for cryptography.
  [HTTP](docs/guide/49-std-http.md) · [Cryptography](docs/guide/50-std-crypto.md)

### Build targets and graphics

| Target | What it runs or produces |
|---|---|
| VM | `runescript run` executes source locally. Use `--watch` to rerun it on save. |
| JavaScript | `build --target js` emits a standalone ES module with optional source maps, including reachable code and the runtime helpers it uses. |
| Web | `build --target web` builds multi-page sites with shared runtime modules, CSS or SCSS, static HTML, and optional hydration. |
| Linux native | `build --target asm` emits NASM source. `build --target native` links supported programs as Linux x86 or x86-64 executables. |
| Embedded boards | `runescript boards` lists targets. `build --target board` cross-compiles a checked RuneScript program for the Raspberry Pi Pico, Pico W, or Pico 2 and emits Thumb assembly, an ARM object, or an SRAM-linked ELF. |
| Android APK | `build --target apk --app-id <id>` packages a signed APK with a generated launcher and automatic multidex. [Native Android app guide](docs/guide/58-rune-android.md) |
| Android DEX (experimental) | `build --target dex` emits standalone DEX for covered core language features. [Android DEX guide](docs/guide/57-android-dex.md) |
| Browser graphics | `build --target wasm` bundles the Go VM with Raylib's WebAssembly backend. |

Native helpers can use `__C__x86_64 { … };` or `__C__x86 { … };` as their
body. The RuneScript signature defines the scalar types at the C boundary,
and `--externlibc` selects the platform libc for the whole build.
[Inline C guide](docs/guide/26-native-compilation.md#inline-c) ·
[Runnable examples](examples/inline-c)

The native compiler embeds [Rune libc](libc/README.md), whose C library
adapters cover Linux, Windows, and BSD. Desktop and WebAssembly graphics
provide `rune:gfx` drawing and input plus `rune:gui` widgets. Linux NASM
builds use system Raylib for the supported window, drawing, and input
primitives. [Native compilation](docs/guide/26-native-compilation.md) ·
[Graphics](docs/guide/25-native-graphics.md)

`rune:ui` provides typed application templates, CSS-like styles, and basic
widgets. Its RuneScript layout engine draws through its own software
renderer. Linux windows present those pixels through system OpenGL on
the Go VM and native x86 and x86-64. [rune:ui guide](docs/guide/53-rune-ui.md) ·
[Interactive demo](examples/ui/README.md)

The Linux Go VM provides `rune:unix` for synchronous and asynchronous
processes, child supervision, interactive terminals, and durable operations
under an open filesystem root. Child exits and PTY output can share a
readiness wait with `std:socket` connections.
[Unix processes and filesystem guide](docs/guide/52-rune-unix.md)

### Web development and tools

- **Components and browser APIs.** `rune:dom` provides checked HTML and SVG
  templates, component tags with typed properties, escaped interpolation,
  conditionals, keyed lists, signals, and reactive collections. It also supports typed events, element references,
  two-way bindings, slots, context, lifecycle hooks, and timers with
  automatic cleanup. [Web pages](docs/guide/15-web-pages.md) ·
  [Reactivity](docs/guide/31-reactivity.md) ·
  [Browser APIs](docs/guide/35-browser-apis.md)
- **Publishing and navigation.** Generate static HTML with selective
  hydration, publish Markdown trees, or use hash, history, and multi-page
  routing. Web builds support CSS extraction, route splitting, minification,
  and bundle analysis. The dev server provides hot module replacement and
  RuneScript DevTools. [Static generation](docs/guide/45-static-generation.md) ·
  [Routing](docs/guide/37-routing.md) · [Web CLI](docs/guide/47-web-cli.md) ·
  [Browser tools](docs/guide/48-browser-tools.md)
- **Interop and editors.** Use `extern` to call JavaScript. RuneScript
  checks returned values against their declared types and preserves class
  identity when a JavaScript function returns a RuneScript object.
  `runescript lsp`
  provides diagnostics, navigation, signature help, local rename, formatting,
  and quick fixes. Use `-Werror` or `--allow <code>` to configure warnings.
  [JavaScript interop](docs/guide/11-javascript.md#calling-javascript-extern-functions) ·
  [Diagnostics](docs/guide/08-diagnostics.md) · [Editors](editors/README.md)

For examples, try the [BFS visualizer](examples/bfs/), the
[web notebook](examples/web-platform/), or the
[terminal router demo](examples/browser/).

## Install

The installer requires Go 1.25 or newer, builds the `runescript` CLI with its
Go VM, and adds it to your PATH.
Use Node.js to run generated JavaScript and NASM plus a glibc-targeting
`cc` to link native executables on Linux x86-64. [Download Go](https://go.dev/dl/)

```sh
# Linux, macOS
curl -fsSL https://raw.githubusercontent.com/AurielSolaris/runescript/main/install.sh | sh
```

```powershell
# Windows (PowerShell)
irm https://raw.githubusercontent.com/AurielSolaris/runescript/main/install.ps1 | iex
```

Options, uninstalling, and installing from a clone are in the
[getting-started guide](docs/guide/01-getting-started.md).

Use `runescript --help` to list commands and `runescript --version` to
identify the installed build. A checkout build reports its full Git
revision and marks builds that include uncommitted changes. An install
from a versioned Go module reports the module version when Git metadata
is unavailable.

## Build and run from source

```sh
go build -o runescript ./cmd/runescript
./runescript run examples/hello.rsc
./runescript check examples/signedness_error.rsc   # shows a compile-time error
./runescript build examples/fizzbuzz.rsc            # writes examples/fizzbuzz.js
node examples/fizzbuzz.js                         # runs it (Node.js 24+)
./runescript build --target web --extract-css -o site-dist examples/multi-page
./runescript build --target wasm -o game-web examples/native/keep-up.rsc
./runescript dev examples/fizzbuzz.rsc              # serves it, reloading on every save
./runescript run --watch examples/hello.rsc         # runs it again on every save
./runescript run examples/brainfuck.rsc examples/bf/hello.bf   # arguments follow the file
go test ./...
```

> RuneScript programs use the `.rsc` extension, and package directories hold
> `.rsm` files. Like Perl, the extension is a convention: the CLI and file
> `use`s accept other file names. For the web target, the manifest uses
> `.rsc` entry files and `.html` pages.

### Go execution engines

`runescript run` uses the closure engine by default. It compiles verified IR
into Go functions, fuses local loads with null checks, and compiles array
length, indexing, and indexed assignments directly. Numeric arrays store
compact values with per-element null flags and retain shared mutation
through aliases.

`runescript run --register-vm` enables the experimental register engine.
It uses typed scalar registers for eligible functions, executes checked
arithmetic and comparisons on scalars, and passes scalars directly between
register functions. Functions that need aggregates, indirect calls, native
calls, or exception handlers use the closure engine.

Try `./runescript run --register-vm bench/suite/a02_fib_rec/main.rsc 20`.

### Browser WASM runner

`build --target wasm` bundles a dedicated Go runner that checks and
executes staged RuneScript sources with raylib. The browser binary excludes
the JavaScript and NASM emitters, dev server, and language server. In a
Linux x86-64 build, `app.wasm` decreased from 29.56 MB to 7.22 MB raw
and from 6.77 MB to 1.89 MB gzipped. [Graphics guide](docs/guide/25-native-graphics.md)

### Experimental Android DEX target

```sh
./runescript build --target dex -o classes.dex tests/testdata/dex/branch-call.rsc
```

RuneScript emits DEX directly for ART. The API 23 and API 37 fixtures compare
checked numbers, typed nulls, collections, objects, function values, modules,
and exceptions against the RuneScript VM. The emitter selects compact
instructions and uses primitive operations for eligible signed arithmetic.
A test APK also launches the generated DEX on both images. The
[Android DEX guide](docs/guide/57-android-dex.md) lists coverage and test commands.
Use [`build --target apk`](docs/guide/58-rune-android.md) to build a signed
debug APK. `rune:android` provides native Views and templates, inline and
linked CSS, keyed View reuse, typed events, named routes and app-private
storage. It also reads packaged assets and localized string resources.
[`rune:archive`](docs/guide/59-rune-archive.md) provides ZIP, USTAR and gzip
in the Go VM and on ART.

On Android, `rune:room` provides app-private SQLite and explicit
transactions. `rune:jni` packages NDK-built C and C++ sources behind typed
DEX calls. [Android SQLite and JNI guide](docs/guide/60-android-room-jni.md)

With the Android SDK and debug keystore set up, build the native counter example.

```sh
runescript build --target apk --app-id org.example.runecounter \
  -o counter.apk examples/android/counter.rsc
```

APK builds support release signing and automatically split oversized DEX
identifier pools across `classes.dex`, `classes2.dex`, and later files.
The compiler-generated multidex APK and the release fixture both ran on
API 23 and API 37 x86-64 emulators. A physical phone also ran the
release-signed three-DEX counter and showed both screens after the
window-inset fix. The build profile uses minimum API 23 and compile and
target API 36. See the [Android guide](docs/guide/58-rune-android.md)
for signing options and device tests.

#### Android APK benchmark

The native counter example was compared with a handwritten Java counter
compiled with D8 in debug mode. Both signed debug APKs used native Android
views and passed the same counter, click, and Back checks.

| Metric | Java + D8 | RuneScript direct DEX |
| --- | ---: | ---: |
| API 23 median cold launch | 580 ms | 589 ms |
| API 37 median cold launch | 1,025 ms | 1,011 ms |
| Signed debug APK | 12.4 KiB | 16.4 KiB |
| Uncompressed `classes.dex` | 5.7 KiB | 11.0 KiB |

Cold launch is the Android activity launch time reported by `am start -W`
after a process force-stop. On each x86-64 emulator, the order of the two APKs was
alternated, with 10 measured launches per APK after two
warm-up launches. The median gaps were small relative to run-to-run variation.
Sustained ART throughput remains unmeasured.

### Experimental Linux x86 and x86-64 backends

`--target asm` emits NASM source. `--target native` assembles and links it
with NASM and a glibc-targeting C compiler. The default remains x86-64.

```sh
runescript build --target native --arch x86 -o rcat32 examples/rcat.rsc
runescript build --target native --arch x86-64 -o rcat64 examples/rcat.rsc
runescript build --target asm --arch x86 -o rcat32.asm examples/rcat.rsc
runescript build --target native --arch x86 --simd -o rcat32-simd examples/rcat.rsc
```

| `--arch` | Output and requirements |
|---|---|
| `x86` | Linux ELF32/System V, i386 instructions with x87 in generated code, 32-bit glibc development files and ELF32 execution support |
| `x86-64` | Baseline ELF64 |
| `x86-64-v2`, `x86-64-v3`, `x86-64-v4` | ELF64 with the selected minimum CPU features for the C runtime and Rune libc |
| `native` | Tune the C runtime for the build CPU |

Choose a profile the destination CPU supports. The 64-bit profiles share
one NASM emitter. Use `--simd` to enable packed byte kernels and
autovectorization. With `--arch x86`, the flag also selects i686 with
SSE2. On x86-64 the selected profile determines the available packed
instructions, and scalar SSE2 follows the ABI. Rune libc provides checked
decimal parsing and platform I/O. The compiler embeds the runtime sources.
See the [native compilation guide](docs/guide/26-native-compilation.md)
for manual linking and current limitations.

The runtime now uses Rune libc for pooled allocation, integer and
floating-point output, and locale-independent decimal input. On the Linux
x86-64 test machine, `nm -u` on the runtime object showed 16 undefined
symbols, down from 30 in the first port and 40 before it. This counts
runtime object references only. The executable still links glibc.

The native backend covers the existing benchmark suite and `rcat.rsc`.
It supports classes with inheritance and interface dispatch, static members,
bound methods, accessors, nested arrays and stable sorting, checked arithmetic,
typed catches, byte streams, and selected string and JSON operations.
Unsupported constructs in reachable functions fail the build. The [guide](docs/guide/26-native-compilation.md#supported-language-features)
lists current limits. The compiler verifies typed IR and retains source-located
runtime diagnostics.

Native structs store fields inline in a single allocation, and field reads
use fixed offsets. The x86-64 compiler can skip copies for unobserved field writes
while preserving evaluation and faults. It can also reuse a fresh private
struct for an immediately following update.

### Rune libc memory benchmark

Median nanoseconds per operation, lower is better. Each cell gives
**Rune libc / system libc**. The [benchmark](bench/libc/memory.c)
rotates through 32 starting offsets, compares equal buffers and searches
for an absent byte. It runs one warmup and nine timed batches of one
million operations per case, rotating the order.

| Bytes | Copy | Compare | Search |
|---:|---:|---:|---:|
| 8 | 1.11 / 1.43 | 2.30 / 1.69 | 1.67 / 1.53 |
| 32 | 0.95 / 1.55 | 1.19 / 1.95 | 0.85 / 1.34 |
| 128 | 2.13 / 1.94 | 3.17 / 2.84 | 1.91 / 3.50 |
| 512 | 5.63 / 5.36 | 9.13 / 8.81 | 7.71 / 8.01 |

Measured on Linux x86-64, Intel Core Ultra 7 155H, GCC 16.2.1 and glibc
2.44. Rune libc was faster across all three 32-byte cases here. The
512-byte paths use system fallbacks and include wrapper overhead. These
microbenchmarks measure hot buffers. Whole-program performance depends
on the workload.

```sh
cc -O2 -march=native -I. bench/libc/memory.c -o /tmp/rs-bench-libc
taskset -c 2 /tmp/rs-bench-libc 8 32 128 512
```

### Rune libc allocation and number conversion

The [runtime benchmark](bench/libc/runtime.cpp) compares Rune libc with
C++ and Rust through the same C ABI. Each lane sees the same 1,024 inputs.
The harness verifies formatted integers and floating-point round trips,
then rotates the order after each sample. Lower is faster.

| Operation, ns/op | Rune libc | C++ | Rust |
|---|---:|---:|---:|
| Allocate and free 16–512 bytes | **7.49** | 8.01 | 8.43 |
| Format int64 | **11.70** | 16.45 | 21.13 |
| Format short decimals | **20.23** | 44.36 | 78.98 |
| Parse short decimals | **8.64** | 16.08 | 19.01 |
| Format mixed float64 values | **22.27** | 35.52 | 91.78 |
| Parse mixed float64 values | **13.59** | 20.20 | 17.06 |
| Parse scientific notation across the float64 range | 35.02 | **19.47** | 21.34 |

These are medians across three processes on the same Linux x86-64
machine, using GCC/G++ 16.2.1 and rustc 1.100.1. Rune libc's pool is
single-threaded. Allocation timings exclude garbage collection.
C++ and Rust both led on full-range parsing. See the [inputs, methods
and raw results](bench/libc/README.md). To reproduce one run, use

```sh
taskset -c 2 sh bench/libc/run.sh
```

## Tests

```sh
go test ./...                                  # unit, golden, docs, and CLI tests
go test ./tests -run '^$' -fuzz=FuzzCheck      # fuzz the parser and checker
go test ./tests -run '^$' -fuzz=FuzzRun        # fuzz the interpreter
```

The suite includes:
- unit tests for every compiler stage;
- golden tests for command-line examples, plus build and binding tests
  for web and graphics examples;
- error programs whose expected diagnostics are written inline as
  `// expect: CODE line:col`;
- runtime-error programs;
- differential tests that compare the Go execution engine and generated
  JavaScript for programs they both support (skipped without Node.js);
- Node.js runs of programs that call JavaScript through `extern`, including
  JavaScript that returns wrong values on purpose;
- a check that browser-compatible JavaScript uses nothing newer than
  ES2015 plus `BigInt`, `??`, and modules;
- tests for the dev server, the file watcher, and `run --watch`;
- a check that every program in the documentation compiles, and that the
  translations keep every code block of the English pages.

## Benchmarks

### Object and interface dispatch

Median time for 100,000 calls on Linux x86-64 with an Intel Core Ultra 7 155H.
The benchmark rotates direct class calls, virtual calls through a base reference,
and calls through a concrete interface reference. Each lane verifies the same
checksum over 12 measured batches after two warm-ups.

| Mode (ms) | RuneScript VM | JS | ASM x64 | ASM x32 | ASM x64 (with SIMD) | ASM x32 (with SIMD) |
|---|---:|---:|---:|---:|---:|---:|
| Direct | 108.220 | 5.968 | 0.504 | 3.915 | 0.447 | 11.113 |
| Base reference | 138.777 | 6.261 | 0.966 | 4.668 | 0.874 | 11.390 |
| Interface reference | 141.614 | 6.040 | 1.052 | 4.554 | 0.859 | 11.100 |

Run `python3 bench/dispatch/compare.py` to reproduce these measurements.

### Breadth-first search

The [maze benchmark](bench/bfs/README.md) verifies the traversal of 98
cells and the same 30-move path against a Python reference. These figures
are median milliseconds per batch of 10,000 solves across 12 measured
batches after two warm-ups.

| Workload (ms) | RuneScript VM | JS | ASM x64 | ASM x32 | ASM x64 (with SIMD) | ASM x32 (with SIMD) | Python | TypeScript |
|---|---:|---:|---:|---:|---:|---:|---:|---:|
| BFS maze | 1365.999 | 105.834 | 65.935 | 248.965 | 60.688 | 323.170 | 217.713 | 16.865 |

### HTTP and cryptography

Median microseconds per operation on the same Linux host, using Python
3.14.10, Node.js 26.15.0, and the system OpenSSL for NASM builds. HTTP uses
persistent loopback connections. Each process verifies its checksums and
times three batches after two warm-ups. The runner rotates process order
across all participating configurations for each workload.

| Workload (µs/op) | Bytes | Ops/batch | RuneScript VM | JS | ASM x64 | ASM x32 | ASM x64 (with SIMD) | ASM x32 (with SIMD) | Register VM | Python | TypeScript / Node.js |
|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| HTTP GET text | 1,024 | 800 | 122.07 | — | — | — | — | — | 132.88 | 107.02 | 131.87 |
| HTTP GET bytes | 1,024 | 800 | 143.00 | — | — | — | — | — | 150.47 | 128.48 | 132.55 |
| HTTP GET text | 65,536 | 400 | 336.97 | — | — | — | — | — | 318.45 | 136.27 | 180.80 |
| HTTP GET bytes | 65,536 | 400 | 767.29 | — | — | — | — | — | 790.12 | 102.96 | 146.21 |
| HTTP POST bytes | 1,024 | 800 | 133.68 | — | — | — | — | — | 130.98 | 95.03 | 112.17 |
| Random bytes | 32 | 20,000 | 1.00 | — | 0.56 | 1.03 | 0.51 | 0.99 | 1.09 | 0.18 | 1.03 |
| Random bytes | 4,096 | 4,000 | 32.57 | — | 3.88 | 3.87 | 3.11 | 3.41 | 31.25 | 5.90 | 3.12 |
| SHA-256 | 1,024 | 8,000 | 3.80 | — | 1.19 | 1.01 | 0.97 | 1.04 | 3.99 | 0.92 | 2.20 |
| SHA-256 | 65,536 | 400 | 114.07 | — | 35.63 | 40.51 | 40.39 | 34.62 | 119.87 | 34.87 | 38.74 |
| SHA-512 | 1,024 | 8,000 | 9.21 | — | 3.55 | 8.49 | 3.21 | 8.30 | 8.13 | 2.99 | 5.56 |
| HMAC-SHA-256 | 1,024 | 6,000 | 5.21 | — | 1.56 | 2.18 | 1.58 | 1.88 | 5.07 | 1.85 | 3.05 |
| HMAC-SHA-256 verify | 1,024 | 6,000 | 4.08 | — | 1.48 | 1.68 | 1.23 | 1.74 | 4.29 | 1.94 | 3.04 |
| AES-GCM seal | 1,024 | 6,000 | 12.66 | — | 2.32 | 2.91 | 2.06 | 2.52 | 12.23 | 1.36 | 7.87 |
| AES-GCM open | 1,024 | 6,000 | 13.19 | — | 1.87 | 2.50 | 1.54 | 2.35 | 13.49 | 1.36 | 4.82 |

The RuneScript JS target does not expose `std:http` or `std:crypto`.
The native targets expose `std:crypto`. Run
`python3 bench/host-stdlib/compare.py --x86` to reproduce the measurements.
See the [benchmark guide](bench/host-stdlib/README.md) for fixture and API details.

### LeetCode examples across three languages

The runner checks the output of every available build against the RuneScript
VM and times ten processes per configuration after two warm-ups. The table
shows median milliseconds including startup. Dashes mark examples that
use features the native backend diagnoses as unsupported. The
[LeetCode benchmark](examples/leetcode/README.md) describes the fixtures.

| Example | RuneScript VM | JS | ASM x64 | ASM x32 | ASM x64 (with SIMD) | ASM x32 (with SIMD) | Python | TypeScript/Node | Output |
|---|---:|---:|---:|---:|---:|---:|---:|---:|---|
| add-binary | 7.829 | 40.175 | — | — | — | — | 15.557 | 36.387 | match |
| add-numbers | 8.457 | 37.750 | — | — | — | — | 15.481 | 35.679 | match |
| contains-duplicate-set | 9.155 | 36.864 | 0.903 | 0.945 | 0.963 | 0.934 | 14.005 | 35.153 | match |
| contains-duplicate | 8.289 | 34.831 | 1.078 | 0.938 | 0.920 | 0.847 | 14.085 | 40.279 | match |
| count-valid-selections | 7.147 | 37.071 | — | — | — | — | 14.048 | 36.041 | match |
| my-atoi | 8.104 | 37.854 | — | — | — | — | 14.755 | 38.077 | match |
| pow | 8.485 | 40.034 | 1.040 | 0.937 | 0.963 | 0.842 | 16.957 | 40.951 | match |
| three-sum-closest | 8.898 | 33.642 | — | — | — | — | 16.946 | 39.681 | match |

### Recursive Fibonacci at n = 24

All 15 configurations returned **46,368**. RuneScript uses an `int64`
result, represented by BigInt in generated JavaScript. Each process ran a
one-second warm-up and a two-second measurement phase. The table covers
calls to Fibonacci and excludes process startup. A02 below includes
process startup and uses a 32-bit result.

| Language or target | Mean per call (ms) | Timed calls |
|---|---:|---:|
| RuneScript VM | 97.877 | 21 |
| JS (Node) | 4.061 | 493 |
| ASM x64 | 0.686 | 2,918 |
| ASM x32 | 3.026 | 661 |
| ASM x64 (with SIMD) | 0.608 | 3,291 |
| ASM x32 (with SIMD) | 6.569 | 305 |
| RuneScript register VM | 61.528 | 33 |
| RuneScript JS (Bun) | 6.668 | 300 |
| C | 0.096 | 20,821 |
| C++ | 0.092 | 21,639 |
| Java | 0.229 | 8,720 |
| JavaScript · Bun | 0.357 | 5,602 |
| JavaScript · Node | 0.536 | 3,730 |
| PHP | 2.657 | 753 |
| Python | 5.046 | 397 |

The videos below use the earlier 12-configuration measurement. See the
[Fibonacci benchmark](bench/fibonacci/README.md) for the pinned language
references and reproduction commands.

| All languages · 4,000× slower than real time | RuneScript targets · 500× slower than real time |
|:---:|:---:|
| [![Fibonacci(24) across 12 configurations](bench/fibonacci/All-Languages.webp)](bench/fibonacci/All-Languages.mp4) | [![Fibonacci(24) across five RuneScript configurations](bench/fibonacci/RuneScript.webp)](bench/fibonacci/RuneScript.mp4) |
| [Watch all languages (MP4)](bench/fibonacci/All-Languages.mp4) | [Watch RuneScript targets (MP4)](bench/fibonacci/RuneScript.mp4) |

<p>One crossing represents the mean time per call. Both videos are 1920 × 1080 at 30 fps.
See the <a href="bench/fibonacci/README.md">benchmark instructions</a>,
<a href="bench/fibonacci/main.rsc">RuneScript source</a> and
<a href="docs/guide/27-std-time.md">timing guide</a>.</p>

### Levenshtein distance

Each implementation computes the edit distance for all 2,556 unique pairs
of 72 ASCII words. All returned the same sum of **554,324**. Each process
warms up once and times one call. The timer covers the distance calculation
and excludes file loading, startup, warm-up, and summation. Each ASM cell
is the median of three processes. The other cells show one timed process.

| Language or target | Time (ms) | Timed processes |
|---|---:|---:|
| RuneScript VM | 24,783.8 | 1 |
| JS (Node) | 5,819.1 | 1 |
| ASM x64 | 724.1 | 3 |
| ASM x32 | 5,341.3 | 3 |
| ASM x64 (with SIMD) | 516.6 | 3 |
| ASM x32 (with SIMD) | 9,439.9 | 3 |
| RuneScript register VM | 19,960.0 | 1 |
| RuneScript JS (Bun) | 5,717.5 | 1 |
| C | 56.7 | 1 |
| C++ | 46.4 | 1 |
| Java | 98.8 | 1 |
| JavaScript · Bun | 129.0 | 1 |
| JavaScript · Node | 197.7 | 1 |
| PHP | 2,692.2 | 1 |
| Python | 6,987.4 | 1 |

The videos below use the earlier 12-configuration measurement. See the
[Levenshtein benchmark](bench/levenshtein/README.md) for the word list,
pinned language references, and reproduction commands.

| All languages · 5× slower than real time | RuneScript targets · real time |
|:---:|:---:|
| [![Levenshtein distance across 12 configurations](bench/levenshtein/All-Languages.webp)](bench/levenshtein/All-Languages.mp4) | [![Levenshtein distance across five RuneScript configurations](bench/levenshtein/RuneScript.webp)](bench/levenshtein/RuneScript.mp4) |
| [Watch all languages (MP4)](bench/levenshtein/All-Languages.mp4) | [Watch RuneScript targets (MP4)](bench/levenshtein/RuneScript.mp4) |

<p>Each crossing represents one timed call. Both videos are 1920 × 1080 at 30 fps.
See the <a href="bench/levenshtein/README.md">methodology and reproduction steps</a>,
<a href="bench/levenshtein/main.rsc">RuneScript source</a> and
<a href="https://benjdd.com/languages3/">original visualization</a>.</p>

### RuneScript and TypeScript

The [runtime suite](bench/README.md) compares all six RuneScript modes against
TypeScript 1.0 RC (npm `typescript@0.9.7`), including its checked variants
where available. The Linux x86-64 host used an Intel Core Ultra 7
155H, Go 1.27.5, Node.js 26.15.0, NASM 3.02, and GCC 16.2.1. Both x32 builds
ran natively through ELF32 compatibility. All 149 available cases passed
their output checks.

Times are median milliseconds per process on small inputs. One warm-up
preceded five measured runs per case, with execution order randomized using
seed 42. Timing includes startup and excludes compilation.

Run `go run ./bench/rsbench run -x86 -size small -warmup 1 -runs 5 -seed 42` to reproduce the table.

| Workload (ms) | RuneScript VM | JS | ASM x64 | ASM x32 | ASM x64 (with SIMD) | ASM x32 (with SIMD) | TypeScript | TypeScript checked |
|---|---:|---:|---:|---:|---:|---:|---:|---:|
| Empty program | 7.93 | 37.18 | 1.14 | 1.10 | 1.05 | 1.22 | 32.95 | — |
| Iterative Fibonacci | 172.08 | 113.62 | 10.87 | 43.76 | 9.15 | 91.86 | 41.34 | — |
| Recursive Fibonacci (n = 24) | 39.45 | 41.88 | 1.84 | 5.29 | 1.88 | 10.34 | 38.59 | — |
| Prime sieve | 109.05 | 64.51 | 4.83 | 16.14 | 4.13 | 24.17 | 47.20 | — |
| Binary search | 463.21 | 208.51 | 36.27 | 133.22 | 33.95 | 204.55 | 75.11 | — |
| Merge sort | 495.75 | 148.88 | 19.99 | 106.21 | 20.72 | 142.13 | 64.69 | — |
| Quicksort | 296.71 | 105.90 | 14.02 | 57.60 | 15.00 | 86.40 | 57.00 | — |
| Matrix multiply | 108.18 | 74.07 | 4.57 | 53.76 | 5.22 | 49.14 | 47.59 | — |
| Three-body simulation | 832.05 | 153.50 | 18.86 | 564.67 | 20.38 | 212.75 | 42.41 | — |
| Mandelbrot set | 387.57 | 62.51 | 14.36 | 465.16 | 13.71 | 129.19 | 49.14 | — |
| Integer addition | 167.59 | 48.57 | 6.36 | 27.38 | 4.77 | 58.87 | 39.14 | 38.09 |
| Integer division and remainder | 284.59 | 290.35 | 16.84 | 92.64 | 14.94 | 225.11 | 42.22 | — |
| Integer multiplication | 174.26 | 130.05 | 12.62 | 52.29 | 12.11 | 126.48 | 44.86 | 47.51 |
| Loops | 70.22 | 64.08 | 3.12 | 17.51 | 3.28 | 37.81 | 42.65 | — |
| Branches | 171.29 | 147.66 | 14.29 | 49.01 | 13.66 | 100.77 | 53.91 | — |
| Function calls | 237.51 | 115.58 | 9.51 | 42.95 | 11.12 | 99.39 | 46.14 | — |
| Arrays | 126.92 | 103.49 | 6.94 | 29.05 | 6.97 | 53.83 | 53.62 | — |
| Structs | 395.05 | 98.28 | 43.38 | 89.93 | 36.86 | 126.71 | 46.83 | — |
| Strings | 49.01 | 49.30 | 43.72 | 47.87 | 39.37 | 46.35 | 44.29 | — |
| Throw and catch | 88.54 | 91.39 | 15.46 | 27.73 | 19.10 | 27.43 | 93.49 | — |
| JSON | 25.74 | 77.64 | 15.22 | 11.09 | 17.96 | 12.03 | 40.41 | — |

### JavaScript output size

The JS compiler now starts at `main` and emits only reachable RuneScript
functions. It links the runtime helpers and standard-library methods the
generated program uses, including their dependencies. All three modules
below produced identical output in Node.js before and after the change.
The gzip columns compress the unminified output. The synthetic workload
defines 2,000 functions and calls one of them.

| Workload | Raw before | Raw after | Gzip before | Gzip after |
|---|---:|---:|---:|---:|
| Empty program | 29,667 | 12,052 | 9,954 | 4,465 |
| Hello example | 29,674 | 12,283 | 9,963 | 4,564 |
| 2,000 functions, mostly unused | 646,767 | 14,829 | 59,782 | 5,401 |

See [what the JavaScript compiler emits](docs/guide/11-javascript.md#what-the-compiler-emits)
for per-page runtimes and extern import behavior.

### VM and native optimization measurements

The Go harness reports execution time, bytes allocated, and allocations
per run. Warm runs reuse compiled code with fresh execution state. The
regular suites include lazy compilation. Each result below compares a
change with the preceding implementation on the named workload.

| Go VM change | Warm benchmark result |
|---|---|
| Fused local load and null check | Loops took 11% less time and branches took 20% less time |
| Direct array operations | Matrix multiplication took 36% less time and the arrays workload took 14% less time |
| Scalar arithmetic, comparisons, and calls in the register engine | Recursive Fibonacci took 74% less time and the mixed-call workload took 38% less time |
| Compact numeric arrays | The arrays workload took 23% less time and allocated 88% fewer bytes. Matrix multiplication allocated 86% fewer bytes and took about 4% longer |

The native struct benchmark (`b06_structs`, one million iterations) showed
the following medians in separate paired comparisons. All measured outputs
matched. The last change reduced struct allocations from five to three per
iteration.

| Native change | Before | After |
|---|---:|---:|
| Store fields in the same allocation | 487.9 ms | 255.4 ms |
| Use fixed-offset reads and a dedicated allocator | 255.1 ms | 243.5 ms |
| Elide dead copies and reuse fresh structs | 244.9 ms | 151.3 ms |

See the [benchmark guide](bench/README.md) for the Go benchmark command.

### rcat vs GNU cat

[`rcat`](examples/rcat.rsc) reimplements core `cat` behavior with binary-safe
streaming. The runner verifies every output against the input bytes, then
rotates through the six RuneScript modes, GNU cat 9.12, and the
[handwritten NASM baseline](examples/rcat.asm). The table shows median
milliseconds for ten runs, including startup and output capture.

Run `go run ./bench/rsbench rcat-asm -x86 -runs 10` on Linux x86-64 with
Node.js, a multilib C toolchain, and NASM.

| Workload (ms) | Bytes | RuneScript VM | JS | ASM x64 | ASM x32 | ASM x64 (with SIMD) | ASM x32 (with SIMD) | GNU cat | Handwritten NASM |
|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| Small cached file | 4096 | 8.755 | 40.160 | 1.053 | 1.041 | 0.944 | 1.027 | 1.314 | 0.787 |
| Large cached file | 16777216 | 140.034 | 548.961 | 19.408 | 19.645 | 16.467 | 21.062 | 5.516 | 9.648 |
| Piped stdin | 4194304 | 49.716 | 194.110 | 10.218 | 11.572 | 10.244 | 11.394 | 2.905 | 3.237 |

### r-utils vs installed Linux commands

The [r-utils suite](examples/r-utils/README.md) contains 33 independent
RuneScript applets. The runner checks their results against the installed
Linux commands. It includes all six RuneScript configurations for `r-cat`,
`r-cmp`, and `r-head`. The remaining applets run in the VM in this suite.

Times are median milliseconds from five measured processes after one
warm-up. Measurements include startup and output capture, and exclude
file setup and compilation.

Run `python3 bench/r-utils/benchmark.py --x86 --runs 5` to reproduce the table.

| Applet | Workload | RuneScript VM | JS | ASM x64 | ASM x32 | ASM x64 (with SIMD) | ASM x32 (with SIMD) | Installed |
|---|---|---:|---:|---:|---:|---:|---:|---:|
| `r-awk` | Select and print two fields | 51.01 | — | — | — | — | — | 3.13 |
| `r-bzip2` | Compress 4,096 records | 24.38 | — | — | — | — | — | 11.11 |
| `r-cat` | Copy 8 MiB to a pipe | 88.82 | 383.29 | 16.46 | 13.34 | 14.74 | 17.67 | 5.69 |
| `r-chmod` | Set octal mode | 12.41 | — | — | — | — | — | 0.97 |
| `r-cmp` | Compare 8 MiB equal files | 125.27 | 658.12 | 21.55 | 19.20 | 13.76 | 15.28 | 5.49 |
| `r-cp` | Copy 8 MiB to a file | 18.37 | — | — | — | — | — | 6.00 |
| `r-cut` | Select comma-separated fields | 73.98 | — | — | — | — | — | 1.72 |
| `r-df` | Report filesystem capacity | 13.14 | — | — | — | — | — | 1.59 |
| `r-diff` | Compare 4,096 lines with one edit | 65.82 | — | — | — | — | — | 1.72 |
| `r-du` | Calculate apparent size of 128 files | 14.03 | — | — | — | — | — | 1.40 |
| `r-file` | Identify ASCII using MIME type | 9.99 | — | — | — | — | — | 7.35 |
| `r-find` | Find matching names in a tree | 12.99 | — | — | — | — | — | 1.49 |
| `r-free` | Report physical and swap totals | 11.49 | — | — | — | — | — | 1.76 |
| `r-grep` | Find fixed-string matches | 47.60 | — | — | — | — | — | 1.80 |
| `r-gzip` | Compress 4,096 records | 13.93 | — | — | — | — | — | 3.40 |
| `r-head` | Take the first 256 lines | 13.94 | 48.26 | 1.42 | 1.59 | 1.22 | 1.64 | 1.30 |
| `r-kill` | Look up signal 15 | 9.99 | — | — | — | — | — | 1.10 |
| `r-ls` | List 128 entries | 13.31 | — | — | — | — | — | 1.41 |
| `r-mv` | Rename a file | 10.65 | — | — | — | — | — | 1.15 |
| `r-ps` | List all current processes | 53.65 | — | — | — | — | — | 16.18 |
| `r-rg` | Find fixed-string matches | 48.65 | — | — | — | — | — | 3.39 |
| `r-rm` | Remove a temporary directory | 11.51 | — | — | — | — | — | 1.05 |
| `r-sed` | Substitute a string globally | 42.73 | — | — | — | — | — | 2.01 |
| `r-sort` | Sort 4,096 records | 38.55 | — | — | — | — | — | 2.57 |
| `r-tail` | Take the final 256 lines | 19.02 | — | — | — | — | — | 1.26 |
| `r-tar` | Create a gzip-compressed tar | 14.49 | — | — | — | — | — | 7.52 |
| `r-uniq` | Count consecutive duplicates | 33.88 | — | — | — | — | — | 1.36 |
| `r-unzip` | Extract a ZIP file | 9.29 | — | — | — | — | — | 2.63 |
| `r-wc` | Count lines, words and bytes | 50.87 | — | — | — | — | — | 1.57 |
| `r-xargs` | Batch 128 NUL-delimited arguments | 19.38 | — | — | — | — | — | 7.81 |
| `r-xz` | Compress 4,096 records | 55.81 | — | — | — | — | — | 43.10 |
| `r-zip` | Create a ZIP file | 12.41 | — | — | — | — | — | 5.90 |
| `r-zstd` | Compress 4,096 records | 16.00 | — | — | — | — | — | 2.90 |

#### Bulk `r-cmp`

The follow-up compares two equal 8 MiB files using the bulk
`io.stream.commonPrefix` and `countByte` implementation. The RuneScript
lanes agreed on ten equal, mismatch, and EOF cases before timing. The CLI
benchmark omits an unused Unix-only record helper so every RuneScript mode
runs the same comparison code. Times are median milliseconds across ten
processes after one warm-up per mode.

| Workload (ms) | RuneScript VM | JS | ASM x64 | ASM x32 | ASM x64 (with SIMD) | ASM x32 (with SIMD) | GNU cmp |
|---|---:|---:|---:|---:|---:|---:|---:|
| Quiet | 116.185 | 643.863 | 20.421 | 20.928 | 14.224 | 15.649 | 5.249 |
| With line tracking | 129.821 | 685.550 | 24.821 | 25.096 | 16.044 | 16.383 | 8.830 |

Run `python3 bench/r-utils/inline-asm.py --runescript ./runescript --x86 --runs 10`
to reproduce the comparison and see the minimum and maximum times.

### Compiler stages

The in-process benchmarks below measure JavaScript generation with source
maps off. Times include IR verification and exclude process startup and
output writes. Values are medians of five runs on Linux x64 with Go 1.27.4 and an
Intel Core Ultra 7 155H.

| Workload | Load + parse (ms) | Check (ms) | Lower (ms) | Verify + emit JS (ms) |
| --- | ---: | ---: | ---: | ---: |
| 2,000 functions, mostly unused | 76.2 | 20.0 | 13.3 | 3.8 |

Source maps remain opt-in with `--source-map`. Verify and emit JS with
maps took 4.4 ms on the same fixture.

```sh
go test ./tests -run '^$' -bench 'BenchmarkCompilerStages' -benchmem -count=5
```

### Multi-page websites

The [static docs fixture](bench/fixtures/runescript-docs/) builds an English docs index
and chapter. Both RuneScript and Astro used the same Markdown and shared
stylesheet, with syntax highlighting disabled and no browser JavaScript.

| Builder | Median build (ms) | HTML + CSS (bytes) | Gzip (bytes) |
| --- | ---: | ---: | ---: |
| RuneScript | 7.1 | 2,212 | 1,171 |
| Astro 7.3.8 | 1,295.3 | 2,028 | 1,124 |

Measured on Linux x64 with Go 1.27.4 and Bun 1.4.5. Three timed
builds per tool include process startup and writes to fresh output
directories. Run `go run ./bench/rsbench web-docs` to reproduce this
[two-page comparison](bench/README.md#static-markdown-benchmark).

The same two-page benchmark can compile SCSS instead of copying CSS.
RuneScript compiles the stylesheet in Go. Astro uses its Sass pipeline.

| Builder with SCSS | Median build (ms) | HTML + CSS (bytes) | Gzip (bytes) |
| --- | ---: | ---: | ---: |
| RuneScript | 7.3 | 2,496 | 1,328 |
| Astro 7.3.8 | 1,342.5 | 2,264 | 1,260 |

Run `go run ./bench/rsbench web-docs -scss -runs 3` to reproduce the
comparison. It keeps syntax highlighting and browser JavaScript disabled.
The [enhanced docs example](examples/static-docs/#optional-syntax-highlighting-and-copy-buttons)
uses the same native styles and adds build-time highlighting and a
chapter-only Alpine module bundled with Bun.

Run `go run ./bench/rsbench web` to build the two-page example and compare
its payload and mount time with hand-written JavaScript. The two-page
payload counts identical runtime and CSS assets once. Mount timings use
a fake DOM and exclude browser layout and paint.

On the two-page sample with Bun 1.4.5, these were the gzipped
JavaScript and CSS totals, excluding HTML.

| Build | First page | Both pages |
| --- | ---: | ---: |
| Hand-written JavaScript and CSS | 399 B | 700 B |
| Standalone RuneScript modules | 12,371 B | 24,746 B |
| RuneScript web build with inline CSS | 12,159 B | 13,281 B |
| RuneScript web build with CSS extraction | 12,267 B | 13,358 B |

Sharing the runtime cut the two-page payload by about 46%. Extracting CSS
reduced the first page's own gzipped JavaScript from 1,117 B to 1,087 B.
The separate stylesheet increased the combined payload by 77 B. Median
mounts took 71 ns for hand-written JavaScript, 212 ns with inline CSS,
and 198 ns with extracted CSS across three runs of 100,000 mounts.

See [`bench/README.md`](bench/README.md) for the methodology, commands
that generate full reports, and instructions for adding a benchmark.

## Examples

[LeetCode examples](examples/leetcode/) includes RuneScript, Python, and
TypeScript solutions for eight problems. The duplicate detection example
uses the built-in [`Set<T>`](docs/guide/sets.md) type.

[`rcat`](examples/rcat.rsc) is a command-line utility written entirely in
RuneScript. Run `runescript run examples/rcat.rsc file.txt` to copy a file
or pipe input into it. It supports `-` for stdin, `-u`, and `--`.

[`examples/`](examples/README.md) has programs for every feature: the
basics, `std:string`, callbacks and lambdas, a prime counter, a
[Brainfuck interpreter](examples/brainfuck.rsc) with 32,768 cells, two
programs the compiler rejects on purpose, and web pages in
[`examples/web/`](examples/web/) (a static page, a counter, a toggle, an
SVG dial, and a multi-file app). There are also a
[multi-page site](examples/multi-page/) and
[desktop and WASM games](examples/native/). The suite checks command-line
output, DOM behavior under Node.js, multi-page build artifacts, and
graphics bindings.

### Start a web app

Use a CLI built from this checkout. Create a counter with a computed
value, scoped CSS and reactive classes, then launch the inspector.

```sh
runescript init web --template minimal counter
cd counter
runescript dev --devtools
```

Click the counter, edit the multiplier in `main.rsc` and save. The updated
module restores the named counter signal and recalculates the result.
Press **Alt+Shift+R** to toggle DevTools. Edit `public/app.css` to update
the stylesheet in place.

After stopping the dev server, run the browser smoke test with Chromium
installed, build into a fresh directory and preview the result.

```sh
runescript test --browser
runescript build --target web --analyze
runescript preview
```

The [web CLI guide](docs/guide/47-web-cli.md) covers all four templates,
browser selection, dependency reports and output sizes. The inspector and
hot replacement code are omitted from production builds.

### Play Snake

[Snake](examples/native/snake.rsc) uses `rune:gfx` to draw the board and
`rune:gui` for the game controls. From the repository root, build it into
a new directory and start a local web server with Python 3.

```sh
go run ./cmd/runescript build --target wasm -o snake-web examples/native/snake.rsc
python3 -m http.server --bind 127.0.0.1 --directory snake-web 8000
```

Open [the game](http://127.0.0.1:8000/) and press **Space** to start.
Steer with the **arrow keys** or **WASD**. Eat apples to grow and avoid your tail.
Cross any edge to reappear on the opposite side. The FPS counter uses
`std:time`. Press **F** to switch between 60 FPS and uncapped rendering. Press **Space** to pause, resume, or play again.

On x86-64 Linux, build a standalone game with Go, a C compiler and the
[desktop graphics dependencies](docs/guide/25-native-graphics.md#desktop).
The [launcher](examples/native/snake_linux.go) embeds the RuneScript source
and runtime. Rebuild after editing `snake.rsc`.

```sh
CGO_ENABLED=1 go build -tags runescript_gfx -o snake-linux-amd64 ./examples/native
./snake-linux-amd64
```

## Documentation

- [Guide](docs/guide/README.md): tour of every feature, with examples (all compiled by the tests)
- [Standard library: std:string](docs/guide/10-std-string.md)
- [Measuring time with `std:time`](docs/guide/27-std-time.md) covers timestamps, elapsed time, and sleep.
- [Embedded builds with `std:boards` and `std:gpio`](docs/guide/54-boards-gpio.md) covers target selection, GPIO, and building the [Pico blink example](examples/boards/pico-blink.rsc).
- [Pico peripheral modules](docs/guide/55-board-peripherals.md) covers UART, SPI, I²C, PWM, and GPIO edge interrupts.
- [Sets: `Set<T>`, membership, and duplicate errors](docs/guide/sets.md)
- [Text and lists: +, $"…", char, Array<T>](docs/guide/16-text-and-arrays.md)
- [Typed nulls, concrete types, and generics](docs/guide/17-typed-nulls.md)
- [Numbers in depth: widths, literals, bits, std:math](docs/guide/18-numbers.md)
- [Structs](docs/guide/19-structs.md)
- [Classes](docs/guide/24-classes.md)
- [Files, input, and output: std:io, std:process, std:fs, std:path](docs/guide/20-files-and-input.md)
- [JSON: std:json](docs/guide/21-json.md)
- [CSV, matrices, and versions: std:csv, std:matrix, std:semver](docs/guide/22-csv-matrix-semver.md)
- [HTTP requests with `std:http`](docs/guide/49-std-http.md)
- [Cryptography with `std:crypto`](docs/guide/50-std-crypto.md)
- [Editors: VS Code, Vim, Neovim, Emacs, and runescript lsp](docs/guide/23-editors.md)
- [Compiling to JavaScript](docs/guide/11-javascript.md)
- [Web pages and DOM API](docs/guide/15-web-pages.md)
- [Typed events](docs/guide/28-browser-events.md) · [Element references](docs/guide/29-element-refs.md) · [Component lifecycle](docs/guide/30-lifecycle.md)
- [Forms and bindings](docs/guide/34-bindings.md) · [Client-side routing](docs/guide/37-routing.md)
- [Computed signals and effects](docs/guide/31-reactivity.md) · [Scheduling](docs/guide/41-scheduling.md)
- [Markdown, URLs and HTML escaping](docs/guide/44-markdown-url.md) · [Runnable example](examples/content.rsc)
- [Styling](docs/guide/46-styling.md) · [Web CLI](docs/guide/47-web-cli.md) · [HMR, DevTools and browser testing](docs/guide/48-browser-tools.md)
- [Android DEX compilation and ART testing](docs/guide/57-android-dex.md) · [Android target design](docs/design/android-dex.md)
- [Native Android apps with `rune:android`](docs/guide/58-rune-android.md) · [Archive operations with `rune:archive`](docs/guide/59-rune-archive.md)
- [Desktop and WASM graphics](docs/guide/25-native-graphics.md)
- [Diagnostics reference](docs/guide/08-diagnostics.md)
- [Coming from ActionScript 3](docs/guide/09-coming-from-actionscript.md)
- [Roadmap](docs/ROADMAP.md)

### Build the documentation site

RuneScript builds its own [documentation site](examples/static-docs/).
The web builder renders the checked-in Markdown with a shared HTML layout
and copies the stylesheet into the output. The generated pages work offline
without a server or browser JavaScript.

With Git and Go 1.25 or newer, start from a fresh checkout.

```sh
git clone https://github.com/AurielSolaris/runescript.git
cd runescript
go run ./cmd/runescript build --target web examples/static-docs
```

Open `examples/static-docs/dist/docs.html` directly in a browser.
For a clean rebuild from the repository root, remove only the generated
output directory first. The builder requires a new destination.

```sh
rm -rf -- examples/static-docs/dist
go run ./cmd/runescript build --target web examples/static-docs
go test ./internal/webbuild -run TestBuildStaticDocs
```

If you edit [docs/](docs/), regenerate the chapter files with Node.js
before rebuilding. The second command checks that the copies match.

```sh
node examples/static-docs/tooling/sync.mjs
node examples/static-docs/tooling/sync.mjs --check
```

See the [site README](examples/static-docs/README.md) for the optional
build with syntax highlighting and copy buttons.

## Repository layout

```text
cmd/runescript/        CLI commands and version reporting
cmd/runescript-wasm/   Run-only browser WebAssembly entry point
internal/
  srcenc/              Source encoding detection and UTF-8 conversion
  lexer/               Tokens and source positions
  parser/              RuneScript and template parser
  ast/                 Syntax tree
  loader/              Package and file imports
  checker/             Name resolution, static types, module metadata, warnings
  types/               Semantic types
  ir/                  Typed IR, lowering, verification, and shared traversal
  driver/              Source loading, checking, and Go VM execution
  runtime/             Go closure engine, register VM, and reference evaluator
  asmgen/              x86 and x86-64 NASM backends, native runtime, and linking
  jsbuild/             Source-to-JavaScript build orchestration
  jsgen/               JS emission, reachability, runtime linking, source maps, and CSS
  jshost/              Host-neutral JavaScript adapters
  webbuild/            Multi-page HTML and asset assembly
  wasmbuild/           Go and raylib WebAssembly bundle assembly
  dom/                 HTML and SVG metadata for template checks
  devserver/           Local HTTP server and browser live-reload client
  watch/               File polling for dev and run --watch
  lsp/                 Language server
  conv/                Checked conversions and number formatting
  fmath/               Floating-point math shared by the Go and JS targets
  diagnostics/         Error and warning codes, positions, and formatting
  term/                Terminal detection and color support
libc/                  Embedded memory, decimal and platform I/O helpers
stdlib/                Go-native standard library, graphics, and widgets
examples/              CLI programs, web templates, multi-page site, and games
editors/               VS Code, Vim and Neovim, and Emacs integrations
tests/                 End-to-end and documentation tests with testdata fixtures
bench/                 rsbench runner, TypeScript suite, profiling, and web benchmark
docs/                  Language guide and roadmap
localization/          Bengali and Hebrew README and guide translations
assets/                RuneScript SVGs and generated PNGs
scripts/               Logo rendering and translation status
install.sh, install.ps1  Per-user installers
```

The browser runner uses the same [execution driver](internal/driver/)
as the CLI. The JS reachability and NASM struct analyses share the
[IR walker](internal/ir/walk.go).

## Translations

English is the original: this README and [`docs/`](docs/) are the source of
truth. Translations live in [`localization/`](localization/README.md), one
folder per language:

| Language | Folder | Covers |
|---|---|---|
| বাংলা (Bengali) | [`localization/bn/`](localization/bn/README.md) | README and the guide |
| עברית (Hebrew) | [`localization/heb/`](localization/heb/README.md) | README and the guide |

The Bengali and Hebrew translations are maintained with AI and checked by
hand by the author. **Help is appreciated:** corrections from native
speakers, and new languages, are very welcome. See
[localization/README.md](localization/README.md) for how translations are
organised and kept in step with the English docs.

## Logo

`assets/runescript.svg` (README) and `assets/runescript-icon.svg` (small
icons) are the hand-written source files. The PNGs are generated from
them:

```sh
scripts/render-logo.sh     # needs Microsoft Edge or Chrome; override with BROWSER=...
```

## License

RuneScript is released under the [MIT License](LICENSE).
