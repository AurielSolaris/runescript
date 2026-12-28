package app;
use "rune:ui";

private ui.Node Card(int index) {
    trace(index);
    return ui.box(ui.options(ui.fixed(2), ui.fixed(1)));
}

private ui.Node Window(int first, int visible) {
    template {
        <LazyRow count={{ 1000000 }} first={{ first }} visible={{ visible }} item={{ Card }}
            style="height: 1px; gap: 1px;" />
    }
}

protected int main() {
    ui.Node window = Window(999998, 8);
    ui.LayoutResult sizes = ui.layout(window, 12, 1);
    trace(sizes.bounds.length, sizes.bounds[2].x);
    trace(ui.scrollIndex(999998, 200, 1000000, 8));
    ui.TextState state = new ui.TextState("Aé");
    ui.TextState focused = ui.focusText(ui.TextState.null, state);
    ui.deleteText(focused);
    ui.insertText(focused, "!");
    trace(focused.value, focused.focused);
    trace(ui.inputEvent("text  ").value == " ");
    return 0;
}
