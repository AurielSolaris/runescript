package rfile;

use "./cli.rsc";
use "rune.unix";
use "std:string";

private int kind(unix.FileInfo info) {
    return unix.mode(info) & 0xF000;
}

private string fileType(string name, bool follow, bool mime) {
    unix.FileInfo info = unix.lstat(name);
    if (follow) { info = unix.stat(name); }
    int category = kind(info);
    if (category == 0x4000) { if (mime) { return "inode/directory"; } return "directory"; }
    if (category == 0xA000) { if (mime) { return "inode/symlink"; } return "symbolic link to " + unix.readLink(name); }
    if (category == 0x1000) { if (mime) { return "inode/fifo"; } return "fifo"; }
    if (category == 0x2000) { if (mime) { return "inode/chardevice"; } return "character special"; }
    if (category == 0x6000) { if (mime) { return "inode/blockdevice"; } return "block special"; }
    if (category == 0xC000) { if (mime) { return "inode/socket"; } return "socket"; }
    string source = name;
    if (name == "-") { source = "./-"; }
    cli.Input input = new cli.Input(source);
    Array<uint8> sample;
    try {
        sample = input.chunk(512);
    } finally {
        input.close();
    }
    if (sample.length == 0) { if (mime) { return "inode/x-empty"; } return "empty"; }
    string detected = unix.typeOf(sample);
    if (mime) { return string.split(detected, ";")[0]; }
    if (string.hasPrefix(detected, "text/plain")) {
        for (int i = 0; i < sample.length; i++) {
            if (sample[i] >= 128) { return "Unicode text, UTF-8"; }
        }
        return "ASCII text";
    }
    if (detected == "application/octet-stream") { return "data"; }
    return detected;
}

private int file(Array<string> args) {
    cli.Options options = cli.options(args, "biL");
    if (options.operands.length == 0) { throw new ArgumentError("missing operand"); }
    int status = 0;
    for (int i = 0; i < options.operands.length; i++) {
        string name = options.operands[i];
        try {
            string label = "";
            if (!options.has("b")) { label = name + ": "; }
            trace(label + fileType(name, options.has("L"), options.has("i")));
        } catch (Error err) {
            cli.report("r-file", err);
            status = 1;
        }
    }
    return status;
}

protected int main() {
    return cli.run("r-file", "[-biL] PATH ...", file);
}
