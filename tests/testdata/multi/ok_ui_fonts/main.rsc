package app;
use "rune:ui";

private ui.Node Labels() {
    template {
        <Column css="
            Column { font-size: 14px; color: #fff; }
            .mono { font-family: 'JetBrains Mono'; }
            .sans { font-family: 'Open Sans'; }
        ">
            <Text class="mono">iii</Text>
            <Text class="mono">WWW</Text>
            <Text class="sans">iii</Text>
            <Text class="sans">WWW</Text>
        </Column>
    }
}

private bool antialiased(ui.PixelFrame frame) {
    for (int i = 0; i < frame.rgba.length; i += 4) {
        if (frame.rgba[i] > 0 && frame.rgba[i] < 255) { return true; }
    }
    return false;
}

private ui.Node ScaleSamples() {
    template {
        <Row style="color: #fff">
            <Text style="width: 35px; height: 52px; font-size: 7px">Aa</Text>
            <Text style="width: 55px; height: 52px; font-size: 37px">A</Text>
        </Row>
    }
}

protected int main() {
    ui.Node labels = Labels();
    ui.LayoutResult sizes = ui.layout(labels, 90, 75);
    trace(sizes.bounds[1].width == sizes.bounds[2].width);
    trace(sizes.bounds[3].width < sizes.bounds[4].width);
    ui.PixelFrame frame = ui.renderRGBA(labels, 90, 75, ui.rgba(0, 0, 0, 255));
    trace(frame.error == "", antialiased(frame));
    ui.PixelFrame scales = ui.renderRGBA(ScaleSamples(), 90, 60, ui.rgba(0, 0, 0, 255));
    bool small = false;
    bool large = false;
    for (int i = 0; i < scales.rgba.length; i += 4) {
        if (scales.rgba[i] > 0 && scales.rgba[i] < 255) {
            if ((i / 4) % 90 < 35) { small = true; } else { large = true; }
        }
    }
    trace(scales.error == "", small, large);
    return 0;
}
