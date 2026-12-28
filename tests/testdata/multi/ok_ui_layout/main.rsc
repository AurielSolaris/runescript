package app;
use "rune:ui" as view;
use "ui" as projectUI;

private view.Node fixedBox(int width, int height) {
    return view.box(view.options(view.fixed(width), view.fixed(height)));
}

private void printBounds(view.LayoutResult frame) {
    for (int i = 0; i < frame.bounds.length; i++) {
        view.Bounds bounds = frame.bounds[i];
        trace(bounds.x, bounds.y, bounds.width, bounds.height, bounds.parent);
    }
}

protected int main() {
    trace(projectUI.fixed(5));

    view.LayoutOptions panel = view.options(view.fit(0, 100), view.grow(0, 100));
    panel.padding = 1;
    panel.crossAlign = view.end();
    view.LayoutOptions outer = view.options(view.grow(0, 100), view.grow(0, 100));
    outer.gap = 1;
    outer.crossAlign = view.center();
    view.Node root = view.row(outer, [
        view.column(panel, [fixedBox(8, 3), fixedBox(2, 2)]),
        view.box(view.options(view.grow(0, 6), view.fixed(4))),
        view.box(view.options(view.grow(0, 100), view.percent(5000, 0, 100)))
    ]);
    printBounds(view.layout(root, 29, 10));

    view.Node narrow = view.row(outer, [
        view.column(panel, [fixedBox(8, 3)]),
        view.column(panel, [fixedBox(4, 3)])
    ]);
    printBounds(view.layout(narrow, 12, 10));

    view.Dimension invalid = view.percent(10001, 0, 100);
    view.LayoutResult rejected = view.layout(view.box(view.options(invalid, invalid)), 10, 10);
    trace(rejected.error, rejected.bounds.length);
    view.Node painted = view.row(view.options(view.fixed(2), view.fixed(1)), [
        view.background(fixedBox(1, 1), view.rgba(255, 0, 0, 255)),
        view.background(fixedBox(1, 1), view.rgba(0, 200, 0, 128))
    ]);
    view.PixelFrame pixels = view.renderRGBA(painted, 2, 1, view.rgba(0, 0, 100, 255));
    trace(pixels.error == "", pixels.rgba.length);
    trace(pixels.rgba[0], pixels.rgba[1], pixels.rgba[2], pixels.rgba[3]);
    trace(pixels.rgba[4], pixels.rgba[5], pixels.rgba[6], pixels.rgba[7]);
    return 0;
}
