# Browser applications and web builds

Use the browser target for HTML and SVG components. For a Raylib canvas, use the graphics WASM path in [targets](targets.md). Follow the project's existing manifest, entry, assets, and component layout.

## Component contract

```rsc
package main;
use "rune:dom";

public Element Counter() {
    Signal<int> count = signal(0);
    Computed<int> doubled = computed(() => count() * 2);

    template {
        <main>
            <p>Double {{ doubled() }}</p>
            <button type="button" onclick={{ () => count.set(count() + 1) }}>Add</button>
        </main>
    }
}

protected int main() {
    dom.renderApp(Counter, "#app");
    return 0;
}
```

Import `rune:dom` in each file that uses templates, `Element`, or reactive types. A component returns `Element` and its final statement forms one root element with `template { ... }`. Pass the component function to `dom.renderApp`. Keep the page's rendered selector consistent with the mount element. Include an explicit `type` for buttons inside forms when they should not submit.

## Signals, bindings, and structure

- Store editable values in `Signal<T>`, read with `cell()` or `cell.get()`, and update via `cell.set(value)`. Use `Computed<T>` for pure derived values and `dom.effect` for side effects. Read dependencies inside the tracked computation. Batch related writes with `dom.batch`. Use `dom.untrack` to read outside dependency tracking when necessary.
- Ordinary state does not gain closure capture. Nested handlers can capture component signals, computed cells, element refs, and reactive collections. Use `SignalArray<T>`, `SignalMap<K, V>`, and `SignalSet<T>` when mutation should trigger rendering. Construct them with the corresponding `dom.signal*` and an explicit destination type. Updating a field directly inside a stored object does not notify the collection; publish the changed value.
- Use checked text interpolation `{{ expression }}`, typed attributes, `$if (...) ... $endif`, and `$foreach (T item in items; key item.id) ... $endforeach` where stable identity matters. Keep the key stable and unique. For a typed child component use the syntax and prop contract in the composition guide.
- Event attributes use `onclick={{ handler }}` or a suitable lambda. A handler is a void function with zero arguments or one compatible event type. Use refs for controls scoped to a component. `bind:value={{ text }}` and `bind:checked={{ flag }}` require writable string and bool signals respectively. Avoid duplicate owners of the same property.
- Use `dom.onMount` for work needing attached nodes, `dom.onDestroy` for owned resources, and `dom.onCleanup` for a resource belonging to an effect run. Use the scheduler, browser modules, and router's documented lifecycle rather than attaching unmanaged document listeners.
- Templates check HTML/SVG tags, namespaces and attributes and escape text. Use the documented trusted-fragment API where a task calls for rendered markup. Use `class:`, `style:`, scoped CSS, or shared styles according to the existing project. Keep URL handling and style dependencies testable in the target environment.

## Build and review

- For a new project use `runescript init web --template minimal <new-dir>` or the applicable dashboard, docs, or desktop starter. An existing project should keep its manifest.
- For a multi-page project, `runescript.web.json` can map output pages to entry sources, for example `{"pages":{"index.html":"home.rsc","about/index.html":"about.rsc"}}`. Use project-relative paths. Sites can also contain static content and shared public assets. Refer to working examples for advanced page options.
- `runescript dev [entry]` serves development builds. `runescript build --target web -o "$scratch/site" PROJECT` materializes production output. Use a fresh output directory. `--analyze` reports module dependencies and file sizes, `--extract-css` emits styles, and `--split-routes` is useful when the route configuration supports splitting.
- Match navigation mode to deployment. History mode needs host fallback for deep links. Preview serves built files without such a fallback. For static content, check prerendered HTML and hydration needs independently of development rendering.
- `runescript test --browser PROJECT` is a smoke test for configured application pages. Exercise actual interactions, navigation, and cleanup when those are affected. Report if a local listener or browser dependency prevented running an interactive check.

Use [web templates](../../../docs/guide/15-web-pages.md), [events](../../../docs/guide/28-browser-events.md), [refs](../../../docs/guide/29-element-refs.md), [lifecycle](../../../docs/guide/30-lifecycle.md), [reactivity](../../../docs/guide/31-reactivity.md), [collections](../../../docs/guide/32-collections.md), [composition](../../../docs/guide/33-composition.md), [forms](../../../docs/guide/34-bindings.md), [browser APIs](../../../docs/guide/35-browser-apis.md), [routing](../../../docs/guide/37-routing.md), [scheduling](../../../docs/guide/41-scheduling.md), [static generation](../../../docs/guide/45-static-generation.md), [styling](../../../docs/guide/46-styling.md), and [web CLI](../../../docs/guide/47-web-cli.md) for exact forms. Look for runnable examples under `examples/web/`, `examples/web-platform/`, `examples/browser/`, `examples/multi-page/`, and `examples/static-docs/`.
