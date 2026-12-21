package runiq;

use "./cli.rsc";
use "std:io";
use "std:string";

private void emit(string line, int64 copies, cli.Options options) {
    if (options.has("d") && copies == 1 || options.has("u") && copies > 1) { return; }
    if (options.has("c")) {
        string field = (string) copies;
        if (string.len(field) < 7) { io.print(string.repeat(" ", 7 - string.len(field))); }
        io.print(field + " ");
    }
    trace(line);
}

private int uniq(Array<string> args) {
    cli.Options options = cli.options(args, "cdiu");
    cli.count(options.operands, 0, 1);
    cli.Input input = new cli.Input(cli.defaults(options.operands, "-")[0]);
    try {
        string current = "";
        int64 copies = 0;
        while (true) {
            Array<uint8> bytes = input.record(10);
            if (bytes.length == 0) { break; }
            string line = cli.recordText(bytes);
            bool equals = line == current;
            if (options.has("i")) { equals = string.equalFold(line, current); }
            if (copies == 0 || !equals) {
                if (copies > 0) { emit(current, copies, options); }
                current = line;
                copies = 1;
            } else {
                copies++;
            }
        }
        if (copies > 0) { emit(current, copies, options); }
    } finally {
        input.close();
    }
    return 0;
}

protected int main() {
    return cli.run("r-uniq", "[-cdiu] [INPUT]", uniq);
}
