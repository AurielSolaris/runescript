---
section: "Guide"
title: "HMR, RuneScript DevTools and browser tests"
summary: "live updates, inspection and smoke tests."
order: 39
source: "docs/guide/48-browser-tools.md"
description: "HMR, RuneScript DevTools and browser tests — live updates, inspection and smoke tests."
---

Use the [minimal starter](web-cli.html) or run
`runescript dev --devtools examples/browser/main.rsc`.
The inspector runs inside the development page. Toggle it with
**Alt+Shift+R** or call `window.__runescript.toggle()` in the browser
console. No browser extension is required.

## Inspect a live app

The panel lists component instances, named signal and computed values,
effect run counts, template event listeners and the current route. The
header shows the development build version, update type and mount time
in milliseconds. The time covers synchronous execution of the entry.
It excludes browser layout and painting.

Read a snapshot with `window.__runescript.inspect()`. This is a local
development API. Signal values can include typed form data. Keep the
inspector closed when sharing a screen containing sensitive input.
The panel samples live state while visible. It tracks directly declared
component cells and explicit template listeners. Implicit input bindings,
browser internals and externally registered handlers are outside its list.

## Hot module replacement

1. Increment the minimal starter's counter to three.
2. Change `count() * 2` to `count() * 3` and save. The counter stays at
   three and the displayed result becomes nine.
3. Edit `public/app.css`. The browser replaces the linked sheet after the
   new version loads. Existing DOM nodes stay mounted.
4. Introduce a type error. The overlay shows the diagnostic while the
   last successful build remains visible. Fix the error and save again.

A module update snapshots uniquely named scalar signals, disposes the
previous roots and router, imports the replacement and remounts the app.
State matching uses the generated component name, local name and scalar
type. Changed types and ambiguous repeated instances start fresh.
Computed values are recalculated. To apply a changed signal initializer,
reload the tab. The client tries to restore focus by element ID. DOM
identity, selections, variable aliases and external resources are not
preserved across a module replacement.

The generated development page and a `public/index.html` containing
`<!-- runescript -->` support the replacement protocol. Handwritten
entry loaders, JavaScript extern imports, server restarts and unmatched
assets can require a full page reload. Changes to linked local CSS at the
entry directory or public root can update in place. File watching is
nonrecursive. Use `--hmr=false` for full reloads. Production bundles omit
the development client, inspector and state snapshots.

## Browser smoke tests

```sh
runescript test --browser examples/browser
runescript test --browser --chrome /path/to/chromium examples/browser
```

Use either command. The CLI checks `RUNE_CHROME` or searches for Chromium,
Chromium Browser, Google Chrome and Chrome Headless Shell on PATH.
`--chrome` overrides the selection. It builds the project in a temporary
directory, serves it on loopback and starts each configured page in a
fresh headless browser profile. A clean load prints `PASS` and the page
name. A compile failure, missing executable, timeout, load error or
uncaught startup exception produces a nonzero exit status.

This smoke test checks initial loading. It does not click controls or
test later interactions. It requires browser entries and a page policy
that permits the temporary inline test script. For the repository's
interaction tests set `RUNE_CHROME` to an executable path and run:

```sh
go test ./internal/devserver ./tests ./cmd/runescript -run 'TestHotReplacement|TestBrowser|TestReactiveScope|TestWebCLI' -count=1
```

The tests exercise actual code and CSS changes, the inspector, form
events, navigation, owned timers and cleanup. The headless tests skip
when `RUNE_CHROME` is absent. The fake DOM tests use Node.js.
