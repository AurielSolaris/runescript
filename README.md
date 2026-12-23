<p align="center">
  <img src="assets/runescript.png" alt="RuneScript logo: a rune-styled snowflake with lightning accents" width="160">
</p>

<h1 align="center">RuneScript</h1>

<p align="center">A statically typed, general-purpose language inspired by ActionScript, implemented in Go.</p>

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
| Browser graphics | `build --target wasm` bundles the Go VM with Raylib's WebAssembly backend. |

The native compiler embeds [Rune libc](libc/README.md), whose C library
adapters cover Linux, Windows, and BSD. Desktop and WebAssembly graphics
provide `rune.gfx` drawing and input plus `rune.gui` widgets. Linux NASM
builds use system Raylib for the supported window, drawing, and input
primitives. [Native compilation](docs/guide/26-native-compilation.md) ·
[Graphics](docs/guide/25-native-graphics.md)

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

### Experimental Linux x86 and x86-64 backends

`--target asm` emits NASM source. `--target native` assembles and links it
with NASM and a glibc-targeting C compiler. The default remains x86-64.

```sh
runescript build --target native --arch x86 -o rcat32 examples/rcat.rsc
runescript build --target native --arch x86-64 -o rcat64 examples/rcat.rsc
runescript build --target asm --arch x86 -o rcat32.asm examples/rcat.rsc
```

| `--arch` | Output and requirements |
|---|---|
| `x86` | ELF32, i686 with SSE2, 32-bit headers and libraries, ELF32 execution support |
| `x86-64` | Baseline ELF64 |
| `x86-64-v2`, `x86-64-v3`, `x86-64-v4` | ELF64 with the selected minimum CPU features for the C runtime and Rune libc |
| `native` | Tune the C runtime for the build CPU |

Choose a profile the destination CPU supports. The 64-bit profiles share
one NASM emitter. Rune libc uses bounded packed byte comparisons and
searches, checked decimal parsing and platform I/O. It retains system
fallbacks for larger buffers. The compiler embeds the runtime sources.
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
- a check that generated JavaScript uses nothing newer than ES2015 plus
  `BigInt`, `??`, and modules;
- tests for the dev server, the file watcher, and `run --watch`;
- a check that every program in the documentation compiles, and that the
  translations keep every code block of the English pages.

## Benchmarks

### Object and interface dispatch

Median time for 100,000 calls on Linux x86-64 with an Intel Core Ultra 7 155H.
The benchmark rotates direct class calls, virtual calls through a base reference,
and calls through a concrete interface reference. Each lane verifies the same
checksum over 12 measured batches after two warm-ups.

| Runtime | Direct | Base reference | Interface reference |
|---|---:|---:|---:|
| RuneScript VM | 91.715 ms | 110.701 ms | 112.639 ms |
| RuneScript → JavaScript, Node 26.15.0 | 3.860 ms | 3.950 ms | 3.979 ms |

Run `python3 bench/dispatch/compare.py` to reproduce these measurements.
The [BFS benchmark](bench/bfs/README.md) compares RuneScript's JavaScript and
x86-64 NASM targets with Python and TypeScript on the same maze.

### HTTP and cryptography

Median microseconds per operation on Linux x86-64 with an Intel Core Ultra 7
155H, Python 3.14.10, and Node.js 26.15.0. Each runtime verified the expected
results across 12 measured batches per workload. HTTP used persistent
connections over loopback. Timing began after process startup and fixture setup.

| Workload | RuneScript VM | Register VM | Python | TypeScript / Node.js |
|---|---:|---:|---:|---:|
| HTTP GET text, 1 KiB | 103.00 | 99.17 | 81.14 | 95.20 |
| HTTP GET text, 64 KiB | 267.20 | 276.94 | 106.38 | 136.38 |
| HTTP GET bytes, 64 KiB | 766.13 | 726.53 | 94.16 | 133.11 |
| HTTP POST bytes, 1 KiB | 139.87 | 135.53 | 103.98 | 112.87 |
| Random bytes, 32 B | 1.18 | 1.06 | 0.19 | 1.13 |
| SHA-256, 64 KiB | 139.21 | 151.92 | 37.83 | 41.39 |
| HMAC-SHA-256, 1 KiB | 5.14 | 5.14 | 2.34 | 3.15 |
| AES-GCM seal, 1 KiB | 11.38 | 11.51 | 1.16 | 6.13 |

A 64 KiB GET took about 2.9× as long through `http.body()` as through
`http.text()` on the default VM. The binary path materializes the response
as an `Array<uint8>`. See the [full results and reproduction steps](bench/host-stdlib/README.md).

In a [separate comparison with the NASM backend](bench/host-stdlib/README.md#native-crypto-results),
native `std:crypto` took 34.33 µs to hash 64 KiB with SHA-256, compared with
109.81 µs on the default VM. Opening a 1 KiB AES-GCM ciphertext took 1.82 µs
with NASM and 12.58 µs on the default VM.

### LeetCode examples across three languages

The [LeetCode benchmark](examples/leetcode/README.md) compares eight examples
in the RuneScript VM, Python, and TypeScript compiled to JavaScript for Node.
The table reports median elapsed time per process, including startup.
All eight examples produced matching output. See the linked benchmark for
tool versions, algorithm differences, and reproduction steps.

| Example | RuneScript VM (ms) | Python (ms) | TypeScript/Node (ms) | Output |
|---|---:|---:|---:|---|
| add-binary | 9.435 | 16.075 | 36.031 | match |
| add-numbers | 8.615 | 14.121 | 34.131 | match |
| contains-duplicate-set | 7.900 | 14.818 | 31.799 | match |
| contains-duplicate | 8.294 | 14.004 | 30.296 | match |
| count-valid-selections | 8.797 | 12.115 | 28.366 | match |
| my-atoi | 8.817 | 15.461 | 36.963 | match |
| pow | 8.582 | 14.121 | 34.078 | match |
| three-sum-closest | 8.211 | 13.587 | 30.838 | match |

<h3>Recursive Fibonacci at n = 24</h3>

<p>All 12 configurations returned <strong>46,368</strong> for <code>fibonacci(24)</code>.
The function returns immediately for <code>n &lt; 2</code> and makes two recursive calls otherwise.
RuneScript uses an <code>int64</code> result to accommodate Fibonacci numbers through 47.
Generated JavaScript represents that result with <code>BigInt</code>.</p>

<table>
  <thead>
    <tr><th>Language or target</th><th align="right">Mean per call (ms)</th><th align="right">Timed calls</th></tr>
  </thead>
  <tbody>
    <tr><td>C++</td><td align="right">0.064</td><td align="right">31,330</td></tr>
    <tr><td>C</td><td align="right">0.069</td><td align="right">28,948</td></tr>
    <tr><td>Java</td><td align="right">0.169</td><td align="right">11,851</td></tr>
    <tr><td>JavaScript · Bun</td><td align="right">0.273</td><td align="right">7,332</td></tr>
    <tr><td>JavaScript · Node</td><td align="right">0.440</td><td align="right">4,544</td></tr>
    <tr><td><strong>RS-ASM</strong></td><td align="right">0.593</td><td align="right">3,374</td></tr>
    <tr><td>PHP</td><td align="right">2.233</td><td align="right">896</td></tr>
    <tr><td><strong>RS-JS · Node</strong></td><td align="right">3.321</td><td align="right">603</td></tr>
    <tr><td>Python</td><td align="right">4.570</td><td align="right">438</td></tr>
    <tr><td><strong>RS-JS · Bun</strong></td><td align="right">4.908</td><td align="right">408</td></tr>
    <tr><td><strong>RS-VM · Register</strong></td><td align="right">52.157</td><td align="right">39</td></tr>
    <tr><td><strong>RS-VM · Closure</strong></td><td align="right">81.027</td><td align="right">25</td></tr>
  </tbody>
</table>

<p>Each process ran a one-second warmup and a two-second measurement phase on
Linux x86-64 with an Intel Core Ultra 7 155H. Each timed call completes before the runner checks the budget.</p>

<p>Both this comparison and the A02 small benchmark below use <code>n = 24</code>.
This table measures the function alone. A02 includes process startup and uses a 32-bit result.</p>

| All languages · 4,000× slower than real time | RuneScript targets · 500× slower than real time |
|:---:|:---:|
| [![Fibonacci(24) across 12 configurations](bench/fibonacci/All-Languages.webp)](bench/fibonacci/All-Languages.mp4) | [![Fibonacci(24) across five RuneScript configurations](bench/fibonacci/RuneScript.webp)](bench/fibonacci/RuneScript.mp4) |
| [Watch all languages (MP4)](bench/fibonacci/All-Languages.mp4) | [Watch RuneScript targets (MP4)](bench/fibonacci/RuneScript.mp4) |

<p>One crossing represents the mean time per call. Both videos are 1920 × 1080 at 30 fps.
See the <a href="bench/fibonacci/README.md">benchmark instructions</a>,
<a href="bench/fibonacci/main.rsc">RuneScript source</a> and
<a href="docs/guide/27-std-time.md">timing guide</a>.</p>

<h3>Levenshtein distance</h3>

<p>Each implementation computes the edit distance for all 2,556 unique pairs of 72 ASCII words.
All returned the same sum of <strong>554,324</strong>. The timer covers <code>distances()</code> only.
File loading, startup, warmup and summation happen outside the measured interval.</p>

<table>
  <thead>
    <tr><th>Language or target</th><th align="right">Time (ms)</th></tr>
  </thead>
  <tbody>
    <tr><td>C++</td><td align="right">47.3</td></tr>
    <tr><td>C</td><td align="right">61.6</td></tr>
    <tr><td>Java</td><td align="right">120.7</td></tr>
    <tr><td>JavaScript · Bun</td><td align="right">174.9</td></tr>
    <tr><td>JavaScript · Node</td><td align="right">327.0</td></tr>
    <tr><td><strong>RS-ASM</strong></td><td align="right"><strong>357.9</strong></td></tr>
    <tr><td>PHP</td><td align="right">2,706.4</td></tr>
    <tr><td><strong>RS-JS · Node</strong></td><td align="right"><strong>4,937.2</strong></td></tr>
    <tr><td><strong>RS-JS · Bun</strong></td><td align="right"><strong>5,450.5</strong></td></tr>
    <tr><td>Python</td><td align="right">6,728.5</td></tr>
    <tr><td><strong>RS-VM · Closure</strong></td><td align="right"><strong>32,368.5</strong></td></tr>
    <tr><td><strong>RS-VM · Register</strong></td><td align="right"><strong>34,466.1</strong></td></tr>
  </tbody>
</table>

<p>Lower times are faster. Each process ran one warmup and one measured call on Linux x86-64
with an Intel Core Ultra 7 155H. RS-ASM shows the median of three processes.
The other entries show one measurement each. Register mode can fall back to the closure engine.</p>

| All languages · 5× slower than real time | RuneScript targets · real time |
|:---:|:---:|
| [![Levenshtein distance across 12 configurations](bench/levenshtein/All-Languages.webp)](bench/levenshtein/All-Languages.mp4) | [![Levenshtein distance across five RuneScript configurations](bench/levenshtein/RuneScript.webp)](bench/levenshtein/RuneScript.mp4) |
| [Watch all languages (MP4)](bench/levenshtein/All-Languages.mp4) | [Watch RuneScript targets (MP4)](bench/levenshtein/RuneScript.mp4) |

<p>Each crossing represents one timed call. Both videos are 1920 × 1080 at 30 fps.
See the <a href="bench/levenshtein/README.md">methodology and reproduction steps</a>,
<a href="bench/levenshtein/main.rsc">RuneScript source</a> and
<a href="https://benjdd.com/languages3/">original visualization</a>.</p>

<h3>RuneScript and TypeScript</h3>

[`bench/`](bench/README.md) compares RuneScript with **TypeScript 1.0 RC**
(npm `typescript@0.9.7`, installed locally by `npm install` in `bench/`).
The suite compares the Go CLI (RS-VM), generated JavaScript (RS-JS),
compiled NASM executables (RS-ASM), and equivalent TypeScript (TS).
The JavaScript and TypeScript cases run on Node.js. Every benchmark is a self-contained
directory. Run a category with `go run ./bench/rsbench run`, `size`,
`compile`, or `diag`, and check correctness with `go run ./bench/rsbench
verify`.

The runtime suite before JS reachability pruning used Linux x86-64 with GNU libc, Go 1.27.4,
Node.js 26.15.0, and TypeScript 0.9.7.0. Results are medians of five measured
runs on small inputs after one warm-up per case, with execution order
randomized using seed 42. All 84 benchmark cases passed their output checks.
Timings include process startup and exclude compilation. The empty program
shows startup cost.

| Workload (ms) | RS-VM | RS-JS | TS | RS-ASM |
|---|---:|---:|---:|---:|
| Empty program | 7.3 | 43.6 | 43.3 | 1.1 |
| Iterative Fibonacci | 297.8 | 147.5 | 51.2 | 11.4 |
| Recursive Fibonacci (n = 24) | 57.3 | 47.7 | 43.2 | 2.3 |
| Prime sieve | 150.3 | 70.9 | 51.3 | 7.2 |
| Binary search | 766.3 | 254.9 | 86.1 | 48.9 |
| Merge sort | 702.6 | 156.5 | 76.6 | 46.1 |
| Quicksort | 407.0 | 117.3 | 58.8 | 27.1 |
| Matrix multiply | 168.6 | 83.8 | 47.3 | 8.7 |
| Three-body simulation | 1275.4 | 168.4 | 51.4 | 48.5 |
| Mandelbrot set | 448.7 | 71.2 | 52.7 | 15.5 |
| Integer addition | 270.9 | 53.8 | 46.8 | 6.2 |
| Integer division and remainder | 424.1 | 337.8 | 46.8 | 16.7 |
| Integer multiplication | 294.8 | 152.3 | 51.9 | 12.9 |
| Loops | 109.2 | 76.5 | 48.3 | 2.6 |
| Branches | 310.3 | 157.7 | 61.8 | 15.0 |
| Function calls | 429.6 | 120.1 | 49.3 | 12.0 |
| Arrays | 191.3 | 102.3 | 54.4 | 9.3 |
| Structs | 431.7 | 111.4 | 55.0 | 35.5 |
| Strings | 47.5 | 58.6 | 43.5 | 8.6 |
| Throw and catch | 120.2 | 87.1 | 108.6 | 17.4 |
| JSON | 23.9 | 89.6 | 47.2 | 28.3 |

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

[`rcat`](examples/rcat.rsc) reimplements core `cat` behavior in RuneScript
with binary-safe streaming. Run `go run ./bench/rsbench rcat` to reproduce
the comparison. The runner verifies each output against the original bytes
before timing either program.

| Workload | RuneScript VM (ms) | GNU cat 9.12 (ms) | Compiled rcat-asm (ms) | Handwritten NASM (ms) |
|---|---:|---:|---:|---:|
| 4 KiB cached file | 5.608 | 1.028 | 0.836 | 0.754 |
| 16 MiB cached file | 679.457 | 4.856 | 9.211 | 7.835 |
| 4 MiB piped stdin | 263.582 | 2.926 | 5.359 | 3.200 |

Medians of ten runs on Linux x64, including startup and draining the stdout
pipe. All executables were built before timing.

Run `go run ./bench/rsbench rcat-asm` to include the native executable
compiled from `rcat.rsc` and the independent [handwritten NASM baseline](examples/rcat.asm).
This comparison requires Linux x86-64, NASM, and a GNU libc toolchain.

### r-utils vs installed Linux commands

The [r-utils suite](examples/r-utils/README.md) provides 33 independent
RuneScript CLI applets for files, text, processes, and archives. Each command
has its own `.rsc` entry point and `--help`. `r-cat`, `r-cmp`, and `r-head`
also build as native executables with the RuneScript ASM backend.

List the applets with `examples/r-utils/r-utils --list` and run the benchmark
with `python3 bench/r-utils/benchmark.py --runs 5`.

The benchmark checks results against the installed Linux commands. It
reports medians of five runs on Arch Linux x86-64 with an Intel Core Ultra 7
155H. Timings include process startup and output capture. File setup,
native compilation, and result verification happen outside the timed runs.

| Applet | Workload | VM (ms) | ASM (ms) | Installed (ms) |
| --- | --- | ---: | ---: | ---: |
| `r-awk` | Select and print two fields | 46.53 | — | 2.88 |
| `r-bzip2` | Compress 4,096 records | 20.61 | — | 8.49 |
| `r-cat` | Copy 8 MiB to a pipe | 79.18 | 10.48 | 4.55 |
| `r-chmod` | Set octal mode | 12.25 | — | 1.09 |
| `r-cmp` | Compare 8 MiB equal files | 6217.54 | 72.48 | 5.68 |
| `r-cp` | Copy 8 MiB to a file | 16.16 | — | 4.60 |
| `r-cut` | Select comma-separated fields | 66.60 | — | 1.90 |
| `r-df` | Report filesystem capacity | 13.25 | — | 1.23 |
| `r-diff` | Compare 4,096 lines with one edit | 59.06 | — | 1.71 |
| `r-du` | Calculate apparent size of 128 files | 13.81 | — | 1.27 |
| `r-file` | Identify ASCII using MIME type | 9.96 | — | 7.20 |
| `r-find` | Find matching names in a tree | 13.32 | — | 1.51 |
| `r-free` | Report physical and swap totals | 10.33 | — | 1.80 |
| `r-grep` | Find fixed-string matches | 45.88 | — | 1.77 |
| `r-gzip` | Compress 4,096 records | 12.94 | — | 3.08 |
| `r-head` | Take the first 256 lines | 14.46 | 1.25 | 1.13 |
| `r-kill` | Look up signal 15 | 9.59 | — | 1.15 |
| `r-ls` | List 128 entries | 14.62 | — | 1.54 |
| `r-mv` | Rename a file | 9.53 | — | 1.16 |
| `r-ps` | List all current processes | 12.79 | — | 3.16 |
| `r-rg` | Find fixed-string matches | 50.67 | — | 3.94 |
| `r-rm` | Remove a temporary directory | 11.08 | — | 0.99 |
| `r-sed` | Substitute a string globally | 44.81 | — | 2.37 |
| `r-sort` | Sort 4,096 records | 42.95 | — | 2.51 |
| `r-tail` | Take the final 256 lines | 19.62 | — | 1.21 |
| `r-tar` | Create a gzip-compressed tar | 15.16 | — | 7.66 |
| `r-uniq` | Count consecutive duplicates | 35.23 | — | 1.25 |
| `r-unzip` | Extract a ZIP file | 10.36 | — | 2.71 |
| `r-wc` | Count lines, words and bytes | 53.80 | — | 1.79 |
| `r-xargs` | Batch 128 NUL-delimited arguments | 19.23 | — | 8.31 |
| `r-xz` | Compress 4,096 records | 46.20 | — | 37.13 |
| `r-zip` | Create a ZIP file | 13.98 | — | 5.70 |
| `r-zstd` | Compress 4,096 records | 14.09 | — | 2.63 |

The three ASM builds ran faster than the VM on these workloads. The installed tools were still faster. The largest gap was the byte-by-byte comparison in `r-cmp`.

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

[Snake](examples/native/snake.rsc) uses `rune.gfx` to draw the board and
`rune.gui` for the game controls. From the repository root, build it into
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
