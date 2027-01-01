package main;

use "rune:archive";

private bool matches(Array<archive.Entry> entries) {
    if (entries.length != 2) { return false; }
    Array<uint8> payload = archive.bytes(entries[1]);
    return archive.name(entries[0]) == "empty" &&
        archive.bytes(entries[0]).length == 0 &&
        archive.name(entries[1]) == "nested/sample.txt" &&
        payload.length == 4 && payload[0] == (uint8)0 &&
        payload[1] == (uint8)128 && payload[3] == (uint8)255;
}

protected int main() {
    Array<uint8> data = [0, 128, 7, 255];
    archive.Entry entry = archive.entry("nested/sample.txt", data);
    data[3] = 9;
    Array<uint8> copy = archive.bytes(entry);
    copy[3] = 8;
    Array<archive.Entry> entries = [archive.entry("empty", []), entry];

    if (!matches(archive.unzip(archive.zip(entries)))) { return 101; }
    if (!matches(archive.untar(archive.gunzip(archive.gzip(archive.tar(entries)))))) { return 102; }
    if (archive.unzip(archive.zip([])).length != 0) { return 103; }
    Array<archive.Entry> unicode = archive.unzip(archive.zip([archive.entry("nested/é.txt", [])]));
    if (archive.name(unicode[0]) != "nested/é.txt") { return 110; }
    try {
        trace(archive.name(archive.entry("x/../unsafe", [])));
        return 104;
    } catch (ArgumentError e) {
        if (e.errorID != 4) { return 105; }
    }
    try {
        trace(archive.zip([entry, entry]).length);
        return 106;
    } catch (ArgumentError e) {
        if (e.errorID != 4) { return 107; }
    }
    try {
        trace(archive.unzip([1, 2, 3]).length);
        return 108;
    } catch (ArgumentError e) {
        if (e.errorID != 4) { return 109; }
    }
    trace("archive round trips");
    return 42;
}
