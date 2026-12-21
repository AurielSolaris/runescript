package rtar;

use "./cli.rsc";
use "rune.unix";
use "std:string";

private int tar(Array<string> args) {
    string action = "";
    string archive = "";
    string directory = ".";
    bool compressed = false;
    bool parsing = true;
    Array<string> operands = [];
    for (int i = 0; i < args.length; i++) {
        string arg = args[i];
        if (parsing && arg == "--") { parsing = false; }
        else if (parsing && (string.hasPrefix(arg, "-") && arg != "-" || i == 0 && string.trim(arg, "ctxzf") == "")) {
            Array<uint8> letters = string.bytes(string.trimPrefix(arg, "-"));
            for (int j = 0; j < letters.length; j++) {
                string flag = string.fromBytes(letters.slice(j, j + 1));
                if (flag == "z") { compressed = true; }
                else if (flag == "c" || flag == "t" || flag == "x") {
                    if (action != "") { throw new ArgumentError("choose one of -c, -t or -x"); }
                    action = flag;
                } else if (flag == "f" || flag == "C") {
                    string value;
                    if (j + 1 < letters.length) { value = string.fromBytes(letters.slice(j + 1, letters.length)); }
                    else {
                        i++;
                        if (i == args.length) { throw new ArgumentError("missing value for -" + flag); }
                        value = args[i];
                    }
                    if (flag == "f") { archive = value; }
                    else { directory = value; }
                    break;
                } else { throw new ArgumentError("unknown option " + arg); }
            }
        } else { operands.push(arg); }
    }
    if (action == "" || archive == "") { throw new ArgumentError("choose an action and specify -f ARCHIVE"); }
    if (action == "c") {
        if (directory != ".") { throw new ArgumentError("-C is supported for extraction only"); }
        if (operands.length == 0) { throw new ArgumentError("expected at least one file to archive"); }
        unix.writeArchive("tar", archive, operands, true, compressed);
    } else {
        cli.count(operands, 0, 0);
        unix.readArchive("tar", archive, directory, action == "t", compressed);
    }
    return 0;
}

protected int main() {
    return cli.run("r-tar", "(-c|-t|-x) [-z] -f ARCHIVE [-C DIRECTORY] [FILE ...]", tar);
}
