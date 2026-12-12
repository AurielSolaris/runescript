// stdin: abc
package tests.env;

use "std:fs";
use "std:io";

protected int main() {
    fs.writeBytes("data", [0, 128, 255]);
    trace(io.readByte(), io.stream.read(1)[0], io.stream.read(1)[0], io.stream.read(1).length);
    io.Reader reader = io.stream.open("data");
    io.Reader alias = reader;
    trace(io.stream.read(reader, 1)[0], io.stream.read(alias, 1)[0]);
    trace(io.stream.read(reader, 1)[0], io.stream.read(reader, 1).length);
    io.stream.close(alias);
    io.stream.close(reader);
    try {
        io.stream.read(reader, 1);
    } catch (Error e) {
        trace(e.message);
    }
    try {
        io.stream.read(0);
    } catch (ArgumentError e) {
        trace(e.message);
    }
    io.print("text");
    io.stream.write([33, 10]);
    return 0;
}
