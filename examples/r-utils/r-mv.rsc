package rmv;

use "./cli.rsc";
use "rune.unix";
use "std:fs";
use "std:path";

private int move(Array<string> args) {
    cli.Options options = cli.options(args, "fnv");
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
            fs.rename(source, destination);
            if (options.has("v")) { trace(source + " -> " + destination); }
        } catch (Error err) {
            cli.report("r-mv", err);
            status = 1;
        }
    }
    return status;
}

protected int main() {
    return cli.run("r-mv", "[-fnv] SOURCE ... DEST", move);
}
