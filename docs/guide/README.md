# RuneScript Guide (1.0.0-dev)

A practical tour of the RuneScript features that exist **today**. Every
complete program in these pages is compiled by the test suite
(`tests/docs_test.go`). If one stops compiling, the build fails.

1. [Getting started](01-getting-started.md): build the CLI, run a program, `run --watch`
2. [Program structure](02-program-structure.md): packages, comments, `main`
3. [Types and variables](03-types-and-variables.md): `int`, `uint`, `bool`, `string`, assignment
4. [Operators](04-operators.md): arithmetic, comparison, logic
5. [Control flow](05-control-flow.md): `if`, `while`, `for`, `break`, `continue`
6. [Functions](06-functions.md): parameters, return values, recursion
7. [Output with `trace`](07-trace.md)
8. [Diagnostics reference](08-diagnostics.md): every error and warning code, `-Werror`, `--allow`
9. [Coming from ActionScript 3](09-coming-from-actionscript.md)
10. [Standard library: `std:string`](10-std-string.md): Go's `strings`, in RuneScript
11. [Compiling to JavaScript](11-javascript.md): `runescript build`, how strict typing is kept, calling JavaScript with `extern`, and live reload with `runescript dev`
12. [Packages and files](12-packages-and-files.md): `use`, multi-file programs, visibility
13. [Floats and conversions](13-floats-and-conversions.md): `float`, `float32`, `float64`, `(int) x`
14. [Errors](14-errors.md): `throw`, `try`, `catch`, `finally`, and catching runtime errors
15. [Web pages with `rune:dom`](15-web-pages.md): typed component tags, checked HTML and SVG, keyed `$foreach`, and runes
16. [Text and lists](16-text-and-arrays.md): joining strings with `+`, interpolated strings `$"…"`, `char`, and `Array<T>`
17. [Typed nulls, concrete types, and generics](17-typed-nulls.md): how each type represents absence and how to check it
18. [Numbers in depth](18-numbers.md): `int8` … `uint64`, hex and binary literals, bit operations, `std:math`
19. [Structs](19-structs.md): declaring, building, and copying value types
20. [Files, input, and output](20-files-and-input.md): `std:io`, `std:process`, `std:env`, `std:fs`, `std:path`, and a Brainfuck interpreter
21. [JSON](21-json.md): `std:json`: parsing, reading with checked functions, building, and writing JSON
22. [CSV, matrices, and versions](22-csv-matrix-semver.md): `std:csv`, `std:matrix`, and `std:semver`
23. [Editors](23-editors.md): VS Code, Vim, Neovim, and Emacs, and the language server `runescript lsp`
24. [Classes](24-classes.md): inheritance, concrete interfaces, static members, bound methods, and accessors
25. [Native graphics](25-native-graphics.md): windows, drawing, input, textures, and widgets
26. [Compiling to x86 and x86-64](26-native-compilation.md): Linux ELF32 and ELF64, optional SIMD, typed assembly, and building `rcat`
27. [Measuring time with `std:time`](27-std-time.md) covers timestamps, elapsed time, and sleep.

28. [Typed browser events](28-browser-events.md) covers keyboard, mouse, pointer and form handlers.
29. [Element references](29-element-refs.md) covers checked access, focus, scrolling and pointer capture.
30. [Component lifecycle](30-lifecycle.md) covers mount callbacks, unmounting and cleanup.

31. [Computed signals and effects](31-reactivity.md) covers derived values, batching and effect cleanup.

The following chapters use their planned chapter numbers.

32. [Reactive arrays, maps and sets](32-collections.md) covers typed collection mutations and iteration.
33. [Children, slots and context](33-composition.md) covers composition and scoped providers.
34. [Form bindings](34-bindings.md) covers two-way text and checkbox bindings.

35. [Browser APIs](35-browser-apis.md) covers window, document, history, clipboard and storage.
37. [Client-side routing](37-routing.md) covers hash, history and multi-page navigation with `rune:router`.

41. [Animation and scheduling](41-scheduling.md) covers timers, animation frames and automatic cancellation.

44. [Markdown and URLs](44-markdown-url.md) covers Markdown, URL components and escaping HTML.
45. [Static HTML and hydration](45-static-generation.md) covers script-free pages, interactive bindings and Markdown trees.
46. [Component styling](46-styling.md) covers scoped CSS, dynamic classes, custom properties and SCSS.
47. [Web CLI and bundle reports](47-web-cli.md) covers project creation, analysis and preview.
48. [HMR, RuneScript DevTools and browser tests](48-browser-tools.md) covers live updates, inspection and smoke tests.
49. [HTTP requests with `std:http`](49-std-http.md) covers buffered and streaming responses, deadlines, and TLS trust.
50. [Cryptography with `std:crypto`](50-std-crypto.md) covers random bytes, hashes, HMAC, and authenticated encryption.
51. [Unix stream sockets with `std:socket`](51-std-socket.md) covers local IPC, readiness waits, and Linux peer credentials.
52. [Linux processes and filesystem handles with `rune:unix`](52-rune-unix.md) covers child supervision, terminals, durable writes, and rooted file operations.

53. [Native application UI with `rune:ui`](53-rune-ui.md) covers templates, styles, widgets, and Linux OpenGL presentation.
54. [Embedded boards and GPIO](54-boards-gpio.md) covers target selection, Pico family firmware, and digital I/O.
55. [Pico peripheral modules](55-board-peripherals.md) covers UART, SPI, I²C, PWM, and GPIO edge interrupts.
56. [Cooperative tasks with `std:async`](56-std-async.md) covers the Go VM, Linux native x86 and x86-64, and Node.js.
57. [Android DEX compilation](57-android-dex.md) covers the direct target and ART tests.
58. [Native Android apps with `rune:android`](58-rune-android.md) covers APK builds, views, CSS, events, routing and storage.
59. [ZIP, TAR and gzip with `rune:archive`](59-rune-archive.md) covers bounded archive operations in the VM and under ART.
60. [Android databases and native libraries](60-android-room-jni.md) covers `rune:room` and `rune:jni`.

See also [Sets with `Set<T>`](sets.md) and the [roadmap](../ROADMAP.md).

See [native target coverage](26-native-compilation.md#supported-language-features)
and [JavaScript object interop](11-javascript.md#what-crosses-the-boundary)
for the features available at each boundary.
