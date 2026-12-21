package rkill;

use "./cli.rsc";
use "rune.unix";
use "std:string";

private Array<string> names() {
    return ["", "HUP", "INT", "QUIT", "ILL", "TRAP", "ABRT", "BUS", "FPE", "KILL",
        "USR1", "SEGV", "USR2", "PIPE", "ALRM", "TERM", "STKFLT", "CHLD", "CONT", "STOP",
        "TSTP", "TTIN", "TTOU", "URG", "XCPU", "XFSZ", "VTALRM", "PROF", "WINCH", "IO", "PWR", "SYS"];
}

private int signalOf(string input) {
    string name = string.trimPrefix(string.toUpper(input), "SIG");
    int named = names().indexOf(name);
    if (named > 0) { return named; }
    int number = cli.number(name);
    if (number < 0 || number > 64) { throw new ArgumentError("invalid signal " + input); }
    return number;
}

private int kill(Array<string> args) {
    int signal = 15;
    int at = 0;
    if (args.length > 0 && args[0] == "-l") {
        cli.count(args, 1, 2);
        Array<string> signals = names();
        if (args.length == 1) {
            trace(string.join(signals.slice(1, signals.length), " "));
        } else {
            int number = cli.number(args[1]);
            if (number >= 128) { number -= 128; }
            if (number < 1 || number >= signals.length) { throw new ArgumentError("unknown signal " + args[1]); }
            trace(signals[number]);
        }
        return 0;
    }
    if (args.length > 0) {
        string first = args[0];
        if (first == "-s") {
            if (args.length < 2) { throw new ArgumentError("missing signal for -s"); }
            signal = signalOf(args[1]);
            at = 2;
        } else if (first != "--" && string.hasPrefix(first, "-")) {
            signal = signalOf(string.trimPrefix(first, "-"));
            at = 1;
        }
    }
    if (at < args.length && args[at] == "--") { at++; }
    if (at >= args.length) { throw new ArgumentError("missing PID"); }
    int status = 0;
    for (int i = at; i < args.length; i++) {
        try {
            unix.signal(cli.number(args[i]), signal);
        } catch (Error err) {
            cli.report("r-kill", err);
            status = 1;
        }
    }
    return status;
}

protected int main() {
    return cli.run("r-kill", "[-SIGNAL|-s SIGNAL] PID ... | -l [NUMBER]", kill);
}
