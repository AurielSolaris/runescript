package search;

use "./cli.rsc";
use "rune.unix";
use "std:fs";
use "std:string";

// Convert the common POSIX basic-regexp operators to the VM's RE2 syntax.
public string basicPattern(string pattern) {
    Array<uint8> input = string.bytes(pattern);
    Array<uint8> result = [];
    bool bracket = false;
    for (int i = 0; i < input.length; i++) {
        uint8 current = input[i];
        bool escaped = current == 92 && i + 1 < input.length;
        if (escaped) {
            i++;
            current = input[i];
        }
        if (!escaped && current == 91) { bracket = true; }
        if (!escaped && current == 93) { bracket = false; }
        bool operator = current == 40 || current == 41 || current == 43 || current == 63
            || current == 123 || current == 125 || current == 124;
        if (escaped && (bracket || !operator) || !escaped && !bracket && operator) { result.push(92); }
        result.push(current);
    }
    return string.fromBytes(result);
}

private class Query {
    public Array<string> patterns = [];
    public Array<string> paths = [];
    public Array<string> flags = [];
    public bool ripgrep;
    public bool hidden = false;
    public bool label = false;

    public Query(Array<string> args, bool ripgrep) {
        this.ripgrep = ripgrep;
        bool parsing = true;
        Array<string> rest = [];
        for (int i = 0; i < args.length; i++) {
            string arg = args[i];
            if (parsing && arg == "--") { parsing = false; }
            else if (parsing && arg == "--hidden" && ripgrep) { this.hidden = true; }
            else if (parsing && arg != "-" && string.hasPrefix(arg, "-")) {
                Array<uint8> bytes = string.bytes(arg);
                for (int j = 1; j < bytes.length; j++) {
                    string flag = string.fromBytes(bytes.slice(j, j + 1));
                    if (flag == "e") {
                        if (j + 1 < bytes.length) {
                            this.patterns.push(string.fromBytes(bytes.slice(j + 1, bytes.length)));
                        } else {
                            i++;
                            if (i == args.length) { throw new ArgumentError("missing pattern for -e"); }
                            this.patterns.push(args[i]);
                        }
                        break;
                    }
                    if (!string.contains("EFinvclqrsHh", flag)) { throw new ArgumentError("unknown option " + arg); }
                    this.flags.push(flag);
                }
            } else { rest.push(arg); }
        }
        if (this.patterns.length == 0) {
            if (rest.length == 0) { throw new ArgumentError("missing pattern"); }
            this.patterns.push(rest.removeAt(0));
        }
        this.paths = cli.defaults(rest, "-");
        this.label = this.has("H") || this.paths.length > 1 || this.ripgrep;
        if (this.has("h")) { this.label = false; }
        if (this.has("F") && this.has("E")) { throw new ArgumentError("choose one of -E and -F"); }
    }

    public bool has(string flag) { return this.flags.contains(flag); }
}

private class Matcher {
    private Query query;
    private Array<string> literals = [];
    private Array<unix.Regex> expressions = [];

    public Matcher(Query query) {
        this.query = query;
        for (int i = 0; i < query.patterns.length; i++) {
            string pattern = query.patterns[i];
            if (query.has("F")) {
                if (query.has("i")) { pattern = string.toLower(pattern); }
                this.literals.push(pattern);
            } else {
                if (!query.ripgrep && !query.has("E")) { pattern = basicPattern(pattern); }
                if (query.has("i")) { pattern = "(?i)" + pattern; }
                this.expressions.push(unix.compile(pattern));
            }
        }
    }

    public bool selects(string text) {
        string haystack = text;
        if (this.literals.length > 0 && this.query.has("i")) { haystack = string.toLower(text); }
        for (int i = 0; i < this.literals.length; i++) {
            if (string.contains(haystack, this.literals[i])) { return !this.query.has("v"); }
        }
        for (int i = 0; i < this.expressions.length; i++) {
            if (unix.matches(this.expressions[i], text)) { return !this.query.has("v"); }
        }
        return this.query.has("v");
    }
}

private int searchFile(string file, Query query, Matcher matcher, bool label) {
    cli.Input input = new cli.Input(file);
    int64 number = 0;
    int64 total = 0;
    string name = file;
    if (file == "-") { name = "(standard input)"; }
    string prefix = "";
    if (label) { prefix = name + ":"; }
    try {
        while (true) {
            Array<uint8> line = input.record(10);
            if (line.length == 0) { break; }
            number++;
            string text = cli.recordText(line);
            if (!matcher.selects(text)) { continue; }
            total++;
            if (query.has("q")) { return 0; }
            if (query.has("l")) { trace(name); return 0; }
            if (!query.has("c")) {
                if (query.has("n")) { trace(prefix + (string) number + ":" + text); }
                else { trace(prefix + text); }
            }
        }
    } finally {
        input.close();
    }
    if (query.has("c") && !query.has("q")) { trace(prefix + (string) total); }
    if (total > 0) { return 0; }
    return 1;
}

public int run(Array<string> args, string command, bool ripgrep) {
    Query query = new Query(args, ripgrep);
    Matcher matcher = new Matcher(query);
    int result = 1;
    for (int i = 0; i < query.paths.length; i++) {
        string operand = query.paths[i];
        Array<string> pending = [operand];
        while (pending.length > 0) {
            string name = pending.removeAt(pending.length - 1);
            try {
                if (name != "-" && fs.isDir(name)) {
                    if (!ripgrep && !query.has("r")) { throw new Error(name + " is a directory (use -r)"); }
                    Array<string> names = fs.readDir(name);
                    for (int j = names.length - 1; j >= 0; j--) {
                        if (ripgrep && !query.hidden && string.hasPrefix(names[j], ".")) { continue; }
                        string child = cli.child(name, names[j]);
                        int mode = unix.mode(unix.lstat(child)) & 0xF000;
                        if (mode == 0x4000 || mode == 0x8000) { pending.push(child); }
                    }
                    continue;
                }
                bool label = query.label || name != operand && !query.has("h");
                if (searchFile(name, query, matcher, label) == 0) {
                    if (query.has("q")) { return 0; }
                    if (result != 2) { result = 0; }
                }
            } catch (Error err) {
                if (!query.has("s")) { cli.report(command, err); }
                result = 2;
            }
        }
    }
    return result;
}
