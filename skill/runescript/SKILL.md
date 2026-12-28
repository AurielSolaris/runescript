---
name: runescript
description: Write, port, debug, and verify RuneScript programs, modules, native helpers, and browser apps. Use for .rsc/.rsm sources, RuneScript build targets, or ASX diagnostics.
---

# RuneScript

Choose the execution target before designing the change. Check the entire program from its actual entry file and import root. Verify behavior through the requested target using representative input, exact output, and exit status. A successful type check does not establish that a backend implements every operation.

1. Locate the entry, project manifest, and existing fixtures. Prefer the project's compiler. If you have the RuneScript source checkout, build with `go build -o "$scratch/runescript" ./cmd/runescript` and use that binary consistently. An installed release may predate features in the checkout.
2. Resolve imports from the launch directory, or pass `--module-dir` to `check` and `run`. For a single-file build with local imports, run from the project's import root. Place build flags before the source. Pass program arguments after the source in `run`.
3. Start with `runescript check <entry>`. Use the diagnostic's code, span, and help for the first root failure. A warning-free project can be checked with `-Werror`.
4. Build or run the relevant target. Exercise the program path the user cares about, including boundary cases. If the same change must work across targets, compare their observable behavior.

A complete program needs one `protected int main()` across its loaded files. Use explicit types, visibility on declarations, checked casts, and explicit initialization where a present zero, empty string, or empty collection is needed. A declaration without an initializer gets a typed null. Nested functions cannot close over ordinary local variables. Pass state explicitly or use the browser-specific reactive capture rules.

## Load relevant references

| Task | Reference |
| --- | --- |
| Author or port code, resolve packages, choose types, use arrays or objects, or handle errors | [Language and modules](references/language.md) |
| Select library APIs for HTTP, Unix sockets, process supervision, terminals, and rooted file updates | [Standard library](references/library.md) |
| Choose a CLI target, build JavaScript or native code, use inline C or assembly, or benchmark | [Targets and validation](references/targets.md) |
| Build native application templates, style components, or present RuneScript pixels in an OpenGL window | [Application UI](../../docs/guide/53-rune-ui.md) |
| Build web components, reactive state, routed sites, static output, or browser smoke tests | [Browser and web](references/web.md) |
| Diagnose a compiler issue or change the RuneScript implementation itself | [Repository navigation](references/repository.md) |

When a signature or backend capability is uncertain, consult the corresponding registration or tested example in the current checkout and compile a minimal reproducer. Repository paths in these references assume this skill is under `skill/runescript`. If the skill was copied, resolve those paths from the RuneScript checkout.
