# Native application UI with rune:ui

Import `rune:ui` and end a function returning `ui.Node` with `template { … }`. The template uses the same tag and interpolation syntax as RuneScript's web templates. The compiler lowers it to typed component calls. The shared RuneScript layout engine and renderer produce the pixels for an app.

```rsc
package sample;
use "rune:ui";

private ui.Node Card(string name) {
    template {
        <Column css="
            Column { padding: 6px; gap: 3px; font-family: sans-serif; }
            .label { color: #dbeafe; font-family: monospace; }
        ">
            <Text class="label">{{ name }}</Text>
            <Box style="width: 36px; height: 8px; border-radius: 4px; background: #4ad;" />
        </Column>
    }
}

protected int main() {
    ui.LayoutResult result = ui.layout(Card("Workspace"), 160, 60);
    trace(result.bounds.length);
    return 0;
}
```

Save the example as `card.rsc` and run `runescript run card.rsc`. It prints `3` for the root and its two children. Use `{{ SomeComponent(args) }}` to include a `ui.Node` from another function. Template component names use PascalCase. The corresponding procedural constructors use lower camel case.

| Template tag | Constructor | Behavior |
| --- | --- | --- |
| `Column`, `Row` | `ui.column`, `ui.row` | Place children on the vertical or horizontal axis. |
| `Box` | `ui.overlay` | Stack children in paint order. `ui.box` creates an empty leaf. |
| `Text` | `ui.text` | Render one line from a text child or `text` attribute. |
| `TextField`, `OutlinedTextField` | `ui.textField`, `ui.outlinedTextField` | Render an editable single-line field bound to `value={{ state }}`, where `state` is a `ui.TextState`. |
| `Button`, `IconButton` | `ui.button`, `ui.iconButton` | Activate a typed `void()` callback from `onClick={{ handler }}`. A button accepts a label. An icon button takes an `icon` glyph string. |
| `LazyColumn`, `LazyRow` | `ui.lazyColumn`, `ui.lazyRow` | Clip and render the visible window of an indexed list. Provide `count`, `first`, `visible`, and an `item` callback of type `ui.Node(int)`. Use `ui.scrollIndex` to clamp a changed start index and rebuild the tree. |

## Stylesheets

Write a literal `css` attribute on the template root, or a literal `style` attribute on any component. Stylesheet selectors support tag names, classes, IDs, compounds, selector lists, and descendant matching. Standard specificity and source order resolve competing rules. Inline declarations win over the stylesheet. Text color, family, and size inherit through template nesting. The compiler reports unsupported declarations and selectors.

| Area | Supported properties |
| --- | --- |
| Size | `width`, `height`, `min-width`, `min-height`, `max-width`, `max-height`. Width and height accept whole `px`, percentages, `auto`, or `fit-content`. |
| Layout | `display: flex` on `div`, `flex-direction`, `flex-grow` of 0 or 1, uniform `padding`, `gap`, `justify-content`, `align-items`, and `overflow: hidden` or `visible`. Alignment accepts start, center, and end. |
| Paint | `background` or `background-color`, `color`, and a uniform `border-radius`. Colors accept hex RGB or RGBA, black, white, and transparent. |
| Text | `font-family` accepts `sans-serif` or Open Sans, and `monospace` or JetBrains Mono. `font-size` accepts whole pixels. The bundled faces use grayscale anti-aliasing and cover printable ASCII. Other characters use a replacement glyph. [Font notices](../../stdlib/ui/licenses/README.md) |

## Desktop presentation and input

Run the [interactive workspace](../../examples/ui/desktop.rsc) on Linux from the repository root.

```sh
CGO_ENABLED=1 go run -tags runescript_ui_gl ./cmd/runescript run examples/ui/desktop.rsc
```

The same app builds for Linux x86-64 and x86. The desktop host loads the system OpenGL and X11 libraries when the window opens and raises `Error` if it cannot initialize the display. See the [system packages and native build commands](../../examples/ui/README.md#linux-opengl-preview).

For an event loop, render the node with `ui.renderRGBA`. Pass its bytes to `desktop.frame` and decode the returned event with `ui.inputEvent`. A pointer event can use `ui.controlAt` and `ui.activate` to invoke a button, or `ui.textState` and `ui.focusText` to focus a text field. Apply `ui.insertText` and `ui.deleteText` to focused state. `ui.scrollAxisAt` identifies a lazy list under a wheel event. Rebuild the node after state changes. Close the window with Escape or the window manager.

The desktop input path supports printable ASCII entry, Backspace, Enter, Tab, primary clicks and the wheel. The demo assigns Tab behavior and list window sizes in RuneScript. The headless layout and pixel APIs also run in generated JavaScript and the Go WASM runner. Browser Canvas presentation is planned.
