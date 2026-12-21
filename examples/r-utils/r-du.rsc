package rdu;

use "./cli.rsc";
use "rune.unix";
use "std:fs";

private int kind(unix.FileInfo info) {
    return unix.mode(info) & 0xF000;
}

private int64 usage(string name, cli.Options options, Set<string> seen, bool root) {
    unix.FileInfo info = unix.lstat(name);
    if (kind(info) != 0x4000 && unix.links(info) > 1 && !options.has("l")) {
        string identity = unix.identity(info);
        if (seen.contains(identity)) { return 0; }
        seen.append(identity);
    }
    bool directory = kind(info) == 0x4000;
    int64 total = unix.blocks(info) * 512;
    if (options.has("b")) {
        total = 0;
        if (!directory) { total = unix.size(info); }
    }
    if (directory) {
        Array<string> names = fs.readDir(name);
        for (int i = 0; i < names.length; i++) {
            total += usage(cli.child(name, names[i]), options, seen, false);
        }
    }
    if (!root && !options.has("s") && (directory || options.has("a"))) {
        string units = kib(total);
        if (options.has("b")) { units = (string) total; }
        if (options.has("h")) { units = cli.human(total); }
        trace(units + "\t" + name);
    }
    return total;
}

private string kib(int64 bytes) {
    int64 blocks = bytes / 1024;
    if (bytes % 1024 != 0) { blocks++; }
    return (string) blocks;
}

private int du(Array<string> args) {
    cli.Options options = cli.options(args, "abhlsk");
    if (options.has("a") && options.has("s")) { throw new ArgumentError("cannot combine -a and -s"); }
    Array<string> roots = cli.defaults(options.operands, ".");
    Set<string> seen = [];
    int status = 0;
    for (int i = 0; i < roots.length; i++) {
        try {
            int64 total = usage(roots[i], options, seen, true);
            string units = kib(total);
            if (options.has("b")) { units = (string) total; }
            if (options.has("h")) { units = cli.human(total); }
            trace(units + "\t" + roots[i]);
        } catch (Error err) {
            cli.report("r-du", err);
            status = 1;
        }
    }
    return status;
}

protected int main() {
    return cli.run("r-du", "[-abhlsk] [PATH ...]", du);
}
