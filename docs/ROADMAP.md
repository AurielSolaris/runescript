# RuneScript Roadmap

Milestones are small and independently testable. A feature counts as done
only when tests show it working (`go test ./...`).

The CLI reports `1.0.0-dev`. See the [1.0.0 release targets](#v100-release-targets)
for the current checklist. The earlier milestones below record the project's
development history.
For language behavior and runnable examples, see the [guide](guide/README.md).

## v0.1: Core language ✅

Scope set by the owner: keep it very simple. Variables and assignment,
conditionals, loops, and basic functions.

- [x] Project layout: `cmd/`, `internal/{lexer,parser,ast,checker,types,runtime,diagnostics,driver}`, `tests/`
- [x] Lexer with source positions; comments; decimal integer, string, and bool literals
- [x] Diagnostics with code, `line:col`, source excerpt, caret, and help text
- [x] `package a.b;` declaration
- [x] Top-level functions: `[visibility] Type name(Type p, …) { … }`, calls in any order, recursion
- [x] Types `int`/`sint`, `uint`, `bool`, `string`, `void`
- [x] Variable declarations with initializers, `=`, `+= -= *= /= %=`, `++`/`--`
- [x] Arithmetic, comparison, and logical operators with C-style precedence; short-circuit `&&`/`||`
- [x] `if`/`else if`/`else`, `while`, `for`, `break`, `continue`, `return`
- [x] Static checking: undefined names, arity, assignability, definite return, block scoping
- [x] Signed → unsigned assignment rejected at compile time (`ASX-TYPE-004`), along with negative constants → `uint` and mixed signedness
- [x] Exact integer arithmetic; overflow and division by zero are located runtime errors (never silent wraparound)
- [x] `trace(...)`
- [x] Tree-walking interpreter; `main()` result becomes the exit code
- [x] CLI: `runescript run|check|version` (`build` added in v0.2)
- [x] Examples (`examples/`), with golden-output tests
- [x] Logo: `assets/runescript.svg` and an icon variant, rasterized to PNG via headless Edge (`scripts/render-logo.sh`)
- [x] User guide and roadmap

## v0.2: Standard library and functions

### Standard library, part 1 ✅
- [x] `use "std:<name>";` declarations and qualified calls (`string.toUpper(s)`)
- [x] Native-package registry in `stdlib/`: Go-implemented functions with checked RuneScript signatures
- [x] `std:string`: all 25 functions from Go's `strings` package expressible with
  `string`/`int`/`bool`, camelCase names, byte offsets (now 43, with `char`,
  callbacks, and arrays)
- [x] Docs (`docs/guide/10-std-string.md`) and an example (`examples/strings.rsc`)

### Functions ✅
- [x] Required access modifier on every function: `public|private|protected <type> <name>(…)`
- [x] Prototypes (forward declarations), with signature checking
- [x] Nested functions, including recursion and mutual recursion through prototypes
- [x] Function types `int(int, int)`, function values, callbacks, functions returning functions
- [x] Lambdas `(int a) => a + 1` and `(int a) => { … }`
- [x] Function boundaries: no capture of enclosing variables
- [x] Docs (guide chapter 6) and an example (`examples/callbacks.rsc`)
- [x] Enforce `private` (file) and `protected` (package) once multi-file programs exist (done in v0.3)

### Tests and examples ✅
- [x] Fuzz tests for the parser/checker and the interpreter (no crashes on arbitrary input)
- [x] Golden error programs for functions and `use`; runtime-error golden programs with expected partial output
- [x] Diagnostics are reported in source order
- [x] Examples: `callbacks.rsc`, `primes.rsc`, `strings.rsc`, `boundary_error.rsc`, plus `examples/README.md`

### Settle v0.1 provisional rules ✅ (owner decisions, 2026-10-17)
- [x] Final source file extension: `.rsc` (`.rs` was Rust's)
- [x] Final diagnostic prefix: `ASX` stays
- [x] Integer widening model: intermediate results widen, variables keep their type (option A, done in v0.5); `uint` stays 32 bits
- [x] Explicit checked conversion syntax: C-style `(T) x` (v0.3)
- [x] Unsigned → signed and mixed signedness: always an explicit, checked conversion; mixed arithmetic stays an error
- [x] Entry point: exactly `protected int main()` (`ASX-ENTRY-002` otherwise); arguments come from `std:process`
- [x] Relaxed: `T x;` initially took the zero value (superseded by typed nulls); shadowing is allowed in nested blocks, with `ASX-WARN-009`. Kept: read-only parameters, mandatory braces

### JavaScript target ✅
- [x] Typed IR (`internal/ir`) lowered from the checked AST, with an independent verifier
- [x] `internal/jsgen`: ES module output with checked integer arithmetic, call-depth limit, and located runtime errors
- [x] `std:string` in JavaScript with UTF-8 byte offsets and Go-derived Unicode tables
- [x] `runescript build [--target js] [-o out.js]`; modules run with `node` or `import { run }`
- [x] Differential tests (interpreter vs. Node.js) for every example and runtime program, and randomized `std:string` conformance
- [x] Measure generated-code performance with the [benchmark suite](../bench/README.md)
- [x] Emit reachable code and select the JavaScript runtime helpers it uses

### Warnings ✅ (requested by the owner, 2026-10-16)
- [x] Warning severity in diagnostics (`warning ASX-WARN-…`), reported only for programs without errors
- [x] `-Werror` and `--allow <codes>` on `run`, `check`, and `build`
- [x] Unused locals and parameters (`ASX-WARN-001`/`002`), unused `use` (`003`), unreachable code (`004`), discarded results (`005`)
- [x] Docs (guide chapter 8, in all translations) and tests

### JavaScript target, part 2 (owner decisions, 2026-10-16)
- [x] Generated code limited to ES2015 plus `BigInt`, `??`, and ES modules (`import.meta` included); `tests/jslevel_test.go` lints every generated program and the runtime (removed `??=` and BigInt `**`)
- [x] No `process` dependence beyond running the module directly: `process` is only used under `import.meta.main`
- [x] `extern "<module>" Type name(Type p, …);` declarations for JavaScript functions (no `use "js:…"`, owner decision)
- [x] Host-neutral `rune:fs` (readFile, writeFile, appendFile, exists, remove) mapped to `node:fs`; `node:`/`bun:`/`deno:` modules allowed with `ASX-WARN-006`
- [x] Boundary checks on every result (scalars and errors; float32 rounded): `ASX-RUN-007` `TypeError`; JavaScript exceptions are `ASX-RUN-008` `Error`; error values cross as the exported `RSError` class
- [x] The interpreter rejects programs with externs (`ASX-TARGET-002`); Node.js tests in `tests/testdata/extern`
- [x] Arguments and environment: `std:process` on both targets instead of a JavaScript-only `rune:process` (2026-10-17)
- [x] Class and interface instances round-trip through checked JavaScript views
- [ ] Arrays and callbacks across the boundary
- [x] Source maps: `runescript build --source-map` writes `<out>.map` (statements and functions mapped, sources included); `runescript dev` inlines one (2026-11-01)

### DOM interop (owner decisions, 2026-10-16; started)
- [x] Internal list of HTML4 and HTML5 elements (`internal/dom`): void and obsolete elements with hints, typed attributes per element (string, url, bool, int, uint, float, keywords, id references, tokens, events), global attributes and event handlers, `data-*`/`aria-*`, and obsolete HTML4 presentational attributes; cross-checked against independent element lists
- [x] SVG 1.1 and SVG 2 elements in their own namespace (case-sensitive names; SVG 1.1 elements SVG 2 removed are obsolete with hints), typed attributes including lengths, presentation attributes with CSS-wide keywords, `href` with obsolete `xlink:href`
- [x] Declarative, component-based UI like React's, but without JSX and without a virtual DOM: state changes update the affected DOM nodes directly
- [x] Templates in `.rsc` files, in the style of Vue/Svelte components and Laravel Blade: `$if`/`$elseif`/`$else`/`$endif`, `{{ }}` interpolation that escapes HTML by default; `Element` is a type imported with `use "rune:dom";` (2026-10-16)
- [x] `$foreach (T x in a) … $endforeach`, header checked like `for each`; the list is rebuilt when a rune its array expression read changes (2026-11-01)
- [x] Keyed `$foreach` updates preserve unchanged rows and their state
- [x] Reactivity through explicit SolidJS-style signals, called runes: `Signal<int> count = signal(0);`, read `count()` or `count.get()`, written `count.set(n)`; setting one updates only the DOM nodes that read it; nested functions and lambdas may use the runes around them
- [x] Elements: HTML4 (obsolete ones warn), HTML5, and SVG; attributes typed per element, checked for static values and `{{ }}` types; bound keyword and URL values checked at run time
- [x] Mounting without a router: `use "./App.rsc";` then `dom.renderApp(app.App, "#app");` renders one component into the element the selector names; any CSS selector works, with a warning unless it is an id selector
- [x] Templates switch to SVG inside `<svg>` (and back to HTML inside `foreignObject`)
- [x] Tests: lexer, parser, checker, and fake-DOM runs on Node.js of test programs and every web example; counter and SVG checked in Edge
- [x] Docs: guide chapter 15 (and translations), diagnostics, web examples
- [x] [Typed event handlers](guide/28-browser-events.md), [element references](guide/29-element-refs.md), [mount and destroy hooks](guide/30-lifecycle.md) and [two-way input bindings](guide/34-bindings.md)
- [x] [Basic routing](guide/37-routing.md) with hash, history and page modes, parameters, query values and a fallback component
- [x] [Computed signals, effects and batching](guide/31-reactivity.md), [owned timers and frames](guide/41-scheduling.md) and [reactive styles](guide/46-styling.md)
- [x] Component tags with typed properties
- [x] A built-in `Signal<T>` for scalar `T` (general generics still open); callbacks stay inside RuneScript, so no JavaScript callbacks were needed

### Live reload (owner request, 2026-10-16)
- [x] `runescript dev`: serves the entry file's folder on 127.0.0.1 (port 5173, or the next free one), compiles in memory, rebuilds when a program file changes, reloads the browser over Server-Sent Events, and shows compile errors in an overlay; the user's `index.html` or a generated page
- [x] `runescript run --watch`: runs a command-line program again whenever one of its files changes
- [x] Polling file watcher (`internal/watch`), standard library only; tests for the server, the watcher, and watch mode, and a check in Edge of reload and the overlay
- [x] [Hot updates and DevTools](guide/48-browser-tools.md) with compatible signal restoration and stylesheet swapping
- [x] [Web CLI](guide/47-web-cli.md) with project starters, browser smoke tests, production preview and per-page runtime reports

### Bundled JavaScript runtime (planned, not started)
- [ ] A small ES2015-compatible JavaScript engine shipped with RuneScript, so compiled programs run without Node.js or Bun. It supports the extras above (`BigInt`, `??`, modules)
- [ ] Conformance: its output is compared against Node.js (ES2022), the reference host

## v0.3: `use` for packages and files ✅

Syntax decided by the owner: `use "<package_name>";` and `use "<file_path>";`,
with paths relative to the current working directory. (`std:` works since v0.2.)

- [x] Decisions: a path contains `/`; a package is the `.rsm` files of its
  directory; qualifier = last segment or `as` alias; a file use binds the
  file's package; cycles are errors; exactly one `main`, in any file; file
  extensions are a convention (any extension works when named directly)
- [x] `internal/loader`: load and parse every used file once; detect cycles
- [x] Checker: package scopes, per-file private scopes, qualified calls,
  `public`/`protected`/`private` enforced (`ASX-NAME-011`)
- [x] Diagnostics and runtime errors name the file; the JavaScript target
  bundles every file into one module
- [x] Tests: `tests/testdata/multi` (missing files, cycles, mismatched
  packages, clashes, visibility, duplicates, bad names, a runtime error in
  a used file, running from a different working directory), all also run on
  Node.js
- [x] Qualified function values (`geom.area` without a call), 2026-10-16

### Floats, conversions, and errors ✅ (requested by the owner during v0.3)
- [x] `float` (float32 by default, widening exactly, per CLAUDE.md §4.4),
  `float32`, `float64`; literals `64.3`, `1e10`; IEEE 754 (`NaN`,
  `Infinity`, `isNaN`, `isFinite`), as in ActionScript 3
- [x] Float formatting as in ActionScript 3, identical on both targets
  (`internal/conv`, tested against Node.js on random values)
- [x] Checked conversions `(T) x` between numbers, strings, and bools;
  compile-time checks for constants
- [x] `Error`, `RangeError`, `TypeError`, `ArgumentError`; `new`, fields
  `message`/`name`/`errorID`
- [x] `throw`, `try`/`catch`/`finally`, untyped `catch (e)`; `return`,
  `break`, and `continue` in `finally` as in AS3; runtime errors are
  catchable (except the call-depth limit)
- [x] Interpreter and JavaScript target behave identically (differential
  tests), and error unwinding stays linear in the call depth
- [x] `std:math` (2026-10-17)

### Installation and source text ✅
- [x] `install.sh` (Linux, macOS) and `install.ps1` (Windows): check Go
  (found, ≥ 1.25, working), build the CLI, install it per user, add it to
  PATH and set `RUNESCRIPT_HOME`, verify with a test program; uninstall;
  tested in scratch locations
- [x] `runescript version` reports the commit or module version and the Go
  toolchain
- [x] Source encodings: UTF-16/UTF-32 (and a UTF-8 byte-order mark) are
  converted; other non-UTF-8 files are rejected (`ASX-LEX-007`) on every
  target
- [ ] `runescript` flag to resolve uses from a directory other than the
  working directory, if wanted (optional; moved to Later)

## v0.4: Strings, output, and the system ✅

- [x] String concatenation `+` (strings only) and interpolation `$"…{x}…"` (2026-10-16)
- [x] `string.len`, `string.slice`, `string.runeCount` in bytes; `char` as a Unicode scalar with `'a'` literals (2026-10-16)
- [x] `std:string` functions that take `char` and callbacks: `containsRune`, `indexRune`, `indexFunc`, `trimFunc`, `map`, … (2026-10-16)
- [x] Escape sequences: `\u{...}` Unicode escapes and `\0` (2026-10-17)
- [x] Colored diagnostics: errors red, warnings yellow, `--color=auto|always|never`, `NO_COLOR` (2026-10-17)
- [x] `std:io`: `print` without a newline, `error`/`warn` lines on standard error (red/yellow on a terminal), standard input by line, byte, or all at once (2026-10-17)
- [x] `std:process`: `args`, `env`, `hasEnv`, `cwd`, `platform`; `runescript run prog.rsc args…` and `node prog.js args…` (2026-10-17)
- [x] `std:fs` on both targets: files, directories (`mkdir`, `mkdirAll`, `readDir`, `walk`, `remove`, `removeAll`), `copyFile`, `rename`, `size`, `tempDir`, with the same error messages everywhere (2026-10-17)
- [x] `std:path`: Node.js's path semantics, implemented rather than wrapped, with platform, `posix…`, and `win32…` versions; tested against Node.js (2026-10-17)
- [x] Example: a Brainfuck interpreter with 32,768 cells (`examples/brainfuck.rsc`) (2026-10-17)
- [x] Binary files: `fs.readBytes`, `fs.writeBytes`, `fs.appendBytes` with `Array<uint8>`, and `string.bytes`/`string.fromBytes` (2026-10-20)

## v0.5: Numbers ✅

- [x] Explicit-width integers (`int8`…`int64`, `uint8`…`uint64`), checked in every width; BigInt on the JavaScript target (2026-10-17)
- [x] Bitwise operators and shifts, with checked shift counts and trapping `<<` (2026-10-17)
- [x] Widening, option A: exact intermediate results within int64, stored values checked; boundary, non-contraction, and randomized cross-target tests (2026-10-17)
- [x] `float`, `float32`, `float64` (v0.3); widening is exact, so
  representation only matters once floats are stored in arrays/structs
- [x] Literal forms: hex `0xFF`, binary `0b1010`, octal `0o17`, `_` separators (2026-10-17)
- [x] `std:math`: Go's `math` on float64, int helpers, constants; transcendental functions from one shared implementation (`internal/fmath`), bit-identical on both targets (2026-10-17)

## v0.6: Aggregates

- [x] `Array<T>`: literals, bounds-checked indexing, `length`, `push`, `pop`, reference semantics (2026-10-16, details provisional)
- [x] `for each (T x in a)` loops, nested arrays (`Array<Array<T>>`), and the methods `insert`, `removeAt`, `slice`, `indexOf`, `contains`, `reverse`, `sort()`, `sort(less)` (stable, same comparator calls on both targets) (2026-10-20)
- [x] `std:fs` binary files (`Array<uint8>`), see v0.4 (2026-10-20)
- [x] `std:csv`: parse and format `Array<Array<string>>` (RFC 4180, any separator, errors with line and column) (2026-10-26)
- [x] `std:json`: an opaque `json.Value` (the first opaque std type) read with checked functions, built with `from…` functions, and written with `json.stringify`/`stringifyIndent`; one parser on both targets, tested against random valid and broken texts (2026-10-20)
- [x] `std:matrix`: functions over `Array<Array<float64>>` (owner chose a library, no new type): products, transpose, determinant, inverse, solve, bit-identical on both targets (2026-10-26)
- [x] Native `std:matrix` on Linux x86 and x86-64, blocked CPU multiplication, scaled determinant accumulation, and optional CUDA multiplication on Linux x86-64.
- [x] `struct`: value semantics (copy on assignment), named-field literals, nested field writes, `==` by field (2026-10-17)
- [x] Struct methods and constructors, with read-only `this` in methods and writable `this` in constructors

### Next, in order (owner, 2026-10-22)

1. `std:csv` (above, done 2026-10-26)
2. `std:matrix` (above, done 2026-10-26)
3. `std:semver` (done 2026-10-26)
   - [x] `compare`, `gt`, `lt`, `eq`, `satisfies` (and `neq`, `gte`, `lte`, `valid`, `validRange`, `major`, `minor`, `patch`, `prerelease`, `build`) on version strings, following SemVer 2.0.0 precedence and npm-style ranges (`^1.2.0`, `~1.2.0`, `>=1.2.0 <2.0.0`), checked against npm's semver package
   - [x] An invalid version string throws a catchable error (`ArgumentError`)
4. Module versions
   - [x] Every `.rsm` file must declare `public semver version` or `public string version`; `public string author` and `public string license` are optional
   - [x] The metadata goes at the top of the file, after the `use` lines
   - [x] Contextual `semver` literals and builder, including `semver(1, 2, 3, "rc", 1, ["build", "5"])`
   - [x] Programs read a version as a `string` using `geom.version` or `geom.version['a']`
   - [ ] Versions for the `std:` modules, once the standard library is finished
5. Performance
   - [x] Profile the interpreter on the `bench/` suite
   - [x] Numbered variable slots, reusable call frames, operator codes, and no `defer` per call
   - [x] Compile verified IR control flow and common expressions to Go closures in `run`, with typed floating-point arithmetic and the tree-walking reference tested for agreement
   - [x] Experimental register VM for eligible scalar functions, with closure fallback

### Editor support (owner request, 2026-10-26)

- [x] Language server `runescript lsp` (`internal/lsp`): diagnostics as you type (unsaved buffers included), hover, go to definition, completion, and document symbols
- [x] VS Code extension (`editors/vscode`): TextMate grammar, language configuration, language client
- [x] Vim and Neovim plugin (`editors/vim`): syntax, indentation, file type, Neovim 0.11 LSP configuration
- [x] Emacs major mode (`editors/emacs`): highlighting, indentation, Eglot and lsp-mode registration (not yet tested in Emacs)
- [x] Find references across loaded programs, signature help, local rename, block indentation, and a quick fix for unused standard-library imports
- [ ] Workspace-wide rename for exported symbols
- [ ] Publish the VS Code extension (Marketplace, Open VSX) and the Emacs mode (MELPA)

## v0.7: Graphics package

Games were AS3's main use, so graphics are a first-class goal. RuneScript
uses the same graphics API on desktop and in the browser with raylib's
WebAssembly backend.

- [x] Raylib via `raylib-go` as the desktop backend
- [x] `use "rune:gfx";` for windows, frames, shapes, text, textures, keyboard, and mouse
- [x] `use "rune:gui";` with raygui buttons, labels, and checkboxes
- [x] Headless binding tests and two example games in `examples/native/`
- [x] Browser build using raylib's WebAssembly backend with `build --target wasm`

### Linux NASM graphics

- [x] Emit native calls for `rune:gfx` windows, frames, drawing primitives,
  and input. Graphics builds use the system Raylib shared library and report
  `raylib not installed` when it is unavailable.
- [x] Link command-line programs without a Raylib dependency.
- [ ] Add native texture support and `rune:gui` widgets via Raygui.
- [ ] Build and run [Snake](../examples/native/snake.rsc) with
  `--target native` on Linux x86 and x86-64.

### Web compilation

- [x] `build --target web` with separate HTML and JavaScript entries for static multi-page sites
- [x] Reuse identical runtime modules and extract simple static template CSS with `--extract-css`
- [ ] Share RuneScript application code across page entry points
- [ ] Multi-page project support in `runescript dev`

### Embedded boards

- [x] Board profiles, source and CLI target selection, and target validation.
- [x] Raspberry Pi Pico cross-compilation to assembly, object, and SRAM ELF with digital GPIO.
- [x] Pico W header GPIO and Pico 2 Cortex-M33 profiles with ARM artifact checks for each board.
- [x] UART, SPI, I²C, PWM, and GPIO edge interrupt modules for the Pico profiles.
- [ ] Flash boot images and hardware-in-the-loop verification.
- [ ] Pico W wireless-controlled GPIO and an STM32 board profile.

Depends on: `use` (v0.3), floats (v0.5), and structs for colours and vectors (v0.6).

## v0.8: Classes

- [x] Simple classes (owner decisions, 2026-11-01): `public class Name { … }` with fields, methods, and one constructor `public Name(…) { … }`; objects made with `new` (`new pkg.Name(…)`), shared by reference, `==` by identity, traced as `[object Name]`; `this` required; no nested classes. Both targets, guide chapter 24 (2026-11-01)
- [x] Visibility enforcement on members: `public` / `protected` (package) / `private` (file), as at the top level (2026-11-01)
- [x] Typed nulls for all value types. Fields without an initializer start at `Type.null`. Check a value with `value.isNull`.
- [x] Single inheritance with `extends`, explicit overrides, virtual dispatch and `super` on the VM and JavaScript targets
- [x] Concrete interface variants and explicit `implements` on the VM and JavaScript targets
- [x] `std:string` additions that need arrays: `split`, `splitN`, `splitAfter`, `splitAfterN`, `fields`, `fieldsFunc`, `join` (2026-10-16)

## v0.9: `std:symrs` (symbolic mathematics)

A built-in port of the owner's SympJS library: symbols, expression trees,
simplification, differentiation, integration, equation solving, matrices,
complex numbers, and Taylor and Fourier series.

- [ ] Design the RuneScript API (expression values with chained methods need classes or an opaque `Expr` type)
- [ ] Port in layers: expressions and simplification → `diff`/`int` → solving → trig → complex → matrices → Taylor/Fourier
- [ ] Output as text and LaTeX instead of SympJS's HTML renderer (there's no browser)

Depends on: floats (v0.5), arrays (v0.6), classes or opaque native types (v0.8), function values (v0.2).

## v1.0.0 release targets

- [x] Keyed `$foreach` updates retain unchanged rows.
- [x] Component tags pass typed properties.
- [x] Static members, bound method values, getters, and setters.
- [x] Class and interface instances round-trip across the JavaScript boundary.
- [x] `std:string.cut`, builders, and replacers.
- [ ] Full class and collection parity on NASM. Inheritance, interface dispatch,
  static members, bound methods, accessors, nested arrays, and stable sorting
  are implemented. Remaining coverage includes nullable 64-bit integers, `uint64` arithmetic, and
  [native control-flow limitations](guide/26-native-compilation.md#supported-language-features).

## Native compilation and performance

- [x] Linux ELF32 and ELF64 NASM backends with embedded Rune libc.
- [x] Dedicated browser WebAssembly runner with bundled project sources.
- [ ] Profile remaining interpreter and native hot paths with the
  [benchmark suite](../bench/README.md). Compare timing, allocation counts,
  and code size on identical workloads.
- [ ] Evaluate parse reuse for unchanged dependencies in web builds and
  the language server. Measure cold and incremental builds separately.
- [ ] Optimize checked native loops where range and alias analysis can
  preserve bounds checks, evaluation order, and diagnostic locations.
- [ ] Evaluate a precompiled WebAssembly input format against the bundled
  source runner before adding a new artifact format.

## Android

- [x] Emit standalone DEX for integer branches and direct calls.
- [x] Run the generated fixture under ART on pinned API 23 and API 37 images.
- [x] Install and launch a disposable APK containing RuneScript-generated DEX
  on both images. The fixture supplies its own Activity.
- [x] Produce and launch debug and release-signed APKs with `build --target apk`.
- [x] Expand the DEX core language subset and check VM parity on both ART images.
  The fixtures cover typed nulls, checked numbers, strings, collections, objects,
  function values, modules and exceptions. The emitter includes source positions.
- [x] Add the initial [`rune:android`](guide/57-rune-android.md) Activity module
  with native views, typed events, routing, app storage, and inline and linked CSS.
- [x] Add [`rune:archive`](guide/58-rune-archive.md) ZIP, USTAR and gzip in the
  Go VM and Android DEX.
- [ ] Expand lifecycle components, permissions, Android bindings, and reactive
  templates beyond the initial Activity UI.
- [x] Split APK DEX automatically and verify cross-DEX execution on API 23 and 37.
- [x] Add keyed native UI composition, scrolling, asset and resource bindings.
- [x] Launch the release-signed multidex counter on a physical Android phone
  and verify native input and the result screen after the window-inset fix.
- [ ] Document physical arm64 and representative OEM configurations and
  verify them with the full compatibility checks.
- [x] Use the NekoChat pilot to validate Android SQLite through `rune:room`,
  an NDK-built scripted reply through `rune:jni`, and Activity-scoped
  callback cancellation on both emulator profiles.
- [ ] Add the native inference interface and test it on physical arm64.
- [ ] Evaluate AAB publishing when an app needs it.

[Android DEX guide and emulator setup](guide/56-android-dex.md#prepare-a-test-emulator) · [Architecture and milestones](design/android-dex.md).

## Later

- [ ] Audio in `rune:gfx`
- [ ] A `runescript` flag to resolve uses from a directory other than the working directory, if wanted
- [ ] Better parser error recovery (report more than one syntax error)
- [ ] Evaluate further VM representation changes against the closure and register engines
