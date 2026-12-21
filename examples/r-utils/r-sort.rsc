package rsort;

use "./cli.rsc";
use "std:string";

private float64 numeric(string line) {
    string trimmed = string.trimSpace(line);
    int length = string.len(trimmed);
    Array<uint8> bytes = string.bytes(trimmed);
    int end = 0;
    if (length > 0 && (bytes[0] == 45 || bytes[0] == 43)) { end++; }
    bool dot = false;
    while (end < length) {
        uint8 current = bytes[end];
        if (current == 46 && !dot) { dot = true; }
        else if (current < 48 || current > 57) { break; }
        end++;
    }
    try {
        return (float64) string.slice(trimmed, 0, end);
    } catch (Error err) {
        return 0.0;
    }
}

private class Comparator {
    private cli.Options options;

    public Comparator(cli.Options settings) { this.options = settings; }

    public bool less(string a, string b) {
        int order = 0;
        if (this.options.has("n")) {
            float64 first = numeric(a);
            float64 second = numeric(b);
            if (first < second) { order = -1; }
            if (first > second) { order = 1; }
        }
        if (order == 0 && !this.options.has("n") && this.options.has("f")) {
            order = string.compare(string.toLower(a), string.toLower(b));
        }
        if (order == 0 && !this.options.has("u")) { order = string.compare(a, b); }
        if (order == 0 && !this.options.has("n") && !this.options.has("f")) { order = string.compare(a, b); }
        if (this.options.has("r")) { return order > 0; }
        return order < 0;
    }
}

private int sortLines(Array<string> args) {
    cli.Options options = cli.options(args, "nfru");
    Array<string> sources = cli.defaults(options.operands, "-");
    Array<string> lines = [];
    for (int i = 0; i < sources.length; i++) {
        cli.Input input = new cli.Input(sources[i]);
        try {
            while (true) {
                Array<uint8> line = input.record(10);
                if (line.length == 0) { break; }
                lines.push(cli.recordText(line));
            }
        } finally {
            input.close();
        }
    }
    Comparator order = new Comparator(options);
    if (!options.has("n") && !options.has("f") && !options.has("r")) { lines.sort(); }
    else { lines.sort(order.less); }
    for (int i = 0; i < lines.length; i++) {
        if (i == 0 || !options.has("u") || order.less(lines[i - 1], lines[i])) {
            trace(lines[i]);
        }
    }
    return 0;
}

protected int main() {
    return cli.run("r-sort", "[-nfru] [FILE ...]", sortLines);
}
