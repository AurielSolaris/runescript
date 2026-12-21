package rcut;

use "./cli.rsc";
use "std:io";
use "std:string";

private struct Span {
    int low;
    int high;
}

private Array<Span> spans(string list) {
    Array<Span> values = [];
    Array<string> parts = string.split(list, ",");
    for (int i = 0; i < parts.length; i++) {
        Array<string> bounds = string.split(parts[i], "-");
        if (bounds.length == 1) {
            int point = cli.positive(bounds[0]);
            values.push(Span{low: point, high: point});
        } else if (bounds.length == 2 && parts[i] != "-") {
            int low = 1;
            int high = 2147483647;
            if (bounds[0] != "") { low = cli.positive(bounds[0]); }
            if (bounds[1] != "") { high = cli.positive(bounds[1]); }
            if (high < low) { throw new ArgumentError("reversed range " + parts[i]); }
            values.push(Span{low: low, high: high});
        } else { throw new ArgumentError("invalid range " + parts[i]); }
    }
    return values;
}

private bool selected(Array<Span> ranges, int index) {
    for (int i = 0; i < ranges.length; i++) {
        if (index >= ranges[i].low && index <= ranges[i].high) { return true; }
    }
    return false;
}

private class Selection {
    public string mode = "";
    public string delimiter = "\t";
    public bool skip = false;
    public Array<Span> ranges;
    public Array<string> operands = [];

    public Selection(Array<string> args) {
        bool parsing = true;
        for (int i = 0; i < args.length; i++) {
            string arg = args[i];
            if (parsing && arg == "--") { parsing = false; }
            else if (parsing && arg == "-s") { this.skip = true; }
            else if (parsing && arg != "-" && string.hasPrefix(arg, "-")) {
                Array<uint8> bytes = string.bytes(arg);
                string letter = string.fromBytes(bytes.slice(1, 2));
                string value = string.fromBytes(bytes.slice(2, bytes.length));
                if (!string.contains("bcfd", letter)) { throw new ArgumentError("unknown option " + arg); }
                if (value == "") {
                    i++;
                    if (i == args.length) { throw new ArgumentError("missing value for " + arg); }
                    value = args[i];
                }
                if (letter == "d") {
                    if (string.runeCount(value) != 1) { throw new ArgumentError("expected a single delimiter"); }
                    this.delimiter = value;
                } else {
                    if (this.mode != "") { throw new ArgumentError("choose one of -b, -c or -f"); }
                    this.mode = letter;
                    this.ranges = spans(value);
                }
            } else { this.operands.push(arg); }
        }
        if (this.mode == "") { throw new ArgumentError("choose one of -b, -c or -f"); }
        if (this.mode != "f" && (this.skip || this.delimiter != "\t")) { throw new ArgumentError("-d and -s require -f"); }
    }

    public void emit(Array<uint8> record) {
        if (this.mode == "b") {
            Array<uint8> input = cli.withoutSeparator(record, 10);
            Array<uint8> output = [];
            for (int i = 0; i < input.length; i++) {
                if (selected(this.ranges, i + 1)) { output.push(input[i]); }
            }
            output.push(10);
            io.stream.write(output);
            return;
        }
        string input = cli.recordText(record);
        string separator = "";
        if (this.mode == "f") {
            separator = this.delimiter;
            if (!string.contains(input, separator)) {
                if (!this.skip) { trace(input); }
                return;
            }
        }
        Array<string> parts = string.split(input, separator);
        Array<string> result = [];
        for (int i = 0; i < parts.length; i++) {
            if (selected(this.ranges, i + 1)) { result.push(parts[i]); }
        }
        trace(string.join(result, separator));
    }
}

private int cut(Array<string> args) {
    Selection selection = new Selection(args);
    Array<string> operands = cli.defaults(selection.operands, "-");
    int status = 0;
    for (int i = 0; i < operands.length; i++) {
        try {
            cli.Input source = new cli.Input(operands[i]);
            try {
                while (true) {
                    Array<uint8> record = source.record(10);
                    if (record.length == 0) { break; }
                    selection.emit(record);
                }
            } finally {
                source.close();
            }
        } catch (Error err) {
            cli.report("r-cut", err);
            status = 1;
        }
    }
    return status;
}

protected int main() {
    return cli.run("r-cut", "(-b LIST|-c LIST|-f LIST) [-d DELIMITER] [-s] [FILE ...]", cut);
}
