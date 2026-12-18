---
section: "Guide"
title: "Children, slots and context"
summary: "composition and scoped providers."
order: 33
source: "docs/guide/33-composition.md"
description: "Children, slots and context — composition and scoped providers."
---

Use `dom.compose(component, setup)` to supply content to a component.
Both children and named slots accept zero-argument functions returning
`Element`. The compiler checks those signatures.

```runescript
package demo;
use "rune:dom";

public Element Card() {
    template {
        <article>
            $if (dom.hasSlot("title"))
                <header>{{ dom.slot("title") }}</header>
            $endif
            <section>{{ dom.children() }}</section>
        </article>
    }
}

public Element Title() {
    template { <h1>{{ dom.context("project", "Untitled") }}</h1> }
}

public Element Body() {
    template { <p>Ready</p> }
}

public Element App() {
    Signal<string> project = signal("Notebook");
    dom.provideSignal("project", project);
    template {
        <main>
            <button onclick={{ () => project.set("Draft") }}>Rename</button>
            {{ dom.compose(Card, () => {
                dom.named("title", Title);
                dom.child(Body);
            }) }}
        </main>
    }
}

protected int main() {
    dom.renderApp(App, "#app");
    return 0;
}
```

The card shows **Notebook** above **Ready**. Clicking Rename, even outside
the card, updates the title to **Draft**.

- `dom.child(Body)` supplies the default child. Read it with
  `dom.children()`. Test for it with `dom.hasSlot("")`.
- `dom.named("title", Title)` registers a named slot for this instance.
  Use `dom.hasSlot(name)` before reading an optional slot. Slot names are
  strings. Registering a duplicate, reading a missing slot or registering
  outside setup raises `ASX-RUN-010`.
- `dom.provide(key, value)` publishes a string in the current scope.
  `dom.provideSignal(key, cell)` shares a `Signal<string>` to track changes.
  `dom.context(key, fallback)` reads the closest provider or the fallback.
  A nested provider can override the same key for its descendants.

These APIs use function-based components. Slot content is created inside
the receiving component's ownership tree and released with its bindings.
