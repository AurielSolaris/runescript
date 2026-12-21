package rsed;

use "./cli.rsc";
use "./search.rsc";
use "rune.unix";
use "std:string";

private class Substitution {
    public unix.Regex expression;
    public string replacement = "";
    public bool global = false;
    public bool print = false;

    public Substitution(string script, bool extended) {
        Array<uint8> source = string.bytes(script);
        if (source.length < 4 || source[0] != 115) {
            throw new ArgumentError("expected s/PATTERN/REPLACEMENT/[gp]");
        }
        uint8 delimiter = source[1];
        if (delimiter == 92 || delimiter == 10 || delimiter >= 128) {
            throw new ArgumentError("invalid substitution delimiter");
        }
        Array<uint8> pattern = [];
        Array<uint8> replacementBytes = [];
        int part = 0;
        int index = 2;
        while (index < source.length && part < 2) {
            uint8 current = source[index];
            if (current == delimiter) {
                part++;
            } else {
                bool escaped = current == 92 && index + 1 < source.length;
                if (escaped) {
                    index++;
                    current = source[index];
                }
                if (part == 0) {
                    if (escaped && current != delimiter) { pattern.push(92); }
                    if (escaped && current == delimiter && string.contains(".*+?()[]{}^$|", string.fromBytes([current]))) {
                        pattern.push(92);
                    }
                    pattern.push(current);
                } else if (!escaped && current == 38) {
                    replacementBytes.push(36);
                    replacementBytes.push(48);
                } else if (escaped && current >= 49 && current <= 57) {
                    replacementBytes.push(36);
                    replacementBytes.push(123);
                    replacementBytes.push(current);
                    replacementBytes.push(125);
                } else {
                    if (current == 36) { replacementBytes.push(36); }
                    replacementBytes.push(current);
                }
            }
            index++;
        }
        if (part != 2) { throw new ArgumentError("unterminated substitution"); }
        for (int i = index; i < source.length; i++) {
            if (source[i] == 103) { this.global = true; }
            else if (source[i] == 112) { this.print = true; }
            else { throw new ArgumentError("only g and p substitution flags are supported"); }
        }
        string regex = string.fromBytes(pattern);
        if (!extended) { regex = search.basicPattern(regex); }
        this.expression = unix.compile(regex);
        this.replacement = string.fromBytes(replacementBytes);
    }
}

private int sed(Array<string> args) {
    Array<string> sources = [];
    string script = "";
    bool quiet = false;
    bool extended = false;
    bool parsing = true;
    for (int i = 0; i < args.length; i++) {
        string arg = args[i];
        if (parsing && arg == "--") { parsing = false; }
        else if (parsing && arg == "-n") { quiet = true; }
        else if (parsing && arg == "-E") { extended = true; }
        else if (parsing && arg == "-e") {
            i++;
            if (i == args.length || script != "") { throw new ArgumentError("expected one substitution"); }
            script = args[i];
        } else if (script == "" && (arg == "p" || arg == "d" || string.hasPrefix(arg, "s"))) {
            script = arg;
        } else { sources.push(arg); }
    }
    if (script == "") { throw new ArgumentError("missing script"); }
    Substitution rule;
    if (script != "p" && script != "d") { rule = new Substitution(script, extended); }
    sources = cli.defaults(sources, "-");
    for (int i = 0; i < sources.length; i++) {
        cli.Input input = new cli.Input(sources[i]);
        try {
            while (true) {
                Array<uint8> record = input.record(10);
                if (record.length == 0) { break; }
                if (script == "d") { continue; }
                string line = cli.recordText(record);
                bool explicitPrint = script == "p";
                if (!rule.isNull) {
                    explicitPrint = rule.print && unix.matches(rule.expression, line);
                    line = unix.substitute(rule.expression, line, rule.replacement, rule.global);
                }
                if (explicitPrint) { trace(line); }
                if (!quiet) { trace(line); }
            }
        } finally {
            input.close();
        }
    }
    return 0;
}

protected int main() {
    return cli.run("r-sed", "[-n] [-E] [-e] SCRIPT [FILE ...]", sed);
}
