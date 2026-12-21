package limits;

use "./cli.rsc";
use "std:string";

public class Window {
    public int amount = 10;
    public bool bytes = false;
    public bool fromStart = false;
    public Array<string> operands = [];

    public Window(Array<string> args, bool tail) {
        bool parsing = true;
        for (int i = 0; i < args.length; i++) {
            string arg = args[i];
            if (parsing && arg == "--") {
                parsing = false;
            } else if (parsing && arg != "-" && string.hasPrefix(arg, "-")) {
                if (!string.hasPrefix(arg, "-n") && !string.hasPrefix(arg, "-c")) {
                    throw new ArgumentError("unknown option " + arg);
                }
                this.bytes = string.hasPrefix(arg, "-c");
                string value = string.slice(arg, 2, string.len(arg));
                if (value == "") {
                    i++;
                    if (i == args.length) { throw new ArgumentError("missing count for " + arg); }
                    value = args[i];
                }
                this.fromStart = tail && string.hasPrefix(value, "+");
                if (this.fromStart) {
                    value = string.slice(value, 1, string.len(value));
                } else if (tail && string.hasPrefix(value, "-")) {
                    value = string.slice(value, 1, string.len(value));
                }
                this.amount = cli.number(value);
                if (this.amount < 0) { throw new ArgumentError("negative count is unsupported"); }
            } else {
                this.operands.push(arg);
            }
        }
    }
}

public int stream(string command, Window window, void(cli.Input, Window) output) {
    Array<string> sources = cli.defaults(window.operands, "-");
    int status = 0;
    int headers = 0;
    for (int i = 0; i < sources.length; i++) {
        try {
            cli.Input input = new cli.Input(sources[i]);
            try {
                if (sources.length > 1) {
                    string name = sources[i];
                    if (name == "-") { name = "standard input"; }
                    if (headers > 0) { trace(""); }
                    trace("==> " + name + " <==");
                    headers++;
                }
                output(input, window);
            } finally {
                input.close();
            }
        } catch (Error err) {
            cli.report(command, err);
            status = 1;
        }
    }
    return status;
}
