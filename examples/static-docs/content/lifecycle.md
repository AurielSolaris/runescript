---
section: "Guide"
title: "Component lifecycle"
summary: "mount callbacks, unmounting and cleanup."
order: 30
source: "docs/guide/30-lifecycle.md"
description: "Component lifecycle — mount callbacks, unmounting and cleanup."
---

```runescript
package main;
use "rune:dom";

public Element Panel() {
    dom.onMount(() => trace("mounted"));
    dom.onDestroy(() => trace("closed"));
    template {
        <button type="button" onclick={{ () => dom.unmount("#app") }}>Close</button>
    }
}

protected int main() {
    dom.renderApp(Panel, "#app");
    return 0;
}
```

The mount callback runs in a microtask after synchronous insertion. Closing
the panel prints `closed` and removes the button. Disposal before the
microtask cancels the mount callback. Register hooks while building a
component. Calling them outside a render scope raises `ASX-RUN-010`.

Unmounting or replacing a RuneScript root disposes owned subscriptions,
template listeners and refs. Removed conditional and list branches also
release their resources. Destroy callbacks run during disposal in reverse
registration order. Use `dom.unmount(selector)` to remove a mounted root.
It returns false for an unknown root. External DOM removal bypasses cleanup.

## Ordering and ownership

| Callback | When it runs |
| --- | --- |
| `dom.onMount(fn)` | Once in a microtask after synchronous construction. Can create [scheduled tasks](scheduling.html). |
| `dom.onUpdate(fn)` | In a microtask after a tracked descendant binding reruns. Multiple updates in the same turn share a notification. |
| `dom.nextTick(fn)` | Once in a microtask. If registered during rendering, disposal cancels it. |
| `dom.onCleanup(fn)` | Before the enclosing effect reruns and when it is disposed. |
| `dom.onDestroy(fn)` | During disposal of the registering scope, after child scopes release their resources. |

Each callback takes no arguments and returns `void`. Register hooks at
the top of a component so they belong to that component. The runtime
cancels pending mount and update notifications for removed branches.
An event handler can use `dom.nextTick` outside a render scope. In that
case check `ref.ready()` before using a reference in the callback.

```runescript
package main;
use "rune:dom";

public Element Log() {
    Signal<int> lines = signal(0);
    ElementRef end = dom.ref();
    dom.onUpdate(() => {
        if (end.ready()) {
            end.get().scrollIntoView();
        }
    });
    private void append() {
        lines.set(lines() + 1);
        dom.nextTick(() => trace(lines()));
    }
    template {
        <div>
            <button type="button" onclick={{ append }}>Append</button>
            <p ref={{ end }}>Lines {{ lines() }}</p>
        </div>
    }
}

protected int main() {
    dom.renderApp(Log, "#app");
    return 0;
}
```

Clicking Append updates the text, requests scrolling and prints the
current count. Avoid writing back to the same signal in an update hook.
See [effects](reactivity.html) for cleanup that follows a dependency.
