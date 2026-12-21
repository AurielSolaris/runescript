package rls;

use "./cli.rsc";
use "rune.unix";
use "std:fs";
use "std:string";

private int kind(unix.FileInfo info) {
    return unix.mode(info) & 0xF000;
}

private string modeText(int mode) {
    string result = "-";
    int category = mode & 0xF000;
    if (category == 0x4000) { result = "d"; }
    if (category == 0xA000) { result = "l"; }
    if (category == 0x2000) { result = "c"; }
    if (category == 0x6000) { result = "b"; }
    if (category == 0x1000) { result = "p"; }
    if (category == 0xC000) { result = "s"; }
    Array<string> letters = ["r", "w", "x"];
    for (int i = 8; i >= 0; i--) {
        bool set = (mode & (1 << i)) != 0;
        if (i == 6 && (mode & 2048) != 0 || i == 3 && (mode & 1024) != 0) {
            if (set) { result += "s"; } else { result += "S"; }
        } else if (i == 0 && (mode & 512) != 0) {
            if (set) { result += "t"; } else { result += "T"; }
        } else {
            if (set) { result += letters[(8 - i) % 3]; } else { result += "-"; }
        }
    }
    return result;
}

private void listing(string name, string full, unix.FileInfo info, cli.Options options) {
    if (!options.has("l")) { trace(name); return; }
    string displayName = name;
    if (kind(info) == 0xA000) { displayName += " -> " + unix.readLink(full); }
    string size = (string) unix.size(info);
    if (options.has("h")) { size = cli.human(unix.size(info)); }
    trace(modeText(unix.mode(info)) + " " + (string) unix.links(info) + " " + size
        + " " + unix.modified(info) + " " + displayName);
}

private void listDirectory(string directory, cli.Options options, bool header) {
    if (header) { trace(directory + ":"); }
    Array<string> names = fs.readDir(directory);
    if (options.has("a")) {
        names.insert(0, "..");
        names.insert(0, ".");
    }
    if (options.has("r")) { names.reverse(); }
    Array<string> pending = [];
    for (int i = 0; i < names.length; i++) {
        string name = names[i];
        if (string.hasPrefix(name, ".") && !options.has("a") && !options.has("A")) { continue; }
        string full = cli.child(directory, name);
        unix.FileInfo info = unix.lstat(full);
        listing(name, full, info, options);
        if (options.has("R") && kind(info) == 0x4000 && name != "." && name != "..") {
            pending.push(full);
        }
    }
    for (int i = 0; i < pending.length; i++) {
        trace("");
        listDirectory(pending[i], options, true);
    }
}

private int ls(Array<string> args) {
    cli.Options options = cli.options(args, "aAdhlrR1");
    Array<string> paths = cli.defaults(options.operands, ".");
    Array<string> directories = [];
    paths.sort();
    if (options.has("r")) { paths.reverse(); }
    int status = 0;
    int listed = 0;
    for (int i = 0; i < paths.length; i++) {
        string operand = paths[i];
        try {
            unix.FileInfo info = unix.lstat(operand);
            if (!options.has("d") && (kind(info) == 0x4000 || !options.has("l") && fs.isDir(operand))) {
                directories.push(operand);
            } else {
                listing(operand, operand, info, options);
                listed++;
            }
        } catch (Error err) {
            cli.report("r-ls", err);
            status = 2;
        }
    }
    for (int i = 0; i < directories.length; i++) {
        try {
            if (i > 0 || listed > 0) { trace(""); }
            listDirectory(directories[i], options, paths.length > 1 || options.has("R"));
        } catch (Error err) {
            cli.report("r-ls", err);
            status = 2;
        }
    }
    return status;
}

protected int main() {
    return cli.run("r-ls", "[-aAdhlrR1] [PATH ...]", ls);
}
