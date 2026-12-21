package cli;

use "rune.unix";
use "std:io";
use "std:process";
use "std:string";

public class Options {
    public Array<string> flags;
    public Array<string> operands;

    public Options() {
        this.flags = [];
        this.operands = [];
    }

    public bool has(string option) {
        return this.flags.contains(option);
    }
}

// Parses interchangeable short options, with -- for literal operands.
public Options options(Array<string> args, string allowed) {
    Options result = new Options();
    bool parsing = true;
    for (int i = 0; i < args.length; i++) {
        string arg = args[i];
        if (parsing && arg == "--") {
            parsing = false;
        } else if (parsing && arg != "-" && string.hasPrefix(arg, "-")) {
            Array<uint8> bytes = string.bytes(arg);
            for (int j = 1; j < bytes.length; j++) {
                string option = string.fromBytes(bytes.slice(j, j + 1));
                if (!string.contains(allowed, option)) {
                    throw new ArgumentError("unknown option " + arg);
                }
                result.flags.push(option);
            }
        } else {
            result.operands.push(arg);
        }
    }
    return result;
}

public int number(string text) {
    if (text == "") { throw new ArgumentError("expected an integer"); }
    return (int) text;
}

public int positive(string text) {
    int value = number(text);
    if (value <= 0) { throw new ArgumentError("expected a positive integer: " + text); }
    return value;
}

public Array<string> defaults(Array<string> operands, string fallback) {
    if (operands.length == 0) { return [fallback]; }
    return operands;
}

public void count(Array<string> operands, int min, int max) {
    if (operands.length < min) { throw new ArgumentError("missing operand"); }
    if (operands.length > max) { throw new ArgumentError("too many operands"); }
}

public void report(string command, Error err) {
    io.error(command + ": " + err.message);
}

public class Input {
    private io.Reader reader;

    public Input(string name) {
        if (name != "-") {
            this.reader = io.stream.open(name);
        }
    }

    public Array<uint8> chunk(int limit) {
        if (this.reader.isNull) { return io.stream.read(limit); }
        return io.stream.read(this.reader, limit);
    }

    public Array<uint8> record(uint8 separator) {
        if (this.reader.isNull) { return unix.readRecord(separator); }
        return unix.readRecord(this.reader, separator);
    }

    public void close() {
        if (!this.reader.isNull) { io.stream.close(this.reader); }
    }
}

public Array<uint8> withoutSeparator(Array<uint8> bytes, uint8 separator) {
    int length = bytes.length;
    if (length > 0 && bytes[length - 1] == separator) {
        return bytes.slice(0, length - 1);
    }
    return bytes;
}

public string recordText(Array<uint8> bytes) {
    return string.fromBytes(withoutSeparator(bytes, 10));
}

public string child(string parent, string name) {
    if (string.hasSuffix(parent, "/")) { return parent + name; }
    return parent + "/" + name;
}

public string human(int64 bytes) {
    if (bytes < 1024) { return (string) bytes; }
    Array<string> units = ["K", "M", "G", "T", "P", "E"];
    int index = 0;
    int64 scale = 1024;
    while (index < units.length - 1 && bytes / scale >= 1024) {
        scale *= 1024;
        index++;
    }
    int64 whole = bytes / scale;
    int64 tenth = (bytes % scale) / (scale / 10);
    if (whole < 10 && tenth > 0) { return (string) whole + "." + (string) tenth + units[index]; }
    return (string) whole + units[index];
}

public int run(string command, string synopsis, int(Array<string>) program) {
    Array<string> args = process.args();
    if (args.length == 1 && args[0] == "--help") {
        trace("usage: " + command + " " + synopsis);
        return 0;
    }
    try {
        return program(args);
    } catch (ArgumentError err) {
        report(command, err);
        io.error("usage: " + command + " " + synopsis);
        return 2;
    } catch (Error err) {
        report(command, err);
        if (command == "r-grep" || command == "r-rg") { return 2; }
        return 1;
    }
}
