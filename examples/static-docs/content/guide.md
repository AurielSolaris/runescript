---
section: "Guide"
title: "Guide overview"
summary: "Browse the complete guide in reading order."
order: 0
source: "docs/guide/README.md"
description: "Guide overview — Browse the complete guide in reading order."
---

A practical tour of the RuneScript features that exist **today**. Every
complete program in these pages is compiled by the test suite
(`tests/docs_test.go`). If one stops compiling, the build fails.

1. [Getting started](getting-started.html): build the CLI, run a program, `run --watch`
2. [Program structure](program-structure.html): packages, comments, `main`
3. [Types and variables](types-and-variables.html): `int`, `uint`, `bool`, `string`, assignment
4. [Operators](operators.html): arithmetic, comparison, logic
5. [Control flow](control-flow.html): `if`, `while`, `for`, `break`, `continue`
6. [Functions](functions.html): parameters, return values, recursion
7. [Output with `trace`](trace.html)
8. [Diagnostics reference](diagnostics.html): every error and warning code, `-Werror`, `--allow`
9. [Coming from ActionScript 3](coming-from-actionscript.html)
10. [Standard library: `std:string`](std-string.html): Go's `strings`, in RuneScript
11. [Compiling to JavaScript](javascript.html): `runescript build`, how strict typing is kept, calling JavaScript with `extern`, and live reload with `runescript dev`
12. [Packages and files](packages-and-files.html): `use`, multi-file programs, visibility
13. [Floats and conversions](floats-and-conversions.html): `float`, `float32`, `float64`, `(int) x`
14. [Errors](errors.html): `throw`, `try`, `catch`, `finally`, and catching runtime errors
15. [Web pages with `rune:dom`](web-pages.html): typed component tags, checked HTML and SVG, keyed `$foreach`, and runes
16. [Text and lists](text-and-arrays.html): joining strings with `+`, interpolated strings `$"…"`, `char`, and `Array<T>`
17. [Typed nulls, concrete types, and generics](typed-nulls.html): how each type represents absence and how to check it
18. [Numbers in depth](numbers.html): `int8` … `uint64`, hex and binary literals, bit operations, `std:math`
19. [Structs](structs.html): declaring, building, and copying value types
20. [Files, input, and output](files-and-input.html): `std:io`, `std:process`, `std:fs`, `std:path`, and a Brainfuck interpreter
21. [JSON](json.html): `std:json`: parsing, reading with checked functions, building, and writing JSON
22. [CSV, matrices, and versions](csv-matrix-semver.html): `std:csv`, `std:matrix`, and `std:semver`
23. [Editors](editors.html): VS Code, Vim, Neovim, and Emacs, and the language server `runescript lsp`
24. [Classes](classes.html): inheritance, concrete interfaces, static members, bound methods, and accessors
25. [Native graphics](native-graphics.html): windows, drawing, input, textures, and widgets
26. [Compiling to x86 and x86-64](native-compilation.html): NASM, GNU libc, and building `rcat`
27. [Measuring time with `std:time`](std-time.html) covers timestamps, elapsed time, and sleep.

28. [Typed browser events](browser-events.html) covers keyboard, mouse, pointer and form handlers.
29. [Element references](element-refs.html) covers checked access, focus, scrolling and pointer capture.
30. [Component lifecycle](lifecycle.html) covers mount callbacks, unmounting and cleanup.

31. [Computed signals and effects](reactivity.html) covers derived values, batching and effect cleanup.

The following chapters use their planned chapter numbers.

32. [Reactive arrays, maps and sets](collections.html) covers typed collection mutations and iteration.
33. [Children, slots and context](composition.html) covers composition and scoped providers.
34. [Form bindings](bindings.html) covers two-way text and checkbox bindings.

35. [Browser APIs](browser-apis.html) covers window, document, history, clipboard and storage.
37. [Client-side routing](routing.html) covers hash, history and multi-page navigation with `rune:router`.

41. [Animation and scheduling](scheduling.html) covers timers, animation frames and automatic cancellation.

44. [Markdown and URLs](markdown-url.html) covers Markdown, URL components and escaping HTML.
45. [Static HTML and hydration](static-generation.html) covers script-free pages, interactive bindings and Markdown trees.
46. [Component styling](styling.html) covers scoped CSS, dynamic classes, custom properties and SCSS.
47. [Web CLI and bundle reports](web-cli.html) covers project creation, analysis and preview.
48. [HMR, RuneScript DevTools and browser tests](browser-tools.html) covers live updates, inspection and smoke tests.
49. [HTTP requests with `std:http`](std-http.html) covers requests, headers, and text and binary responses.
50. [Cryptography with `std:crypto`](std-crypto.html) covers random bytes, hashes, HMAC, and authenticated encryption.

See also [Sets with `Set<T>`](sets.html) and the [roadmap](roadmap.html).

See [native target coverage](native-compilation.html#supported-language-features)
and [JavaScript object interop](javascript.html#what-crosses-the-boundary)
for the features available at each boundary.
