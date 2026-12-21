package runzip;

use "./cli.rsc";
use "rune.unix";
use "std:fs";
use "std:string";

private int unzip(Array<string> args) {
    string archive = "";
    string directory = ".";
    bool list = false;
    bool parsing = true;
    for (int i = 0; i < args.length; i++) {
        string arg = args[i];
        if (parsing && arg == "--") { parsing = false; }
        else if (parsing && arg == "-l") { list = true; }
        else if (parsing && arg == "-q") { continue; }
        else if (parsing && arg == "-d") {
            i++;
            if (i == args.length) { throw new ArgumentError("missing directory for -d"); }
            directory = args[i];
        } else if (parsing && arg != "-" && string.hasPrefix(arg, "-")) {
            throw new ArgumentError("unknown option " + arg);
        } else {
            if (archive != "") { throw new ArgumentError("expected one archive"); }
            archive = arg;
        }
    }
    if (archive == "") { throw new ArgumentError("expected an archive"); }
    if (archive != "-" && !fs.exists(archive) && !string.hasSuffix(archive, ".zip")) { archive += ".zip"; }
    if (!list) { fs.mkdirAll(directory); }
    unix.readArchive("zip", archive, directory, list, false);
    return 0;
}

protected int main() {
    return cli.run("r-unzip", "[-lq] ARCHIVE [-d DIRECTORY]", unzip);
}
