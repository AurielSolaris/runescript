// Copy files and standard input to standard output as raw bytes.
package examples.rcat;

use "std:io";
use "std:process";
use "std:string";

private bool copy(io.Reader source) {
    while (true) {
        Array<uint8> bytes;
        try {
            if (source.isNull) {
                bytes = io.stream.read(65536);
            } else {
                bytes = io.stream.read(source, 65536);
            }
        } catch (Error error) {
            io.error("rcat: " + error.message);
            return false;
        }
        if (bytes.length == 0) {
            break;
        }
        io.stream.write(bytes);
    }
    return true;
}

private bool copyFile(string path) {
    io.Reader source;
    try {
        source = io.stream.open(path);
    } catch (Error error) {
        io.error("rcat: " + error.message);
        return false;
    }
    bool ok;
    try {
        ok = copy(source);
    } finally {
        try {
            io.stream.close(source);
        } catch (Error error) {
            io.error("rcat: " + error.message);
            ok = false;
        }
    }
    return ok;
}

private int concatenate(Array<string> args) {
    if (args.length == 1 && args[0] == "--help") {
        trace("usage: r-cat [-u] [--] [FILE ...]");
        return 0;
    }
    int first = 0;
    while (first < args.length) {
        string arg = args[first];
        if (arg == "--") {
            first++;
            break;
        }
        if (arg == "-u") {
            // Every chunk is written as soon as it is read.
            first++;
            continue;
        }
        if (arg == "-" || !string.hasPrefix(arg, "-")) {
            break;
        }
        io.error("rcat: invalid option: " + arg);
        io.error("usage: rcat [-u] [--] [file ...]");
        return 1;
    }

    bool ok = true;
    if (first == args.length) {
        ok = copy(io.Reader.null);
    }
    for (int i = first; i < args.length; i++) {
        bool copied;
        if (args[i] == "-") {
            copied = copy(io.Reader.null);
        } else {
            copied = copyFile(args[i]);
        }
        if (!copied) {
            ok = false;
        }
    }
    if (ok) {
        return 0;
    }
    return 1;
}

protected int main() {
    try {
        return concatenate(process.args());
    } catch (Error error) {
        io.error("rcat: " + error.message);
        return 1;
    }
}
