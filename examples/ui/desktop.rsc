package demo;
use "rune:ui";
use "rune:ui/desktop";

private ui.Node Topic(int index) {
    template {
        <Text style="width: 100%; height: 23px; padding: 5px;
            background: #202c42; border-radius: 5px; color: #d4dfef; font-size: 10px">
            {{ "Topic " + (string)(index + 1) }}
        </Text>
    }
}

private ui.Node Tag(int index) {
    template {
        <Text style="width: 83px; height: 30px; padding: 9px;
            background: #1c4549; border-radius: 6px; color: #b1f4e4; font-size: 10px">
            {{ "Tag " + (string)(index + 1) }}
        </Text>
    }
}

private class DemoState {
    public ui.TextState nameField;
    public ui.TextState detailField;
    public int firstTopic;
    public int firstTag;
    public string status;

    public DemoState() {
        this.nameField = new ui.TextState("");
        this.detailField = new ui.TextState("");
        this.firstTopic = 0;
        this.firstTag = 0;
        this.status = "Ready";
    }

    public void save() {
        this.status = "Saved " + this.nameField.value;
    }

    public void reset() {
        this.nameField.value = "";
        this.detailField.value = "";
        this.firstTopic = 0;
        this.firstTag = 0;
        this.status = "Reset";
    }
}

private ui.Node Workspace(DemoState state) {
    template {
        <Column class="app" css="
            .app { padding: 20px; gap: 10px; font-family: sans-serif; }
            .header { width: 100%; height: 63px; padding: 13px;
                      background: #26324b; border-radius: 11px; }
            .eyebrow { color: #8ce4d2; font-size: 10px; font-family: monospace; }
            .title { color: #f3f6ff; font-size: 18px; }
            .fields, .actions { width: 100%; height: 38px; gap: 10px; }
            .fields TextField, .fields OutlinedTextField {
                flex-grow: 1; height: 38px; padding: 10px; font-size: 14px;
            }
            .actions Button { width: 95px; height: 38px; padding: 10px; }
            .actions IconButton { width: 38px; height: 38px; padding: 10px;
                                  background: #354665; }
            #status { height: 38px; padding: 10px; color: #9bb2cc; }
            .topics { width: 100%; height: 116px; gap: 4px; }
            .tags { width: 100%; height: 30px; gap: 8px; }
        ">
            <Column class="header">
                <Text class="eyebrow">RuneScript UI</Text>
                <Text class="title">Workspace</Text>
            </Column>
            <Text class="eyebrow">Name and details</Text>
            <Row class="fields">
                <TextField value={{ state.nameField }} />
                <OutlinedTextField value={{ state.detailField }} />
            </Row>
            <Row class="actions">
                <Button onClick={{ state.save }}>Save</Button>
                <IconButton icon="+" onClick={{ state.reset }} />
                <Text id="status">{{ state.status }}</Text>
            </Row>
            <Text class="eyebrow">Scroll topics</Text>
            <LazyColumn class="topics" count={{ 60 }} first={{ state.firstTopic }}
                visible={{ 4 }} item={{ Topic }} />
            <Text class="eyebrow">Scroll tags</Text>
            <LazyRow class="tags" count={{ 40 }} first={{ state.firstTag }}
                visible={{ 5 }} item={{ Tag }} />
        </Column>
    }
}

protected int main() {
    DemoState state = new DemoState();
    ui.TextState focus = ui.TextState.null;
    int width = 540;
    int height = 454;
    while (true) {
        ui.Node root = Workspace(state);
        ui.PixelFrame frame = ui.renderRGBA(root, width, height, ui.rgba(16, 23, 36, 255));
        if (frame.error != "") { throw new Error(frame.error); }
        ui.InputEvent event = ui.inputEvent(desktop.frame("RuneScript UI - OpenGL", width, height, frame.rgba));
        if (event.kind == "close") { break; }
        if (event.kind == "click") {
            ui.Node target = ui.controlAt(root, width, height, event.x, event.y);
            if (ui.activate(target)) {
                focus = ui.focusText(focus, ui.TextState.null);
            } else {
                focus = ui.focusText(focus, ui.textState(target));
            }
        } else if (event.kind == "text") {
            ui.insertText(focus, event.value);
        } else if (event.kind == "backspace") {
            ui.deleteText(focus);
        } else if (event.kind == "tab") {
            if (!focus.isNull && focus == state.nameField) {
                focus = ui.focusText(focus, state.detailField);
            } else {
                focus = ui.focusText(focus, state.nameField);
            }
        } else if (event.kind == "enter") {
            state.save();
        } else if (event.kind == "scroll") {
            string axis = ui.scrollAxisAt(root, width, height, event.x, event.y);
            if (axis == "column") {
                state.firstTopic = ui.scrollIndex(state.firstTopic, event.step, 60, 4);
            } else if (axis == "row") {
                state.firstTag = ui.scrollIndex(state.firstTag, event.step, 40, 5);
            }
        }
    }
    return 0;
}
