---
section: "Guide"
title: "Component styling"
summary: "scoped CSS, dynamic classes, custom properties and SCSS."
order: 37
source: "docs/guide/46-styling.md"
description: "Component styling — scoped CSS, dynamic classes, custom properties and SCSS."
---

Combine static classes with individual reactive class tokens and CSS
properties. Use literal `css:scope` on a container for component styles.

```runescript
package main;
use "rune:dom";

public Element Swatch() {
    Signal<bool> selected = signal(false);
    Signal<string> accent = signal("#94e5ba");
    template {
        <section css:scope=".selected { background: var(--accent); color: #152530; }">
            <button type="button" class="swatch" class:selected={{ selected() }}
                style:--accent={{ accent() }} onclick={{ () => selected.set(!selected()) }}>
                Select
            </button>
            <button type="button" onclick={{ () => accent.set("#ffd284") }}>Amber</button>
        </section>
    }
}

protected int main() {
    dom.renderApp(Swatch, "#app");
    return 0;
}
```

Select toggles a green background and retains the static `swatch` class.
Amber changes the CSS variable. The color appears when selected.

| Syntax | Meaning |
| --- | --- |
| `class:active={{ flag() }}` | Toggle one class with a boolean. |
| `style:background-color={{ color() }}` | Set a single CSS property from a string. Include units where needed. |
| `style:--accent={{ color() }}` | Update a CSS custom property. |
| `css:scope=".title { font-weight: bold; }"` | Insert a style element with a native CSS `@scope` rule inside this HTML container. |

Scope text must be a literal on a non-void HTML element. A browser with
CSS `@scope` support is required. Use `:scope` to target the container.
Scoped rules can include media and container queries. CSS syntax is
interpreted by the browser. Only use trusted stylesheet content and
property values. Inline style restrictions in a Content Security Policy
also apply.

A whole reactive `class` or `style` attribute conflicts with bindings for
individual parts of the same attribute. Use a static base or choose one
approach. Property bindings apply after static attributes.

## Shared styles and production builds

Link a stylesheet such as `/app.css` from the project's `public/index.html`
for [live CSS updates](browser-tools.html). Use the manifest's `styles`
list for build-time SCSS. See the [SCSS example](https://github.com/AurielSolaris/runescript/tree/main/examples/scss-web/).
The web builder compiles shared styles and emits content-hashed assets.
Use `--source-map` for mappings and `--extract-css` for eligible static
inline declarations. Scoped styles and reactive bindings remain in their
component. SCSS compilation runs at build time. CSS modules and dead
selector removal are outside this API.

## Page-specific styles

In `runescript.web.json`, put site-wide styles in `styles`. Use
`pageStyles` for entries that only some pages need.

```json
{
  "pages": {
    "index.html": "home.rsc",
    "account/index.html": "account.rsc"
  },
  "styles": ["base.css"],
  "pageStyles": {
    "index.html": ["styles/home.scss"],
    "account/index.html": ["forms.css"]
  }
}
```

This loads `public/base.css` on both pages. Only the home page loads the
compiled `styles/home.scss`. Only the account page loads `public/forms.css`.
Public CSS keeps its original location so relative URLs still resolve.
SCSS paths start at the project root. Each key in `pageStyles` must
match a page in `pages`. Static documentation collections use global styles.

The builder links global styles first, then page styles in list order,
then any generated rules from `--extract-css`. It skips duplicate links.
A rule used on two of three pages goes into a file linked by just those
two pages. Authored stylesheets stay intact, so move page-only selectors
into separate files to avoid loading them everywhere.

Run `runescript build --target web --extract-css --analyze` to see
which files each page loads. File sizes include public assets even when
only one page links them.
