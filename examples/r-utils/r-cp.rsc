package rcp;

use "./cli.rsc";
use "rune.unix";
use "std:fs";
use "std:path";
use "std:string";

private int kind(unix.FileInfo info) {
    return unix.mode(info) & 0xF000;
}

private bool sameDestination(string to, unix.FileInfo info) {
    return fs.exists(to) && unix.sameFile(info, unix.stat(to));
}

private void copyEntry(string source, string destination, bool recursive, bool preserveLink, string root) {
    unix.FileInfo info = unix.lstat(source);
    if (kind(info) == 0xA000 && preserveLink) {
        if (unix.exists(destination)) {
            if (unix.sameFile(info, unix.lstat(destination))) { throw new Error("source and destination are the same file"); }
            if (kind(unix.lstat(destination)) == 0x4000) { throw new Error("cannot replace directory " + destination); }
            fs.remove(destination);
        }
        unix.makeLink(unix.readLink(source), destination);
        return;
    }
    info = unix.stat(source);
    if (sameDestination(destination, info)) { throw new Error("source and destination are the same file: " + source); }
    if (kind(info) == 0x8000) {
        unix.copyRegular(source, destination);
        return;
    }
    if (kind(info) != 0x4000) { throw new Error("unsupported file type: " + source); }
    if (!recursive) { throw new Error("omitting directory " + source + " (use -R)"); }
    if (unix.exists(destination)) {
        if (kind(unix.lstat(destination)) != 0x4000) { throw new Error("cannot overwrite " + destination + " with a directory"); }
    } else {
        fs.mkdir(destination);
    }
    string resolved = unix.realPath(destination);
    if (resolved == root || string.hasPrefix(resolved, root + "/") || root == "/") {
        throw new Error("cannot copy a directory into itself");
    }
    Array<string> entries = fs.readDir(source);
    for (int i = 0; i < entries.length; i++) {
        copyEntry(cli.child(source, entries[i]), cli.child(destination, entries[i]), true, true, root);
    }
}

private int copy(Array<string> args) {
    cli.Options options = cli.options(args, "RrPnv");
    Array<string> operands = options.operands;
    cli.count(operands, 2, 2147483647);
    string target = operands[operands.length - 1];
    bool intoDirectory = fs.isDir(target);
    if (operands.length > 2 && !intoDirectory) { throw new ArgumentError("destination must be a directory"); }
    int status = 0;
    for (int i = 0; i < operands.length - 1; i++) {
        string source = operands[i];
        string destination = target;
        if (intoDirectory) { destination = cli.child(target, path.basename(source)); }
        if (options.has("n") && unix.exists(destination)) { continue; }
        try {
            unix.FileInfo info = unix.lstat(source);
            string root = "";
            bool recursive = options.has("R") || options.has("r");
            if (recursive && kind(info) == 0x4000) {
                root = unix.realPath(source);
                string parent = unix.realPath(path.dirname(destination));
                if (parent == root || string.hasPrefix(parent, root + "/") || root == "/") {
                    throw new Error("cannot copy a directory into itself");
                }
            }
            copyEntry(source, destination, recursive, recursive || options.has("P"), root);
            if (options.has("v")) { trace(source + " -> " + destination); }
        } catch (Error err) {
            cli.report("r-cp", err);
            status = 1;
        }
    }
    return status;
}

protected int main() {
    return cli.run("r-cp", "[-RrPnv] SOURCE ... DEST", copy);
}
