package rfind;

use "./cli.rsc";
use "rune.unix";
use "std:fs";
use "std:io";
use "std:path";
use "std:string";

private int kind(unix.FileInfo info) {
    return unix.mode(info) & 0xF000;
}

private struct FindQuery {
    bool names;
    string pattern;
    string type;
    int limit;
    bool nul;
}

private struct SearchEntry {
    string name;
    int depth;
}

private bool typeMatches(string type, int category) {
    if (type == "") { return true; }
    if (type == "d") { return category == 0x4000; }
    if (type == "f") { return category == 0x8000; }
    if (type == "l") { return category == 0xA000; }
    if (type == "c") { return category == 0x2000; }
    if (type == "b") { return category == 0x6000; }
    if (type == "p") { return category == 0x1000; }
    return category == 0xC000;
}

private int searchTree(string root, FindQuery query) {
    Array<SearchEntry> pending = [SearchEntry{name: root, depth: 0}];
    int status = 0;
    while (pending.length > 0) {
        SearchEntry entry = pending.removeAt(pending.length - 1);
        try {
            unix.FileInfo info = unix.lstat(entry.name);
            int category = kind(info);
            if ((!query.names || unix.glob(query.pattern, path.basename(entry.name)))
                    && typeMatches(query.type, category)) {
                if (query.nul) {
                    io.print(entry.name);
                    Array<uint8> zero = [0];
                    io.stream.write(zero);
                } else { trace(entry.name); }
            }
            if (entry.depth < query.limit && category == 0x4000) {
                Array<string> entries = fs.readDir(entry.name);
                for (int i = entries.length - 1; i >= 0; i--) {
                    pending.push(SearchEntry{name: cli.child(entry.name, entries[i]), depth: entry.depth + 1});
                }
            }
        } catch (Error err) {
            cli.report("r-find", err);
            status = 1;
        }
    }
    return status;
}

private int find(Array<string> args) {
    Array<string> roots = [];
    int at = 0;
    if (args.length > 0 && args[0] == "--") {
        if (args.length < 2) { throw new ArgumentError("expected a path after --"); }
        roots.push(args[1]);
        at = 2;
    }
    while (at < args.length && !string.hasPrefix(args[at], "-")) {
        roots.push(args[at]);
        at++;
    }
    roots = cli.defaults(roots, ".");
    bool names = false;
    string pattern = "";
    string type = "";
    int depthLimit = 2147483647;
    bool nul = false;
    while (at < args.length) {
        string option = args[at];
        at++;
        if (option == "-print" || option == "-print0") {
            nul = option == "-print0";
            continue;
        }
        if (option != "-name" && option != "-type" && option != "-maxdepth") {
            throw new ArgumentError("unknown expression " + option);
        }
        if (at == args.length) { throw new ArgumentError("missing value for " + option); }
        string value = args[at];
        at++;
        if (option == "-name") {
            names = true;
            pattern = value;
        }
        if (option == "-type") {
            Array<string> supported = ["b", "c", "d", "f", "l", "p", "s"];
            if (!supported.contains(value)) { throw new ArgumentError("unsupported type " + value); }
            type = value;
        }
        if (option == "-maxdepth") {
            depthLimit = cli.number(value);
            if (depthLimit < 0) { throw new ArgumentError("negative maximum depth"); }
        }
    }
    FindQuery query = FindQuery{names: names, pattern: pattern, type: type, limit: depthLimit, nul: nul};
    int status = 0;
    for (int i = 0; i < roots.length; i++) {
        if (searchTree(roots[i], query) != 0) { status = 1; }
    }
    return status;
}

protected int main() {
    return cli.run("r-find", "[PATH ...] [-name GLOB] [-type TYPE] [-maxdepth N] [-print|-print0]", find);
}
