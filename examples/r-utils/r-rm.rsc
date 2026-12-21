package rrm;

use "./cli.rsc";
use "rune.unix";
use "std:fs";
use "std:path";
use "std:string";

private int kind(unix.FileInfo info) {
    return unix.mode(info) & 0xF000;
}

private int rm(Array<string> args) {
    cli.Options options = cli.options(args, "fRrdv");
    if (options.operands.length == 0 && !options.has("f")) { throw new ArgumentError("missing operand"); }
    int status = 0;
    for (int i = 0; i < options.operands.length; i++) {
        string operand = options.operands[i];
        string name = string.trimRight(operand, "/");
        if (name == "" && string.hasPrefix(operand, "/")) { name = "/"; }
        try {
            if (name == "/" || path.basename(name) == "." || path.basename(name) == "..") {
                throw new Error("refusing to remove " + operand);
            }
            if (options.has("f") && !unix.exists(name)) { continue; }
            bool directory = kind(unix.lstat(name)) == 0x4000;
            if (directory && (options.has("R") || options.has("r"))) {
                if (unix.realPath(name) == "/") { throw new Error("refusing to remove /"); }
                fs.removeAll(name);
            } else {
                if (directory && !options.has("d")) { throw new Error(name + " is a directory"); }
                if (!directory && name != operand) { throw new Error(operand + " is not a directory"); }
                fs.remove(name);
            }
            if (options.has("v")) { trace("removed " + operand); }
        } catch (Error err) {
            cli.report("r-rm", err);
            status = 1;
        }
    }
    return status;
}

protected int main() {
    return cli.run("r-rm", "[-fRrdv] PATH ...", rm);
}
