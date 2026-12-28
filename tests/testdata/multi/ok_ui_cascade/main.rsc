package app;
use "rune:ui";

private ui.Node Panel() {
    template {
        <div css="
            div { display: flex; padding: 1px; gap: 1px; }
            Box { width: 3px; height: 2px; background: #111; }
            .item, .other { background: #f00; }
            div .item { background: #0f0; }
            #primary { background: #00f; }
            .item { background: #fff; }
        ">
            <Box id="primary" class="item" />
            <Box class="item" style="background: #fa0;" />
        </div>
    }
}

protected int main() {
    ui.Node scene = Panel();
    ui.LayoutResult view = ui.layout(scene, 15, 4);
    trace(view.bounds[1].x, view.bounds[1].y, view.bounds[2].x, view.bounds[2].y);
    ui.PixelFrame frame = ui.renderRGBA(scene, 15, 4, ui.rgba(0, 0, 0, 255));
    trace(frame.rgba[64], frame.rgba[65], frame.rgba[66]);
    trace(frame.rgba[80], frame.rgba[81], frame.rgba[82]);
    return 0;
}
