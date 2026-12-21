package rwc;

use "./cli.rsc";
use "std:string";

private struct Counts {
    int64 lines;
    int64 words;
    int64 bytes;
    int64 characters;
}

private Counts measure(string name, cli.Options options) {
    Counts result = Counts{lines: 0, words: 0, bytes: 0, characters: 0};
    cli.Input source = new cli.Input(name);
    try {
        while (true) {
            Array<uint8> data = source.record(10);
            if (data.length == 0) { break; }
            result.bytes += (int64) data.length;
            if (data[data.length - 1] == 10) { result.lines += 1; }
            if (options.has("w") || options.has("m")) {
                string line = string.fromBytes(data);
                if (options.has("w")) { result.words += (int64) string.fields(line).length; }
                if (options.has("m")) { result.characters += (int64) string.runeCount(line); }
            }
        }
    } finally {
        source.close();
    }
    return result;
}

private void show(Counts totals, cli.Options options, string name) {
    Array<string> result = [];
    if (options.has("l")) { result.push((string) totals.lines); }
    if (options.has("w")) { result.push((string) totals.words); }
    if (options.has("m")) { result.push((string) totals.characters); }
    if (options.has("c")) { result.push((string) totals.bytes); }
    if (name != "") { result.push(name); }
    trace(string.join(result, " "));
}

private int wc(Array<string> args) {
    cli.Options options = cli.options(args, "lwmc");
    if (options.flags.length == 0) { options.flags = ["l", "w", "c"]; }
    Array<string> names = cli.defaults(options.operands, "-");
    Counts total = Counts{lines: 0, words: 0, bytes: 0, characters: 0};
    int status = 0;
    for (int i = 0; i < names.length; i++) {
        try {
            Counts result = measure(names[i], options);
            string label = "";
            if (options.operands.length != 0) { label = names[i]; }
            show(result, options, label);
            total.lines += result.lines;
            total.words += result.words;
            total.bytes += result.bytes;
            total.characters += result.characters;
        } catch (Error err) {
            cli.report("r-wc", err);
            status = 1;
        }
    }
    if (names.length > 1) { show(total, options, "total"); }
    return status;
}

protected int main() {
    return cli.run("r-wc", "[-lwmc] [FILE ...]", wc);
}
