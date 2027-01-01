package main;

use "rune:android";

private void increment() {
    int count = (int)android.get("count", "0") + 1;
    android.put("count", (string)count);
    android.navigate("result");
}

private void goBack() {
    if (!android.back()) { android.finish(); }
}

private void saveDraft(string value) {
    android.put("draft", value);
}

private void resumed() {
    android.log("Counter resumed");
}

private void paused() {
    android.log("Counter paused");
}

private android.View home() {
    string draft = android.get("draft", "Editable text");
    string count = "Count: " + android.get("count", "0");
    template {
        <Column class="screen" css=".title { font-size: 24sp; }">
            <link rel="stylesheet" href="./counter.css" />
            <Text class="title" style="color: #203050;">RuneScript Counter</Text>
            <Text>{{ count }}</Text>
            <Button on:click={{ increment }}>Increment</Button>
            <TextField text={{ draft }} on:input={{ saveDraft }} />
        </Column>
    }
}

private android.View result() {
    string count = "Saved: " + android.get("count", "0");
    template {
        <Column style="padding: 24dp">
            <Text>{{ count }}</Text>
            <Button onClick={{ goBack }}>Back</Button>
        </Column>
    }
}

protected int main() {
    android.onResume(resumed);
    android.onPause(paused);
    android.route("home", home);
    android.route("result", result);
    android.navigate("home");
    return 0;
}
