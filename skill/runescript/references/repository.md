# Compiler and repository navigation

Read this only for compiler work or when usage guides and a reproducer disagree. For application changes, stay in the requested application and its established libraries.

## Map a behavior to its owner

| Question | Inspect |
| --- | --- |
| How is a source loaded and tokenized? | `internal/loader`, `internal/srcenc`, `internal/lexer` |
| Is a form legal syntax? | `internal/parser`, `internal/ast`; verify source spans and the first-error parser contract |
| Which names, types, scopes, conversions or returns are accepted? | `internal/checker`, `internal/types` |
| Does a value survive lowering correctly? | `internal/ir/{lower,ir,verify,walk}.go`; verify the typed IR and visit all meaningful inputs |
| Where is a target capability selected? | `cmd/runescript`, `internal/driver`, `internal/jsbuild`, `internal/wasmbuild`, `internal/webbuild`, `internal/asmgen` |
| Why do the engines behave differently? | `internal/runtime/{eval,compile,register_compile}.go`, `internal/jsgen`, and `internal/asmgen/arch` |
| What library functions can I call? | `stdlib` registrations, JS runtime implementations, native host ABI, and a build for the used operation |
| Where do diagnostics and editor data come from? | `internal/diagnostics`, `internal/lsp`, and the checker info and AST walker |

Search from a known working use, then read the relevant symbol and callers. A graph can help enumerate walkers and emitters if available. Treat it as navigation and verify behavior from source and executable fixtures. A loader error, a type error, and a target-incompatibility error belong to different stages.

## Verify changes at the boundary

- For a language change, cover parser, checker, and IR invariants, then the targeted backend through a real CLI or integration path. For a new IR expression, check generic walkers, safety analysis, JS reachability, native register planning, interpreter paths, and rejected targets. For a new AST node, check LSP traversal and spans.
- Use `tests/testdata` golden fixtures and existing `// expect: CODE line:col` patterns for end-to-end failures. Use the diagnostics guide as the code catalog. Warnings such as unused imports, discarded results, and unreachable code are distinct from typing failures.
- Put exact-output and status assertions in integration tests. Existing native tests guard NASM, C toolchain, and OS requirements. Use the documentation suite for runnable guide examples and the translation checks for synchronized code blocks. The docs site sync is `node examples/static-docs/tooling/sync.mjs --check`.
- Use `go test ./...` for a cross-stage change when practical. A restricted environment may block browser or loopback tests. Identify the failing requirement precisely and verify unaffected paths. For an application-only change use its relevant target builds or tests.
- To compare CLI workloads, `python3 bench/r-utils/benchmark.py --runs 5` checks results alongside timings. Use `go run ./bench/rsbench verify` for the comparative compiler suite. Record fixtures and repeat counts before interpreting a performance difference.

Keep output artifacts, manifests, compiler flags, generated files, and documentation in the project's established workflow. Sources of truth are the [guide index](../../../docs/guide/README.md), [diagnostics reference](../../../docs/guide/08-diagnostics.md), tested examples, and the current implementation.
