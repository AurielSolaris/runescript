package rps;

use "./cli.rsc";
use "std:fs";
use "std:string";

private struct ProcessInfo {
    int pid;
    int uid;
    int tty;
    string state;
    string command;
}

private int uidOf(string directory) {
    Array<string> lines = string.split(fs.readFile(cli.child(directory, "status")), "\n");
    for (int i = 0; i < lines.length; i++) {
        if (string.hasPrefix(lines[i], "Uid:")) { return (int) string.fields(lines[i])[2]; }
    }
    throw new Error("missing process UID");
}

private ProcessInfo readProcess(string directory) {
    string stat = fs.readFile(cli.child(directory, "stat"));
    int open = string.index(stat, "(");
    int close = string.lastIndex(stat, ")");
    if (close <= open || open <= 0) { throw new Error("invalid process stat"); }
    Array<string> parts = string.fields(string.slice(stat, close + 1, string.len(stat)));
    if (parts.length < 5) { throw new Error("invalid process stat"); }
    int pid = (int) string.trimSpace(string.slice(stat, 0, open));
    string command = string.slice(stat, open + 1, close);
    return ProcessInfo{pid: pid, uid: uidOf(directory), tty: (int) parts[4], state: parts[0], command: command};
}

private int ps(Array<string> args) {
    cli.Options options = cli.options(args, "eA");
    cli.count(options.operands, 0, 0);
    bool all = options.has("e") || options.has("A");
    ProcessInfo self = readProcess("/proc/self");
    Array<string> entries = fs.readDir("/proc");
    Array<int> pids = [];
    for (int i = 0; i < entries.length; i++) {
        if (string.trim(entries[i], "0123456789") == "") { pids.push((int) entries[i]); }
    }
    pids.sort();
    trace("PID\tTTY\tSTAT\tCMD");
    for (int i = 0; i < pids.length; i++) {
        try {
            ProcessInfo info = readProcess("/proc/" + (string) pids[i]);
            if (!all && (info.uid != self.uid || info.tty != self.tty)) { continue; }
            string tty = "?";
            if (info.tty != 0) {
                int major = (info.tty >> 8) & 4095;
                int minor = (info.tty & 255) | ((info.tty >> 12) & 1048320);
                if (major >= 136 && major <= 143) { tty = "pts/" + (string) ((major - 136) * 256 + minor); }
                else if (major == 4) { tty = "tty" + (string) minor; }
                else { tty = (string) major + ":" + (string) minor; }
            }
            trace((string) info.pid + "\t" + tty + "\t" + info.state + "\t" + info.command);
        } catch (Error err) {
            // Processes can exit or become inaccessible after readdir.
            continue;
        }
    }
    return 0;
}

protected int main() {
    return cli.run("r-ps", "[-e|-A]", ps);
}
