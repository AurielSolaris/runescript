---
section: "Guide"
title: "Reactive arrays, maps and sets"
summary: "typed collection mutations and iteration."
order: 32
source: "docs/guide/32-collections.md"
description: "Reactive arrays, maps and sets — typed collection mutations and iteration."
---

Import `rune:dom` and declare an explicit destination type. Each constructor
creates an empty collection. A read inside a template, effect or computed
signal subscribes that computation to the collection.

```runescript
package tasks;
use "rune:dom";

public Element Tasks() {
    SignalArray<string> tasks = dom.signalArray();
    SignalMap<string, int> totals = dom.signalMap();
    SignalSet<string> tags = dom.signalSet();

    private void add() {
        dom.batch(() => {
            tasks.push("New task");
            totals.set("open", tasks.size());
            tags.add("work");
        });
    }

    template {
        <main>
            <button onclick={{ add }}>Add</button>
            <p>{{ totals.get("open", 0) }} open tasks, {{ tags.size() }} tags</p>
            <ul>
                $foreach (string task in tasks)
                    <li>{{ task }}</li>
                $endforeach
            </ul>
        </main>
    }
}

protected int main() {
    dom.renderApp(Tasks, "#app");
    return 0;
}
```

Click Add twice. The list shows two tasks and the count shows one tag.
The same tag can only be present once.

| Type | Operations |
|---|---|
| All collections | `size()`, `clear()`, `values()` |
| `SignalArray<T>` | `push(value)`, `get(index)`, `set(index, value)`, `move(from, to)`, `removeAt(index)` |
| `SignalMap<K, V>` | `set(key, value)`, `get(key, fallback)`, `has(key)`, `remove(key)`, `keys()` |
| `SignalSet<T>` | `add(value)`, `has(value)`, `remove(value)` |

Array indices start at zero. Both positions in a move must exist. An
invalid position raises `ASX-RUN-010`. Map keys and set entries can be
numbers, strings, characters or booleans. Array elements and map values
can also be structs or class instances. Passing the wrong type is a
compile-time error.

Iteration reads a snapshot of the values in order. Use `keys()` to iterate
map keys. Editing an array returned by `values()` leaves the collection
unchanged. Updating a field of a stored object does not notify the
collection. Use a replacement value to trigger a change.

Tracking the whole collection means a change can rebuild the entire
`$foreach` region. There is no keyed reconciliation yet. Use
[batching](reactivity.html) for related mutations. See the
[notebook example](https://github.com/AurielSolaris/runescript/tree/main/examples/web-platform/) for a complete project.
