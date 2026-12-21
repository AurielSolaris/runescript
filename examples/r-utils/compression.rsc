package compression;

use "./cli.rsc";
use "rune.unix";
use "std:fs";
use "std:string";

public int run(Array<string> args, string command, string format, string suffix) {
    cli.Options options = cli.options(args, "cdfktq");
    Array<string> sources = cli.defaults(options.operands, "-");
    bool testing = options.has("t");
    bool decode = options.has("d") || testing;
    int status = 0;
    for (int i = 0; i < sources.length; i++) {
        string input = sources[i];
        try {
            string output = "-";
            if (testing) {
                output = "";
            } else if (input != "-" && !options.has("c")) {
                if (decode) {
                    if (!string.hasSuffix(input, suffix)) { throw new Error(input + ": expected " + suffix + " suffix"); }
                    output = string.trimSuffix(input, suffix);
                    if (output == "" || string.hasSuffix(output, "/")) {
                        throw new Error(input + ": cannot derive output filename");
                    }
                } else {
                    if (string.hasSuffix(input, suffix)) { throw new Error(input + ": already has " + suffix + " suffix"); }
                    output = input + suffix;
                }
                if (unix.exists(output) && fs.exists(output) && unix.sameFile(unix.stat(input), unix.stat(output))) {
                    throw new Error("input and output are the same file");
                }
            }
            unix.compress(format, input, output, decode, options.has("f"));
            if (output != "-" && output != "" && !options.has("k") && format != "zstd") { fs.remove(input); }
        } catch (Error err) {
            if (!options.has("q")) { cli.report(command, err); }
            status = 1;
        }
    }
    return status;
}
