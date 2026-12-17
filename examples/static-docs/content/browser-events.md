---
section: "Guide"
title: "Typed browser events"
summary: "keyboard, mouse, pointer and form handlers."
order: 28
source: "docs/guide/28-browser-events.md"
description: "Typed browser events — keyboard, mouse, pointer and form handlers."
---

Run `runescript dev examples/browser/main.rsc` to try the [terminal example](https://github.com/AurielSolaris/runescript/blob/main/examples/browser/main.rsc).
Enter a command, then use Up to recall it and Down to restore your draft.
Ctrl+L clears the output. Entering `help` opens the documentation route.

```runescript
package main;
use "rune:dom";
use "rune:events";

public Element Search() {
    Signal<string> query = signal("");
    private void input(InputEvent event) {
        query.set(event.value);
    }
    template {
        <label>Search <input oninput={{ input }}><output>{{ query() }}</output></label>
    }
}

protected int main() {
    dom.renderApp(Search, "#app");
    return 0;
}
```

Each edit updates the output as text. Handler functions return `void`.
Zero arguments still work. With one argument, use `Event` or the matching
type below. Event types are available with `rune:dom` or `rune:events`.

| Attributes | Type | Selected fields |
| --- | --- | --- |
| oninput, onchange, onbeforeinput | InputEvent | value, checked, selectionStart, selectionEnd |
| onkeydown, onkeyup, onkeypress | KeyboardEvent | key, code, repeat, isComposing |
| onclick, ondblclick, mouse events | MouseEvent | clientX, clientY, button, buttons |
| pointer events | PointerEvent | pointerId, pointerType, pressure, mouse fields |
| onwheel | WheelEvent | deltaX, deltaY, deltaZ, mouse fields |
| onfocus, onblur, onfocusin, onfocusout | FocusEvent | common fields |
| onsubmit | SubmitEvent | common fields |

Common fields include `type`, `timeStamp`, `target`, `currentTarget`,
`bubbles`, `cancelable` and `defaultPrevented`. Use `currentTarget` during
dispatch. Keyboard and mouse handlers can read `ctrlKey`, `altKey`,
`shiftKey` and `metaKey`. Pointer and wheel attributes also accept a
MouseEvent handler. Other supported event attributes accept Event.

Call `event.preventDefault()`, `event.stopPropagation()` or
`event.stopImmediatePropagation()` during dispatch. Passing a KeyboardEvent
handler to `onclick` produces a type mismatch naming MouseEvent.
Input fields read the live target. Missing selections return -1, missing
values return an empty string and missing checked state returns false.
The template listener API uses browser defaults for capture and passive mode.

To run the browser tests, set `RUNE_CHROME` to a Chromium executable and run
`go test ./tests -run TestBrowser -count=1`.

## Field types

| Available on | Fields and types |
| --- | --- |
| All events | `string type`, `float64 timeStamp`, `Element target`, `Element currentTarget`, `bool defaultPrevented`, `bool cancelable`, `bool bubbles` |
| InputEvent | `string value`, `bool checked`, `int selectionStart`, `int selectionEnd` |
| KeyboardEvent | `string key`, `string code`, `bool repeat`, `bool isComposing` |
| KeyboardEvent, MouseEvent, PointerEvent, WheelEvent | Boolean `altKey`, `ctrlKey`, `metaKey`, `shiftKey` |
| MouseEvent, PointerEvent, WheelEvent | `float64` coordinates `clientX`, `clientY`, `pageX`, `pageY`, `screenX`, `screenY` and integers `button`, `buttons` |
| PointerEvent | `int pointerId`, `string pointerType`, `float64 pressure` |
| WheelEvent | `float64 deltaX`, `float64 deltaY`, `float64 deltaZ` |

`target` identifies the source. `currentTarget` is the element with the
listener. Use the latter for pointer capture when the press might land
on a child. The following button displays the latest horizontal coordinate
and continues receiving moves while the active pointer is outside it.

```runescript
package main;
use "rune:dom";
use "rune:events";

public Element Pad() {
    Signal<float64> x = signal(0.0);
    private void start(PointerEvent e) {
        e.currentTarget.setPointerCapture(e.pointerId);
        x.set(e.clientX);
    }
    private void move(PointerEvent e) {
        if (e.buttons != 0) {
            x.set(e.clientX);
        }
    }
    private void finish(PointerEvent e) {
        e.currentTarget.releasePointerCapture(e.pointerId);
    }
    template {
        <button type="button" onpointerdown={{ start }} onpointermove={{ move }} onpointerup={{ finish }}>
            Horizontal position {{ x() }}
        </button>
    }
}

protected int main() {
    dom.renderApp(Pad, "#app");
    return 0;
}
```

Call `preventDefault()` to cancel a cancelable browser action such as
form submission. `stopPropagation()` prevents further propagation to
other elements. `stopImmediatePropagation()` also stops later listeners
on the same element. All three take no arguments and return `void`.

## Listener options

Append `.capture`, `.once` or `.passive` to a standard event attribute.
For example, `onclick.capture.once={{ handle }}` runs during capture and
removes itself after one call. A passive listener promises that it will
not cancel the default action. Use `onwheel.passive` for observations.
Repeated or unknown options fail during template checking. The runtime
removes listeners on disposal with the same capture setting.

| Additional type | Attributes and fields |
| --- | --- |
| UIEvent | Accepts keyboard, input, focus, touch and mouse-family events with common fields. |
| TouchEvent | Touch start, move, end and cancel. Integer `touchCount`, `changedTouchCount` and modifier flags. |
| DragEvent | Drag events and drop. Includes mouse fields. |
| ClipboardEvent | Copy, cut and paste. Read `text` for available plain text or an empty string. |
| AnimationEvent | Animation start, iteration, end and cancel. Read `animationName`, `pseudoElement` and `float64 elapsedTime`. |
| TransitionEvent | Transition run, start, end and cancel. Read `propertyName`, `pseudoElement` and `float64 elapsedTime`. |
| ErrorEvent | `onerror` exposes `message` and `filename` as strings. Resource errors may have neither and return empty strings. |
| CustomEvent | `on:name` accepts a custom event with string `detail`. |

## Custom events

```runescript
package main;
use "rune:dom";
use "rune:events";

public Element Notice() {
    Signal<string> message = signal("");
    private void send(MouseEvent event) {
        if (dom.dispatch(event.currentTarget, "saved", "Draft saved")) {
            trace("Delivered");
        }
    }
    template {
        <section on:saved={{ (CustomEvent e) => message.set(e.detail) }}>
            <button type="button" onclick={{ send }}>Save</button>
            <output>{{ message() }}</output>
        </section>
    }
}

protected int main() {
    dom.renderApp(Notice, "#app");
    return 0;
}
```

The button sends a bubbling, cancelable browser event named `rune:saved`.
The section displays “Draft saved”. `dom.dispatch(element, name, detail)`
returns false if a listener canceled the event. Use the unprefixed name
in RuneScript. Listener modifiers are for standard event attributes.
