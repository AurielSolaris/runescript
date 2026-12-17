---
section: "Guide"
title: "Computed signals and effects"
summary: "derived values, batching and effect cleanup."
order: 31
source: "docs/guide/31-reactivity.md"
description: "Computed signals and effects — derived values, batching and effect cleanup."
---

Use a signal for editable state, a computed value for a calculation, and
an effect for work such as logging that should follow state changes.

```runescript
package main;
use "rune:dom";

public Element CanvasSize() {
    Signal<int> width = signal(4);
    Signal<int> height = signal(3);
    Computed<int> area = computed(() => width() * height());

    dom.effect(() => {
        trace(area());
        dom.onCleanup(() => trace("release"));
    });

    private void resize() {
        dom.batch(() => {
            width.set(8);
            height.set(6);
        });
    }

    template {
        <section>
            <p>{{ width() }} × {{ height() }} = {{ area.get() }}</p>
            <button type="button" onclick={{ resize }}>Resize</button>
        </section>
    }
}

protected int main() {
    dom.renderApp(CanvasSize, "#app");
    return 0;
}
```

The first render shows **4 × 3 = 12** and prints 12. Resize prints
`release` and 48 and displays **8 × 6 = 48**. The effect observes the
final size. A second click changes nothing. Unmounting prints `release`
one last time.

## Rules

- `computed(fn)` and `dom.computed(fn)` take a zero-argument function
  returning a number, string or boolean. The result is `Computed<T>`.
  Read it with `value()` or `value.get()`. Calling `set` is a type error.
- The calculation runs immediately and tracks the signals it reads.
  Each run replaces its dependencies. Unchanged results suppress
  downstream notifications. Keep calculations free of side effects.
- `dom.effect(fn)` runs immediately. Later runs follow derived calculations
  and DOM bindings. Use `dom.onMount` for work requiring an attached node.
  Use `dom.onCleanup(fn)` inside the effect to release resources on each
  rerun. Registering cleanup outside an effect raises `ASX-RUN-010`.
- `dom.batch(fn)` defers notifications until the outer batch finishes.
  Reading a computed value during a batch can recalculate it early.
  `dom.untrack(fn)` runs a void callback without subscribing to values it
  reads. For example, `dom.untrack(() => trace(height()))` inside an
  effect logs height without making it a dependency.
- Create computed values and effects in a component scope. Nested functions
  can capture signals, computed cells and element references. Arrays and
  mutable collections are outside this API. Do not create feedback loops
  by writing an effect's own inputs.

Try `runescript init web --template dashboard tasks` to see a second example.
