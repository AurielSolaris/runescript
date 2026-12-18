---
section: "Guide"
title: "Client-side routing"
summary: "hash, history and multi-page navigation with rune:router."
order: 36
source: "docs/guide/37-routing.md"
description: "Client-side routing — hash, history and multi-page navigation with rune:router."
---

```runescript
package main;
use "rune:dom";
use "rune:router";

public Element Home() {
    template { <a href="#/docs/intro?source=home">Read the introduction</a> }
}

public Element Chapter() {
    template { <p>{{ router.param("name") }} from {{ router.query("source") }}</p> }
}

protected int main() {
    router.route("/", Home);
    router.route("/docs/:name", Chapter);
    router.mount("#app", "hash");
    return 0;
}
```

Clicking the link displays “intro from home”. Back restores the link.
The first matching pattern wins. Each `:name` matches one nonempty
segment. Parameters and query values are decoded. Missing values return
an empty string. `router.path()` returns the current path without the query.
Register a fallback with `router.notFound(component)`. Without one, an
unmatched path unmounts the previous route.

| Mode | Behavior |
| --- | --- |
| hash | Reads the URL after #. An empty hash selects /. Suitable for static hosting. |
| history | Uses the pathname and History API. Configure the host to serve the app on deep links. |
| page | Reads the pathname and uses full browser navigations. Build the destination pages separately. |

Use `router.navigate("/docs/intro")` to add a history entry or
`router.replace("/")` to replace it. Both require a mounted router and a
local absolute path. Invalid modes and unsupported paths raise
`ASX-RUN-010`. Ordinary links retain browser behavior. Route changes
rebuild the selected component. `router.stop()` detaches navigation
listeners and unmounts the page. There is one active router per runtime.
Nested layouts, guards, lazy routes and automatic static route generation
are outside this initial API.

Build the [terminal project](https://github.com/AurielSolaris/runescript/blob/main/examples/browser/main.rsc) with
`runescript build --target web -o dist examples/browser`.

## Router API reference

Import `rune:router` for navigation and `rune:dom` for the components.
Register routes before mounting. A component is a zero-argument function
returning `Element`. The router calls it when its route is selected.

| Call | Result | Behavior |
| --- | --- | --- |
| `router.route(pattern, component)` | `void` | Append a pattern to the ordered route table. |
| `router.notFound(component)` | `void` | Set or replace the fallback component. |
| `router.mount(selector, mode)` | `void` | Stop the previous mount, render the current URL and listen for navigation. |
| `router.path()` | `string` | Read the current path, preserving percent escapes. |
| `router.param(name)` | `string` | Get a decoded parameter by name, without the leading colon. |
| `router.query(name)` | `string` | Get the first value for a query key. A plus sign decodes to a space. |
| `router.navigate(path)` | `void` | Visit a local path and add a history entry. |
| `router.replace(path)` | `void` | Visit a local path in place of the current history entry. |
| `router.stop()` | `void` | Remove the listener and dispose the active root. Registered routes remain available. |

All arguments except components are strings. In hash mode pass `"/settings"`
to navigation functions. The router adds the hash. For ordinary anchors
write `href="#/settings"`. In history and page modes the router reads the
pathname and query directly.

### Matching rules

Routes match the entire path, including case and trailing slashes.
Place fixed routes such as `/docs/search` before `/docs/:chapter`.
There is no automatic ranking. A parameter occupies a single segment.
Split happens before decoding, so `a%2Fb` is one segment with value `a/b`.
A malformed percent escape in a parameter fails that match.

For `/docs/:section/:chapter` and the URL
`#/docs/edos/first%20boot?tag=one&tag=two`, these are the results.

| Expression | Result |
| --- | --- |
| `router.path()` | `"/docs/edos/first%20boot"` |
| `router.param("section")` | `"edos"` |
| `router.param("chapter")` | `"first boot"` |
| `router.query("tag")` | `"one"` |
| `router.query("missing")` | `""` |

Treat route values as user input. Interpolate them as text. An empty
query value and a missing key both produce the empty string.

## History mode

Save this as `main.rsc` and run `runescript dev main.rsc` at the site root.
Click Settings to change the URL to `/settings`. Use Back to restore Home
or click Done to replace the current entry.

```runescript
package main;
use "rune:dom";
use "rune:router";

public Element Home() {
    template {
        <button type="button" onclick={{ () => router.navigate("/settings") }}>Settings</button>
    }
}

public Element Settings() {
    template {
        <section>
            <h1>Settings</h1>
            <button type="button" onclick={{ () => router.replace("/") }}>Done</button>
        </section>
    }
}

public Element Missing() {
    template { <p>No page at {{ router.path() }}</p> }
}

protected int main() {
    router.route("/", Home);
    router.route("/settings", Settings);
    router.notFound(Missing);
    router.mount("#app", "history");
    return 0;
}
```

On direct visits and refreshes the server receives the requested path
before RuneScript runs. Serve the entry HTML for application routes and
keep generated module and stylesheet URLs reachable. A server 404 cannot
be handled by `router.notFound` until the entry module has loaded.

## Multi-page mode

Use this project when the host serves separate HTML files. Both pages
can share the same RuneScript entry. Save the following as `main.rsc`.

```runescript
package main;
use "rune:dom";
use "rune:router";

public Element Home() {
    template { <button type="button" onclick={{ () => router.navigate("/about.html") }}>About</button> }
}

public Element About() {
    template { <a href="/">Home</a> }
}

protected int main() {
    router.route("/", Home);
    router.route("/index.html", Home);
    router.route("/about.html", About);
    router.mount("#app", "page");
    return 0;
}
```

Create `runescript.web.json` next to the entry.

```json
{
  "pages": {
    "index.html": "main.rsc",
    "about.html": "main.rsc"
  }
}
```

Use this shell for both `public/index.html` and `public/about.html`.

```html
<!doctype html>
<html lang="en">
<head>
  <meta charset="utf-8">
  <title>Two pages</title>
  <!-- runescript -->
</head>
<body><div id="app"></div></body>
</html>
```

Run `runescript build --target web -o dist .` in the project directory.
Serve `dist` at the origin root over HTTP. About loads a new document
and Home returns to the first one. Component-local signals start fresh.
For independent entries, see [the multi-page example](https://github.com/AurielSolaris/runescript/tree/main/examples/multi-page/).

## Diagnostics and cleanup

- A handler such as `Element Chapter(string name)` fails the component
  type check. Use `Element Chapter()` and read `router.param("name")`.
- A missing mount container raises `ASX-RUN-009`. Check that the HTML
  includes the requested ID and loads the app after parsing the container.
- `ASX-RUN-010` covers unsupported modes, patterns without an initial
  slash or containing a query or fragment, navigation before mounting,
  and invalid destinations. Start a destination with one slash. Avoid
  protocol-relative URLs, backslashes, fragments and control characters.
- Each route change disposes the previous root. Register teardown with
  [`dom.onDestroy`](lifecycle.html). Call `router.stop()` when leaving
  the router entirely. Calling only `dom.unmount` leaves navigation active.

## Load route components on demand

Build the [notebook example](https://github.com/AurielSolaris/runescript/tree/main/examples/web-platform/) from the
repository root and serve the result.

```sh
runescript build --target web --split-routes --minify --analyze -o notebook-dist examples/web-platform
runescript preview notebook-dist
```

Open the browser Network panel, reload the home page and follow About.
The first visit downloads a content-hashed `route-*.js` module. Repeated
visits reuse the browser's module cache. A direct visit to `/#/about`
loads that module immediately.

The compiler considers literal non-root paths registered in `main` with
a named top-level component. It moves the component and its exclusive
RuneScript dependencies together. The root route, fallbacks, components
also used eagerly, shared application functions, runtime helpers and
extern imports stay eager. Dynamic patterns or registration inside helper
functions retain normal loading. This flag splits application JavaScript.
Styles continue to load by HTML page.

Navigation disposes the previous component while the module loads.
A later navigation or `router.stop()` invalidates pending results. A
failed import uses the registered fallback when available. Without
`--split-routes`, route mounting stays synchronous.
