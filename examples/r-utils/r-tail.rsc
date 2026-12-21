package rtail;

use "./cli.rsc";
use "./limits.rsc";
use "std:io";

private void fromStart(cli.Input input, limits.Window window) {
    int remaining = window.amount;
    if (remaining > 0) { remaining--; }
    while (remaining > 0) {
        Array<uint8> data;
        if (window.bytes) {
            int size = remaining;
            if (size > 65536) { size = 65536; }
            data = input.chunk(size);
            remaining -= data.length;
        } else {
            data = input.record(10);
            remaining--;
        }
        if (data.length == 0) { return; }
    }
    while (true) {
        Array<uint8> chunk = input.chunk(65536);
        if (chunk.length == 0) { return; }
        io.stream.write(chunk);
    }
}

private void lastLines(cli.Input input, int amount) {
    Array<Array<uint8>> ring = [];
    int next = 0;
    while (true) {
        Array<uint8> line = input.record(10);
        if (line.length == 0) { break; }
        if (ring.length < amount) { ring.push(line); }
        else { ring[next] = line; next = (next + 1) % amount; }
    }
    for (int i = 0; i < ring.length; i++) {
        io.stream.write(ring[(next + i) % ring.length]);
    }
}

private void lastBytes(cli.Input input, int amount) {
    Array<uint8> ring = [];
    int next = 0;
    while (true) {
        Array<uint8> chunk = input.chunk(65536);
        if (chunk.length == 0) { break; }
        if (chunk.length >= amount) {
            ring = chunk.slice(chunk.length - amount, chunk.length);
            next = 0;
            continue;
        }
        for (int i = 0; i < chunk.length; i++) {
            if (ring.length < amount) { ring.push(chunk[i]); }
            else { ring[next] = chunk[i]; next = (next + 1) % amount; }
        }
    }
    io.stream.write(ring.slice(next, ring.length));
    if (next != 0) { io.stream.write(ring.slice(0, next)); }
}

private void last(cli.Input input, limits.Window window) {
    if (window.fromStart) { fromStart(input, window); }
    else if (window.amount != 0) {
        if (window.bytes) { lastBytes(input, window.amount); }
        else { lastLines(input, window.amount); }
    }
}

private int tail(Array<string> args) {
    return limits.stream("r-tail", new limits.Window(args, true), last);
}

protected int main() {
    return cli.run("r-tail", "[-n [+]LINES|-c [+]BYTES] [FILE ...]", tail);
}
