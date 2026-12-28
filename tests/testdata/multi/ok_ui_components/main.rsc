package app;
use "rune:ui" as view;

private class State {
    public view.TextState nameField;
    public view.TextState note;
    public int clicks;
    public int requests;

    public State() {
        this.nameField = new view.TextState("A");
        this.note = new view.TextState("");
        this.clicks = 0;
        this.requests = 0;
    }

    public void click() { this.clicks += 1; }

    public view.Node entry(int index) {
        this.requests += 1;
        return view.text(view.options(view.fixed(10), view.fixed(10)), (string)index);
    }
}

private view.Node Screen(State data) {
    template {
        <Column css="
            Button {background: #111; width: 10px; height: 10px;}
            .active {background: #f00;}
            #chosen {background: #0f0;}
            Column #chosen {background: #00f;}
            .active {background: #aaa;}
            .path {height: 10px; width: 100%; gap: 2px;}
            TextField, OutlinedTextField {height: 10px; flex-grow: 1;}
        ">
            <Box style="height: 10px; width: 20px">
                <Button id="chosen" class="active" text="" onClick={{ data.click }} />
                <IconButton icon="+" style="width: 4px; height: 4px; background: #f13"
                    onClick={{ data.click }} />
            </Box>
            <Row class="path">
                <TextField value={{ data.nameField }} />
                <OutlinedTextField value={{ data.note }} />
            </Row>
            <LazyColumn count={{ 30 }} first={{ 5 }} visible={{ 2 }} item={{ data.entry }} />
            <LazyRow count={{ 30 }} first={{ 12 }} visible={{ 1 }} item={{ data.entry }} />
            <Text style="font-size: 7px; color: #fff">{{ "End" }}</Text>
        </Column>
    }
}

protected int main() {
    State data = new State();
    view.Node root = Screen(data);
    view.LayoutResult arranged = view.layout(root, 26, 64);
    trace(arranged.error == "", arranged.bounds.length, data.requests);
    trace(arranged.bounds[5].width, arranged.bounds[6].width);
    trace(view.activate(view.controlAt(root, 26, 64, 0, 0)), data.clicks);
    view.TextState field = view.textState(view.controlAt(root, 26, 64, 1, 11));
    view.insertText(field, "da");
    view.deleteText(field);
    trace(data.nameField.value, data.note.value == "");
    trace(view.scrollAxisAt(root, 26, 64, 0, 21), view.scrollIndex(5, -20, 30, 2));
    trace(view.scrollAxisAt(root, 26, 64, 0, 41), view.scrollIndex(25, 20, 30, 1));
    view.PixelFrame frame = view.renderRGBA(root, 26, 64, view.rgba(0, 0, 0, 255));
    int pixel = (4 * 26 + 8) * 4;
    trace(frame.error == "", frame.rgba[pixel], frame.rgba[pixel + 1], frame.rgba[pixel + 2]);
    view.InputEvent wheel = view.inputEvent("scroll 2 12 -1");
    trace(wheel.kind, wheel.x, wheel.y, wheel.step);
    return 0;
}
