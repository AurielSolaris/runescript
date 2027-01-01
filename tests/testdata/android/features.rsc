package main;

use "rune:android";
use "rune:room";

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

private class Store {
    public static room.Database db;

    public static void create() {
        room.execute(Store.db, "CREATE TABLE items(id INTEGER PRIMARY KEY, body TEXT, note TEXT)", []);
        room.setVersion(Store.db, 1);
    }

    public static void abort() {
        room.execute(Store.db, "INSERT INTO items(body) VALUES (?)", ["discard"]);
        throw new ArgumentError("rollback", 4);
    }
}

private void verifyDatabase() {
    Store.db = room.open("features.db");
    try {
        room.transaction(Store.db, Store.create);
        room.execute(Store.db, "INSERT INTO items(body, note) VALUES (?, ?)", ["élan's message", string.null]);
        try {
            room.transaction(Store.db, Store.abort);
            throw new Error("rollback callback returned");
        } catch (ArgumentError e) {
            if (e.message != "rollback") { throw e; }
        }
        Array<Array<string>> rows = room.query(Store.db, "SELECT body, note FROM items WHERE body <> ? ORDER BY id", ["ignore"]);
        if (room.version(Store.db) != 1 || rows.length != 1 || rows[0][0] != "élan's message" || !rows[0][1].isNull) {
            throw new Error("database binding, null, or rollback");
        }
        try {
            android.log((string)room.query(Store.db, "SELECT body FROM no_table", []).length);
            throw new Error("invalid SQL was accepted");
        } catch (Error e) {
            if (e.errorID != 4) { throw e; }
        }
    } finally {
        room.close(Store.db);
    }
}

private android.Font loadFixtureFont() {
    android.Font face = android.loadFont("fixture");
    try {
        android.Font absent = android.loadFont("missing");
        android.render(android.font(android.text("missing"), absent));
        throw new Error("missing font succeeded");
    } catch (ArgumentError e) {
        if (e.errorID != 4) { throw e; }
    }
    try {
        android.Font invalid = android.loadFont("invalid");
        android.render(android.font(android.text("invalid"), invalid));
        throw new Error("invalid font succeeded");
    } catch (ArgumentError e) {
        if (e.errorID != 4) { throw e; }
    }
    try {
        android.View invalid = android.font(android.column([]), face);
        android.render(invalid);
        throw new Error("container accepted a font");
    } catch (TypeError e) {
        if (e.errorID != 13) { throw e; }
    }
    if (android.sdkVersion() >= 26) {
        face = android.loadFont("test_family");
    }
    return face;
}

private android.View screen(android.View rows, android.Font face) {
    string title = android.resourceString("feature_title", "missing");
    android.View heading = android.font(android.text(title), face);
    template {
        <Scroll>
            <Column>
                {{ heading }}
                {{ rows }}
            </Column>
        </Scroll>
    }
}

protected int main() {
    verifyDatabase();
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
    android.Font face = loadFixtureFont();
    android.View editor = android.font(Rows.first, face);
    if (android.readText(editor) != "a") { throw new Error("font changed editor text"); }
    android.render(screen(rows, face));
    android.log(android.assetText("marker.txt"));
    return 0;
}
