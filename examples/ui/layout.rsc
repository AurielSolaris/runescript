package demo;
use "rune:ui";

protected int main() {
    ui.LayoutOptions row = ui.options(ui.fixed(200), ui.fixed(80));
    row.padding = 10;
    row.gap = 10;
    row.crossAlign = ui.center();
    ui.Node root = ui.row(row, [
        ui.box(ui.options(ui.fixed(40), ui.fixed(20))),
        ui.box(ui.options(ui.percent(2500, 0, 200), ui.fixed(20))),
        ui.box(ui.options(ui.grow(0, 200), ui.fixed(20)))
    ]);
    ui.LayoutResult frame = ui.layout(root, 200, 80);
    if (frame.error != "") {
        trace(frame.error);
        return 1;
    }
    for (int i = 1; i < frame.bounds.length; i++) {
        ui.Bounds box = frame.bounds[i];
        trace(box.x, box.y, box.width, box.height);
    }
    return 0;
}
