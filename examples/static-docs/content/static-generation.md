---
section: "Guide"
title: "Static HTML and hydration"
summary: "script-free pages, interactive bindings and Markdown trees."
order: 39
source: "docs/guide/45-static-generation.md"
description: "Static HTML and hydration — script-free pages, interactive bindings and Markdown trees."
---

Build the [two-page example](https://github.com/AurielSolaris/runescript/tree/main/examples/multi-page/) from the repository root.
Choose a new output directory for each build.

```sh
runescript build --target web --analyze --extract-css -o site-dist examples/multi-page
```

Both entries report `static HTML`. Open either HTML file with JavaScript disabled.
The navigation, headings and paragraphs are already in the document. The two
pages share one stylesheet. Neither needs a generated script or a source map.

## How the compiler selects a mount

Place `<!-- runescript -->` in the head and an empty `<div id="app"></div>`
in the body. The builder accepts a unique, simple ID selector and an empty
`div`, `main`, `section`, `article` or `aside` with no whitespace inside.
The entry must call `dom.renderApp` with a named component and a literal
selector, then return zero. A component containing only a static template
can disappear from the JavaScript output entirely.

```runescript
package page;
use "rune:dom";

public Element App() {
    Signal<int> count = signal(0);
    template {
        <section>
            <h1>Release notes</h1>
            <p>Choose how many copies you need.</p>
            <button onclick={{ () => count.set(count() + 1) }}>
                Copies {{ count() }}
            </button>
        </section>
    }
}

protected int main() {
    dom.renderApp(App, "#app");
    return 0;
}
```

Here the heading, paragraph, button and label arrive as HTML. When the module
runs, it attaches the listener to the existing button and fills in the count.
Each click updates the count. Dynamic expressions, branches and lists still
run in the browser. An inert template marks a dynamic insertion point when
more content follows it. Keep the mount untouched until the module runs.

The compiler escapes text and attributes and verifies the parsed tree before
using it. If the browser would repair the HTML, the mount is ambiguous, or
the entry uses externs or more complex startup logic, the builder keeps the
client renderer. SVG and elements requiring special parsing can also trigger
that fallback. The JavaScript target and development server keep their normal
rendering paths. This optimization does not execute arbitrary application
code at build time.

## Publish an existing Markdown tree

An alternative to the [front matter example](https://github.com/AurielSolaris/runescript/tree/main/examples/static-docs/)
is to mirror a directory of ordinary Markdown files. Create a project with
an empty `public/` directory, `content/README.md`, `content/kernel/boot.md`,
a layout and this `runescript.web.json`.

```json
{
  "docs": {
    "tree": true,
    "content": "content",
    "layout": "layout.html",
    "title": "Kernel guide",
    "description": "Boot and service interfaces"
  }
}
```

Use this minimal `layout.html`.

```html
<!doctype html>
<html lang="en">
<head>
  <meta charset="utf-8">
  <title>{{.Title}}</title>
  <!-- runescript -->
</head>
<body><article>{{.Content}}</article></body>
</html>
```

Run `runescript build --target web`. The output contains `index.html`
and `kernel/boot.html`. Each `README.md` becomes its directory's index.
A link such as `kernel/boot.md#setup` points to the generated page
and keeps its fragment. The first level-one heading supplies the page title.
Layouts can also read `.Source`, `.URL`, `.Description` and `.Headings`.

The optional `docs.sourceURL` accepts an HTTPS directory ending in a slash.
It supplies the base for relative links and images outside the Markdown
collection. Otherwise those destinations stay as written. The builder
rejects collisions such as `README.md` and `index.md` in the same directory.
Raw HTML in Markdown stays disabled. No JavaScript is added to these pages.
