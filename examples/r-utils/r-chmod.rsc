package rchmod;

use "./cli.rsc";
use "rune.unix";
use "std:fs";
use "std:string";

private int kind(unix.FileInfo info) {
    return unix.mode(info) & 0xF000;
}

private int octal(string digits) {
    if (digits == "" || string.len(digits) > 4) { return -1; }
    int mode = 0;
    Array<uint8> bytes = string.bytes(digits);
    for (int i = 0; i < bytes.length; i++) {
        if (bytes[i] < 48 || bytes[i] > 55) { return -1; }
        mode = mode * 8 + (int) bytes[i] - 48;
    }
    return mode;
}

private int currentUmask() {
    Array<string> lines = string.split(fs.readFile("/proc/self/status"), "\n");
    for (int i = 0; i < lines.length; i++) {
        if (string.hasPrefix(lines[i], "Umask:")) {
            return octal(string.trimSpace(string.trimPrefix(lines[i], "Umask:")));
        }
    }
    throw new Error("cannot read process umask");
}

private int symbolicMode(string expression, int original, bool directory) {
    int mode = original;
    Array<string> clauses = string.split(expression, ",");
    for (int i = 0; i < clauses.length; i++) {
        string clause = clauses[i];
        int at = string.indexAny(clause, "+-=");
        if (at < 0) { throw new ArgumentError("invalid mode: " + expression); }
        string who = string.slice(clause, 0, at);
        string action = string.slice(clause, at, at + 1);
        string what = string.slice(clause, at + 1, string.len(clause));
        int mask = 0;
        if (who == "" || string.contains(who, "a")) { mask = 4095; }
        if (string.contains(who, "u")) { mask |= 2496; }
        if (string.contains(who, "g")) { mask |= 1080; }
        if (string.contains(who, "o")) { mask |= 519; }
        if (string.trim(who, "augo") != "") { throw new ArgumentError("invalid mode: " + expression); }
        if (who == "") { mask &= ~currentUmask(); }
        int bits = 0;
        if (what == "u") { bits = ((mode >> 6) & 7) * 73; }
        else if (what == "g") { bits = ((mode >> 3) & 7) * 73; }
        else if (what == "o") { bits = (mode & 7) * 73; }
        else {
            if (string.trim(what, "rwxXst") != "") { throw new ArgumentError("invalid mode: " + expression); }
            if (string.contains(what, "r")) { bits |= 292; }
            if (string.contains(what, "w")) { bits |= 146; }
            if (string.contains(what, "x") || string.contains(what, "X") && (directory || (mode & 73) != 0)) {
                bits |= 73;
            }
            if (string.contains(what, "s")) { bits |= 3072; }
            if (string.contains(what, "t")) { bits |= 512; }
        }
        if (action == "=") { mode = (mode & ~mask) | (bits & mask); }
        if (action == "+") { mode |= bits & mask; }
        if (action == "-") { mode &= ~(bits & mask); }
    }
    return mode;
}

private void changeMode(string name, string expression, bool recursive, bool top) {
    unix.FileInfo info = unix.lstat(name);
    if (top) { info = unix.stat(name); }
    if (kind(info) == 0xA000) { return; }
    bool directory = kind(info) == 0x4000;
    int mode = octal(expression);
    if (mode < 0) { mode = symbolicMode(expression, unix.mode(info) & 4095, directory); }
    if (directory && recursive) {
        Array<string> entries = fs.readDir(name);
        for (int i = 0; i < entries.length; i++) {
            changeMode(cli.child(name, entries[i]), expression, true, false);
        }
    }
    unix.chmod(name, mode);
}

private int chmod(Array<string> args) {
    bool recursive = args.length > 0 && args[0] == "-R";
    int modeAt = 0;
    if (recursive) { modeAt = 1; }
    if (modeAt < args.length && args[modeAt] == "--") { modeAt++; }
    if (args.length < modeAt + 2) { throw new ArgumentError("expected a mode and at least one path"); }
    int status = 0;
    for (int i = modeAt + 1; i < args.length; i++) {
        try {
            changeMode(args[i], args[modeAt], recursive, true);
        } catch (Error err) {
            cli.report("r-chmod", err);
            status = 1;
        }
    }
    return status;
}

protected int main() {
    return cli.run("r-chmod", "[-R] MODE PATH ...", chmod);
}
