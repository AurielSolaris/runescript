package rxargs;

use "./cli.rsc";
use "rune.unix";
use "std:io";
use "std:string";

private class Batches {
    private Array<string> fixed;
    private Array<string> pending = [];
    private int size = 0;
    private int limit;
    private bool skipEmpty;
    public int status = 0;
    public bool done = false;
    private bool ran = false;

    public Batches(Array<string> command, int limit, bool skipEmpty) {
        this.fixed = command;
        this.limit = limit;
        this.skipEmpty = skipEmpty;
    }

    private void flush() {
        Array<string> args = this.fixed.slice(0, this.fixed.length);
        for (int i = 0; i < this.pending.length; i++) { args.push(this.pending[i]); }
        int result = unix.invoke(args);
        this.ran = true;
        this.pending = [];
        this.size = 0;
        if (result == 0) { return; }
        if (result == 126 || result == 127) { this.status = result; }
        else if (result == 255) { this.status = 124; }
        else if (result >= 128) { this.status = 125; }
        else { this.status = 123; return; }
        this.done = true;
    }

    public void add(string argument) {
        int length = string.len(argument) + 1;
        if (length > 65536) { throw new ArgumentError("input argument exceeds 64 KiB"); }
        if (this.size + length > 65536) { this.flush(); }
        if (this.done) { return; }
        this.pending.push(argument);
        this.size += length;
        if (this.pending.length == this.limit) { this.flush(); }
    }

    public int finish() {
        if (!this.done && (this.pending.length > 0 || !this.ran && !this.skipEmpty)) { this.flush(); }
        return this.status;
    }
}

private void readWords(Batches batch) {
    Array<uint8> value = [];
    bool started = false;
    bool escaped = false;
    uint8 quote = 0;
    while (!batch.done) {
        Array<uint8> chunk = io.stream.read(16384);
        if (chunk.length == 0) { break; }
        for (int i = 0; i < chunk.length && !batch.done; i++) {
            uint8 current = chunk[i];
            if (current == 0) { throw new ArgumentError("NUL input requires -0"); }
            if (escaped) {
                value.push(current);
                escaped = false;
            } else if (quote != 0) {
                if (current == quote) { quote = 0; }
                else { value.push(current); }
            } else if (current == 34 || current == 39) {
                started = true;
                quote = current;
            } else if (current == 92) {
                started = true;
                escaped = true;
            } else if (current == 32 || current >= 9 && current <= 13) {
                if (started) { batch.add(string.fromBytes(value)); }
                value = [];
                started = false;
            } else {
                started = true;
                value.push(current);
            }
            if (value.length >= 65536) { throw new ArgumentError("input argument exceeds 64 KiB"); }
        }
    }
    if (batch.done) { return; }
    if (quote != 0 || escaped) { throw new ArgumentError("unterminated quote or backslash"); }
    if (started) { batch.add(string.fromBytes(value)); }
}

private void readNul(Batches batch) {
    while (!batch.done) {
        Array<uint8> item = unix.readRecord(0);
        if (item.length == 0) { break; }
        batch.add(string.fromBytes(cli.withoutSeparator(item, 0)));
    }
}

private int xargs(Array<string> args) {
    bool nul = false;
    bool skip = false;
    int limit = 2147483647;
    int at = 0;
    while (at < args.length && string.hasPrefix(args[at], "-")) {
        string option = args[at];
        at++;
        if (option == "--") { break; }
        if (option == "-0") { nul = true; }
        else if (option == "-r") { skip = true; }
        else if (string.hasPrefix(option, "-n")) {
            string quantity = string.slice(option, 2, string.len(option));
            if (quantity == "") {
                if (at == args.length) { throw new ArgumentError("missing count for -n"); }
                quantity = args[at];
                at++;
            }
            limit = cli.positive(quantity);
        } else { throw new ArgumentError("unknown option " + option); }
    }
    Array<string> command = cli.defaults(args.slice(at, args.length), "echo");
    Batches batch = new Batches(command, limit, skip);
    if (nul) { readNul(batch); }
    else { readWords(batch); }
    return batch.finish();
}

protected int main() {
    return cli.run("r-xargs", "[-0r] [-n COUNT] [COMMAND [ARG ...]]", xargs);
}
