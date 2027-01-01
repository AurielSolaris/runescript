package main;

use "rune:android";

private class Rows {
    public static int made = 0;
    public static android.View first;

    public static android.View create(string key) {
        Rows.made += 1;
        android.View view = android.textField(key);
        if (key == "a") { Rows.first = view; }
        return view;
    }
}

private android.View screen(android.View rows) {
    string title = android.resourceString("feature_title", "missing");
    template {
        <Scroll>
            <Column>
                <Text>{{ title }}</Text>
                {{ rows }}
            </Column>
        </Scroll>
    }
}

protected int main() {
    if (android.sdkVersion() < 23) { throw new Error("SDK binding"); }
    if (android.resourceString("feature_title", "") != "Native RuneScript features") {
        throw new Error("linked resource");
    }
    if (android.resourceString("absent", "fallback") != "fallback") {
        throw new Error("missing resource fallback");
    }
    try {
        android.log(android.assetText("missing.txt"));
        throw new Error("missing asset succeeded");
    } catch (ArgumentError e) {
        if (e.errorID != 4) { throw e; }
    }
    try {
        android.log(android.assetText("oversized.txt"));
        throw new Error("oversized asset succeeded");
    } catch (ArgumentError e) {
        if (e.errorID != 4) { throw e; }
    }

    android.View rows = android.keyedColumn(["a", "b"], Rows.create);
    android.writeText(Rows.first, "retained");
    try {
        android.updateKeyedColumn(rows, ["a", "a"], Rows.create);
        throw new Error("duplicate key succeeded");
    } catch (ArgumentError e) {
        if (e.errorID != 4) { throw e; }
    }
    android.updateKeyedColumn(rows, ["b", "c", "a"], Rows.create);
    if (Rows.made != 3 || android.readText(Rows.first) != "retained") {
        throw new Error("keyed View reuse");
    }
    android.updateKeyedColumn(rows, ["b"], Rows.create);
    android.updateKeyedColumn(rows, ["a", "b"], Rows.create);
    if (Rows.made != 4 || android.readText(Rows.first) != "a") {
        throw new Error("removed View was reused");
    }
    android.render(screen(rows));
    android.log(android.assetText("marker.txt"));
    return 0;
}
