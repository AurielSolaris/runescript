---
section: "Guide"
title: "Animation and scheduling"
summary: "timers, animation frames and automatic cancellation."
order: 34
source: "docs/guide/41-scheduling.md"
description: "Animation and scheduling — timers, animation frames and automatic cancellation."
---

`rune:scheduler` schedules browser work owned by the current component
or effect. Each call returns a `void()` cancellation function. Calling
it again is safe. Disposal cancels pending work automatically.

```runescript
package main;
use "rune:dom";
use "rune:scheduler";

public Element Clock() {
    Signal<int> ticks = signal(0);
    dom.onMount(() => {
        scheduler.interval(1000, () => ticks.set(ticks() + 1));
    });
    template {
        <section>
            <output>{{ ticks() }}</output>
            <button type="button" onclick={{ () => dom.unmount("#app") }}>Stop</button>
        </section>
    }
}

protected int main() {
    dom.renderApp(Clock, "#app");
    return 0;
}
```

The display starts at zero and increments approximately once per second.
Stop removes the clock and cancels the interval.

| Call | Callback |
| --- | --- |
| `scheduler.timeout(ms, fn)` | `void()` once after an integer delay in milliseconds |
| `scheduler.interval(ms, fn)` | `void()` repeatedly with an integer delay in milliseconds |
| `scheduler.frame(fn)` | `void(float64)` once before a repaint, with a browser timestamp in milliseconds |

A frame callback may request another frame. Completed one-shot tasks
release their cancellation handles. To cancel early in the creating scope,
store the result as `void() cancel = scheduler.timeout(500, fn);` and call
`cancel();`. Ordinary event handlers lack a render scope. For a timer that
starts on a click, change a signal in the handler and create the task
inside a [tracked effect](reactivity.html). Scheduling outside a live
scope raises `ASX-RUN-010`. Browser timing can vary in background tabs.
