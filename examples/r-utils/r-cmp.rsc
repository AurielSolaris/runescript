package rcmp;

use "./cli.rsc";
use "std:io";
use "std:string";

private int compare(cli.Input left, cli.Input right, string first, string second, bool silent) {
    int atLeft = 0;
    int atRight = 0;
    Array<uint8> a = [];
    Array<uint8> b = [];
    int64 byteNumber = 1;
    int64 line = 1;
    while (true) {
        if (atLeft == a.length) { a = left.chunk(65536); atLeft = 0; }
        if (atRight == b.length) { b = right.chunk(65536); atRight = 0; }
        if (a.length == 0 || b.length == 0) {
            if (a.length == b.length) { return 0; }
            if (!silent) {
                string shorter = first;
                if (b.length == 0) { shorter = second; }
                io.error("r-cmp: EOF on " + shorter + " after byte " + (string) (byteNumber - 1));
            }
            return 1;
        }
        int available = a.length - atLeft;
        int rightAvailable = b.length - atRight;
        if (rightAvailable < available) { available = rightAvailable; }
        int matched = io.stream.commonPrefix(a, atLeft, b, atRight, available);
        if (!silent) { line += (int64) io.stream.countByte(a, atLeft, matched, 10); }
        byteNumber += (int64) matched;
        if (matched < available) {
            if (!silent) {
                trace(first + " " + second + " differ: byte " + (string) byteNumber + ", line " + (string) line);
            }
            return 1;
        }
        atLeft += matched;
        atRight += matched;
    }
    return 0;
}

private int cmp(Array<string> args) {
    bool silent = false;
    bool parsing = true;
    Array<string> operands = [];
    for (int i = 0; i < args.length; i++) {
        string arg = args[i];
        if (parsing && arg == "--") { parsing = false; }
        else if (parsing && arg == "-s") { silent = true; }
        else if (parsing && arg != "-" && string.hasPrefix(arg, "-")) { throw new ArgumentError("unknown option " + arg); }
        else { operands.push(arg); }
    }
    cli.count(operands, 1, 2);
    string first = operands[0];
    string second = "-";
    if (operands.length > 1) { second = operands[1]; }
    if (first == "-" && second == "-") { return 0; }
    cli.Input left = new cli.Input(first);
    int result = 0;
    try {
        cli.Input right = new cli.Input(second);
        try {
            result = compare(left, right, first, second, silent);
        } finally {
            right.close();
        }
    } finally {
        left.close();
    }
    return result;
}

protected int main() {
    return cli.run("r-cmp", "[-s] FILE [FILE]", cmp);
}
