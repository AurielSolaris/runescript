---
section: "Guide"
title: "Web CLI and bundle reports"
summary: "project creation, analysis and preview."
order: 41
source: "docs/guide/47-web-cli.md"
description: "Web CLI and bundle reports — project creation, analysis and preview."
---

Create a project and start the local development server.

```sh
runescript init web --template minimal demo
cd demo
runescript dev --devtools
```

Open the printed loopback URL. Click Count to increment the counter.
The computed result doubles it. Press Ctrl+C to stop the server.

## Project starters

`runescript init web [--template NAME] [directory]` defaults to
`minimal` in the current directory. Options precede the destination.
The command checks for existing files and refuses to overwrite them.

| Template | Starting point |
| --- | --- |
| minimal | Counter with a derived value, scoped CSS, a class and a custom property |
| dashboard | Task counts, progress bar, batched edits and a logging effect |
| docs | Hash navigation, a chapter parameter and a fallback page |
| desktop | A draggable window with pointer capture and conditional rendering |

All four include `main.rsc`, `runescript.web.json`, `public/index.html`
and `public/app.css`. The docs starter is a routed application. For a
static Markdown collection use the [documentation project](https://github.com/AurielSolaris/runescript/tree/main/examples/static-docs/).

## Commands

| Command | Behavior |
| --- | --- |
| `runescript dev [file]` | Serve a single entry, defaulting to `main.rsc` in the working directory. |
| `runescript dev --devtools --open --port 8080` | Open the browser with the inspector visible. |
| `runescript dev --hmr=false` | Reload the page on successful edits. |
| `runescript test --browser [project]` | Build a temporary site and smoke-test each configured application page. |
| `runescript build --target web [project]` | Build the manifest in the project or current directory. Output defaults to the project's `dist`. |
| `runescript preview [directory]` | Serve a built directory on loopback. The default is `dist` on port 4173. Use `--port` and `--open` as needed. |

The builder requires a fresh output directory. Pass `-o dist-review` for
another build. Preview serves static files without a history fallback.
For deep links configure the production host as described in
[the routing guide](routing.html).

## Inspecting output

```sh
runescript build --target web --analyze -o dist-review
runescript preview --port 4180 dist-review
```

- `--report-size` prints byte counts for individual files and their total.
  These are on-disk sizes before HTTP compression, including copied assets
  and any source maps. Shared files count once.
- `--explain-deps` prints each HTML entry, its RuneScript source, its
  generated module and the runtime file it imports. The next line lists
  directly requested runtime helpers and standard library methods. Two
  pages pointing to the same runtime file share that asset.
- `--analyze` prints both reports. A static Markdown-only project can have
  a size report with no JavaScript entries.

These flags apply to web builds. Unreachable component code and unused
browser helpers are omitted by the JavaScript linker. Side-effect imports
of JavaScript extern modules are preserved. See [browser tests and
DevTools](browser-tools.html) to check behavior after changing an entry.

## Production JavaScript

Use `--minify` with `--target js` or `--target web` to shorten identifiers,
simplify syntax and remove unnecessary whitespace. The compiler uses
esbuild's Go API in process. No Node installation is needed. Public files
copied verbatim and external dependencies keep their original content.

Combine `--source-map` with minification to retain mappings to RuneScript.
Maps contain source text. Choose whether to deploy them accordingly.
The web-only [`--split-routes` option](routing.html) moves eligible
components into dynamically imported files. `--analyze` lists these
under each page, and the byte report counts all files, including those
only loaded after navigation.
