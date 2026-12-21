package rhead;

use "./cli.rsc";
use "./limits.rsc";
use "std:io";

private void first(cli.Input input, limits.Window window) {
    int remaining = window.amount;
    while (remaining > 0) {
        int size = 65536;
        if (window.bytes && remaining < size) { size = remaining; }
        Array<uint8> data = input.chunk(size);
        if (data.length == 0) { break; }
        if (window.bytes) { remaining -= data.length; }
        else {
            for (int i = 0; i < data.length; i++) {
                if (data[i] != 10) { continue; }
                remaining--;
                if (remaining == 0) {
                    data = data.slice(0, i + 1);
                    break;
                }
            }
        }
        io.stream.write(data);
    }
}

private int head(Array<string> args) {
    return limits.stream("r-head", new limits.Window(args, false), first);
}

protected int main() {
    return cli.run("r-head", "[-n LINES|-c BYTES] [FILE ...]", head);
}
