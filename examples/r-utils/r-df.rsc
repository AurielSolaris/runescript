package rdf;

use "./cli.rsc";
use "rune.unix";
use "std:fs";
use "std:string";

private string kib(int64 bytes) {
    int64 blocks = bytes / 1024;
    if (bytes % 1024 != 0) { blocks++; }
    return (string) blocks;
}

private string unescapeMount(string encoded) {
    string field = encoded;
    field = string.replaceAll(field, "\\040", " ");
    field = string.replaceAll(field, "\\011", "\t");
    field = string.replaceAll(field, "\\012", "\n");
    return string.replaceAll(field, "\\134", "\\");
}

private struct Mount {
    string point;
    string device;
    string format;
}

private Array<Mount> mounts() {
    Array<string> lines = string.split(fs.readFile("/proc/self/mountinfo"), "\n");
    Array<Mount> result = [];
    for (int i = 0; i < lines.length; i++) {
        Array<string> fields = string.fields(lines[i]);
        int separator = fields.indexOf("-");
        if (separator < 6 || fields.length <= separator + 2) { continue; }
        result.push(Mount{point: unescapeMount(fields[4]), device: unescapeMount(fields[separator + 2]),
            format: fields[separator + 1]});
    }
    return result;
}

private void diskRow(Mount entry, string operand, cli.Options options) {
    unix.DiskInfo stats = unix.diskInfo(operand);
    int64 total = unix.diskTotal(stats);
    int64 used = unix.diskUsed(stats);
    int64 available = unix.diskAvailable(stats);
    int64 capacity = used + available;
    int percent = 0;
    if (capacity > 0) {
        float64 exact = (float64) used / (float64) capacity * 100.0;
        percent = (int) exact;
        if ((float64) percent < exact) { percent++; }
    }
    string label = entry.device;
    if (options.has("T")) { label += "\t" + entry.format; }
    string sizes = kib(total) + "\t" + kib(used) + "\t" + kib(available);
    if (options.has("h")) {
        sizes = cli.human(total) + "\t" + cli.human(used) + "\t" + cli.human(available);
    }
    trace(label + "\t" + sizes + "\t" + (string) percent + "%\t" + entry.point);
}

private int df(Array<string> args) {
    cli.Options options = cli.options(args, "ahkPT");
    Array<Mount> entries = mounts();
    string head = "Filesystem";
    if (options.has("T")) { head += "\tType"; }
    string size = "1K-blocks";
    if (options.has("h")) { size = "Size"; }
    trace(head + "\t" + size + "\tUsed\tAvailable\tUse%\tMounted on");
    int status = 0;
    if (options.operands.length == 0) {
        for (int i = 0; i < entries.length; i++) {
            Mount entry = entries[i];
            if (!options.has("a") && unix.diskTotal(unix.diskInfo(entry.point)) == 0) { continue; }
            diskRow(entry, entry.point, options);
        }
        return 0;
    }
    for (int i = 0; i < options.operands.length; i++) {
        try {
            string full = unix.realPath(options.operands[i]);
            int nearest = -1;
            int longest = -1;
            for (int j = 0; j < entries.length; j++) {
                string point = entries[j].point;
                if ((point == "/" || full == point || string.hasPrefix(full, point + "/")) && string.len(point) >= longest) {
                    nearest = j;
                    longest = string.len(point);
                }
            }
            if (nearest < 0) { throw new Error("no mount point found for " + full); }
            diskRow(entries[nearest], full, options);
        } catch (Error err) {
            cli.report("r-df", err);
            status = 1;
        }
    }
    return status;
}

protected int main() {
    return cli.run("r-df", "[-ahkPT] [PATH ...]", df);
}
