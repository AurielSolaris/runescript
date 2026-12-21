package rzip;

use "./cli.rsc";
use "rune.unix";
use "std:string";

private int zip(Array<string> args) {
    cli.Options options = cli.options(args, "rq");
    cli.count(options.operands, 2, 2147483647);
    string name = options.operands[0];
    if (name != "-" && !string.hasSuffix(name, ".zip")) { name += ".zip"; }
    if (name != "-" && unix.exists(name)) { throw new Error(name + ": existing archives cannot be updated"); }
    unix.writeArchive("zip", name, options.operands.slice(1, options.operands.length), options.has("r"), false);
    return 0;
}

protected int main() {
    return cli.run("r-zip", "[-rq] ARCHIVE FILE ...", zip);
}
