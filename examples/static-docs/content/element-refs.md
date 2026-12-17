---
section: "Guide"
title: "Element references"
summary: "checked access, focus, scrolling and pointer capture."
order: 29
source: "docs/guide/29-element-refs.md"
description: "Element references — checked access, focus, scrolling and pointer capture."
---

A reference belongs to one live element. The button below focuses its
sibling input, even if several instances of the component are mounted.

```runescript
package main;
use "rune:dom";

public Element Search() {
    ElementRef field = dom.ref();
    private void focus() {
        if (field.ready()) {
            field.get().focus();
        }
    }
    template {
        <div><input ref={{ field }}><button type="button" onclick={{ focus }}>Focus</button></div>
    }
}

protected int main() {
    dom.renderApp(Search, "#app");
    return 0;
}
```

Before connection and after removal, `ready()` returns false. Calling
`get()` then or attaching the same reference twice raises `ASX-RUN-010`.
Nested functions can capture a reference. References currently return
the general Element type. Use methods supported by the underlying node,
including `focus()`, `blur()`, `click()`, `scrollIntoView()`,
`setPointerCapture(id)` and `releasePointerCapture(id)`.

For a document-wide lookup, `dom.focus(selector)` reports whether focus
landed on the first match. `dom.scrollIntoView(selector)` reports whether
it requested scrolling. Both return false when there is no match.

## Method reference

| Method | Result | When to use it |
| --- | --- | --- |
| `ref.ready()` | `bool` | Check whether the reference points to a connected node, for example inside a conditional view. |
| `ref.get()` | `Element` | Access the node after mounting. Recheck after a conditional or route change. |
| `element.focus()` | `void` | Move focus to a focusable control. |
| `element.blur()` | `void` | Remove focus from the control. |
| `element.click()` | `void` | Invoke the browser's click behavior. |
| `element.scrollIntoView()` | `void` | Request scrolling to the element. |
| `element.setPointerCapture(id)` | `void` | Capture the active pointer using its integer ID. |
| `element.releasePointerCapture(id)` | `void` | Release capture for that pointer. |

Use a separate reference for each simultaneously mounted node. To focus
on first display, register `dom.onMount(() => field.get().focus())` in
the component. See [pointer capture](browser-events.html) for a complete
example using the listener's current target.
