---
section: "Guide"
title: "Browser APIs"
summary: "window, document, history, clipboard and storage."
order: 35
source: "docs/guide/35-browser-apis.md"
description: "Browser APIs — window, document, history, clipboard and storage."
---

Import each browser module you use. These APIs require the JavaScript
or web target. Build the [notebook](https://github.com/AurielSolaris/runescript/tree/main/examples/web-platform/) or try
this example using `runescript dev main.rsc`.

```runescript
package browser;
use "rune:dom";
use "rune:window";
use "rune:document";
use "rune:history";
use "rune:storage";
use "rune:clipboard";

public Element App() {
    Signal<int> width = signal(window.width());
    Signal<string> message = signal(storage.sessionGet("last", "Ready"));
    dom.onDestroy(window.onResize(() => width.set(window.width())));
    document.setTitle("Clipboard demo");

    private void copy() {
        clipboard.writeText("Hello", (bool ok, string result) => {
            if (ok) { message.set("Copied"); }
            else { message.set(result); }
            storage.sessionSet("last", message());
        });
    }

    template {
        <main>
            <p>Width {{ width() }}</p>
            <button onclick={{ copy }}>Copy greeting</button>
            <button onclick={{ () => history.back() }}>Back</button>
            <output>{{ message() }}</output>
        </main>
    }
}

protected int main() {
    dom.renderApp(App, "#app");
    return 0;
}
```

Resizing updates the displayed width. Copy greeting attempts to write
`Hello` and saves the result for this tab. Back asks the browser to
navigate through its history.

## Window and document

| Module | Calls |
|---|---|
| `rune:window` | `width()`, `height()` return integer viewport dimensions. `pixelRatio()`, `scrollX()`, `scrollY()` return `float64`. |
| `rune:window` | `url()` reads the full URL. `scrollTo(x, y)` accepts integer coordinates. |
| `rune:document` | `title()`, `setTitle(text)`, `hidden()` read and update page metadata or read visibility. |
| `rune:document` | `exists(selector)` checks for a match. `query(selector)` returns the first matching `Element`. |

A malformed selector or a missing required element raises
`ASX-RUN-010`. Use `dom.onMount` for queries that depend on rendered content.

`window.onResize(fn)`, `window.onScroll(fn)`, `document.onVisibility(fn)`
and `history.onPop(fn)` take a zero-argument void callback and return a
cancellation function. Register them inside a component or effect. Its
cleanup automatically removes the listener. Calling the returned function
early is safe. Browser measurements are snapshots. Set a signal in the
callback to update a template.

## History and storage

`rune:history` provides `length()`, `push(url)`, `replace(url)`,
`back()`, `forward()`, `go(delta)` and `onPop(fn)`. Push and replace set
the state to null and require a same-origin URL. They do not trigger a
popstate event. Use [router navigation](routing.html) to rerender a route.

`rune:storage` stores strings. Local storage uses `storage.get(key, fallback)`,
`set(key, value)`, `has(key)` and `remove(key)`. The tab-scoped equivalents
are `sessionGet`, `sessionSet`, `sessionHas` and `sessionRemove`. Empty strings
are preserved. A missing key returns the supplied fallback. Access and
quota failures raise `ASX-RUN-010`.

## Clipboard

`clipboard.available()` checks for the browser API. Permission can still
be denied. Call `clipboard.readText(done)` or
`clipboard.writeText(text, done)` from a user action on HTTPS or localhost.
The callback receives `(bool ok, string result)`. On success the result
contains the text read or an empty string for writes. On failure it
contains an error description. Disposing the owning scope suppresses
delivery of a pending result.
