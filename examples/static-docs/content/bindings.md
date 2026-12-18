---
section: "Guide"
title: "Form bindings"
summary: "two-way text and checkbox bindings."
order: 34
source: "docs/guide/34-bindings.md"
description: "Form bindings — two-way text and checkbox bindings."
---

```runescript
package main;
use "rune:dom";

public Element Draft() {
    Signal<string> text = signal("");
    Signal<bool> show = signal(true);
    template {
        <div>
            <textarea bind:value={{ text }}></textarea>
            <label><input type="checkbox" bind:checked={{ show }}>Preview</label>
            $if (show())
                <output>{{ text() }}</output>
            $endif
            <button type="button" onclick={{ () => text.set("") }}>Clear</button>
        </div>
    }
}

protected int main() {
    dom.renderApp(Draft, "#app");
    return 0;
}
```

Typing updates the preview. Clear resets both the textarea and the output.
Unchecking Preview hides the output without losing the draft.
Use a string signal for `bind:value` on text inputs and textareas, and a
boolean signal for `bind:checked` on checkboxes. A mismatched signal is a
compile error. Setting the same property with a second attribute is also
an error. Bindings listen for input events. Programmatic edits should
update the signal. Select controls and file uploads have no binding API yet.
