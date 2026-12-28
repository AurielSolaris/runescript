package app;
use "rune:ui";

private void action() { trace("action"); }

private ui.Node Frame() {
    template {
        <Box>
            <Box style="width: 4px; height: 5px; overflow: hidden;">
                <Button style="width: 8px; height: 4px; background: #f00; border-radius: 0;"
                    onClick={{ action }}>A</Button>
            </Box>
        </Box>
    }
}

protected int main() {
    ui.Node scene = Frame();
    ui.PixelFrame frame = ui.renderRGBA(scene, 10, 10, ui.rgba(0, 0, 0, 255));
    trace(frame.rgba[12], frame.rgba[16]);
    trace(ui.activate(ui.controlAt(scene, 10, 10, 2, 2)));
    trace(ui.activate(ui.controlAt(scene, 10, 10, 5, 2)));
    return 0;
}
